package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/mumg/ai_secretary/backend/internal/exchangeclient"
)

const pluginAddressBookSearch = "address_book.search"

type pluginAddressBook struct {
	Version int    `json:"version"`
	Handler string `json:"handler"`
}

func validPluginAddressBook(book *pluginAddressBook, files map[string]*zip.File, allowed bool) bool {
	return book == nil || allowed && book.Version == 1 && strings.HasSuffix(book.Handler, ".mjs") && files[book.Handler] != nil
}

func (q *request) addressBookProviders() []addressBookProvider {
	if q.addressBookPrepared {
		return q.addressBookPlans
	}
	q.addressBookPrepared = true
	for _, row := range q.rows(`SELECT s.*,p.id AS plugin_id,p.package_id,p.package_sha256,p.package_manifest,p.permissions,p.enabled AS plugin_enabled,p.is_template
 FROM communication_sources s LEFT JOIN plugin_installations p ON p.source_id=s.id
 WHERE s.enabled AND NOT s.configuration_deleted AND (s.source_type='exchange' OR (p.enabled AND NOT p.is_template AND p.package_manifest->'address_book' IS NOT NULL)) ORDER BY s.id`) {
		if p, ready := q.prepareAddressBookProvider(row); ready {
			q.addressBookPlans = append(q.addressBookPlans, p)
		}
	}
	return q.addressBookPlans
}

func (q *request) prepareAddressBookProvider(row M) (p addressBookProvider, ready bool) {
	defer func() {
		if recover() != nil {
			p = addressBookProvider{ID: str(row, "id"), Label: str(row, "label"), Kind: str(row, "source_type"), Fingerprint: hash(row["updated_at"]), Search: func(context.Context, string, int) addressBookReply { return addressBookReply{Error: "unavailable"} }}
			ready = true
		}
	}()
	p = addressBookProvider{ID: str(row, "id"), Label: str(row, "label"), Kind: "exchange"}
	if row["source_type"] == "exchange" {
		settings := obj(row, "settings")
		if str(settings, "ews_url") == "" {
			return p, false
		}
		password, _ := q.sourceTokens(row)
		cfg := exchangeclient.Config{URL: str(settings, "ews_url"), Username: str(settings, "username"), Password: password, AuthType: str(settings, "auth_type")}
		p.Fingerprint = hash([]any{cfg, row["updated_at"]})
		p.Search = func(ctx context.Context, query string, limit int) addressBookReply {
			return exchangeAddressBookSearch(ctx, cfg, query, limit)
		}
	} else {
		allowed := false
		for _, permission := range pluginPermissions(row["permissions"]) {
			allowed = allowed || permission == pluginAddressBookSearch
		}
		if !allowed {
			return p, false
		}
		var declaration pluginAddressBook
		if json.Unmarshal(workflowJSON(obj(row, "package_manifest")["address_book"]), &declaration) != nil || declaration.Version != 1 {
			return p, false
		}
		id := str(row, "plugin_id")
		settings, settingsErr := q.server.effectivePluginSettings(q.Context, q.db, id)
		var packageBytes []byte
		packageErr := q.db.QueryRow(q.Context, "SELECT package_bytes FROM plugin_installations WHERE id=$1", id).Scan(&packageBytes)
		packageID, digest := str(row, "package_id"), str(row, "package_sha256")
		p.Kind = "plugin"
		p.Fingerprint = hash([]any{digest, settings, row["updated_at"]})
		p.Search = func(ctx context.Context, query string, limit int) addressBookReply {
			if settingsErr != nil || packageErr != nil {
				return addressBookReply{Error: "unavailable"}
			}
			return q.server.pluginAddressBookSearch(ctx, id, packageID, digest, packageBytes, declaration.Handler, settings, query, limit)
		}
	}
	return p, true
}

func exchangeAddressBookSearch(ctx context.Context, cfg exchangeclient.Config, query string, limit int) addressBookReply {
	operation := `<m:ResolveNames ReturnFullContactData="true" SearchScope="ContactsActiveDirectory" ContactDataShape="AllProperties"><m:UnresolvedEntry>` + esc(query) + `</m:UnresolvedEntry></m:ResolveNames>`
	status, body, _, err := exchangeclient.DoDetailedSpool(ctx, cfg, operation)
	if err != nil {
		return addressBookReply{Error: addressBookError(err)}
	}
	defer body.Close()
	if status == 401 || status == 403 {
		return addressBookReply{Error: "auth_required"}
	}
	if status != 200 {
		return addressBookReply{Error: "unavailable"}
	}
	raw, err := io.ReadAll(io.LimitReader(body, (4<<20)+1))
	if err != nil || len(raw) > 4<<20 {
		return addressBookReply{Error: "invalid_response"}
	}
	root, err := parseXML(raw)
	if err != nil {
		return addressBookReply{Error: "invalid_response"}
	}
	codes := root.All("ResponseCode")
	if len(codes) == 0 {
		return addressBookReply{Error: "invalid_response"}
	}
	for _, code := range codes {
		if code.Text == "ErrorNameResolutionNoResults" {
			return addressBookReply{Items: []addressBookContactData{}}
		}
		if code.Text != "NoError" && code.Text != "ErrorNameResolutionMultipleResults" {
			return addressBookReply{Error: "unavailable"}
		}
	}
	reply := addressBookReply{Items: []addressBookContactData{}, Truncated: root.First("ResolutionSet").Attr["IncludesLastItemInRange"] == "false"}
	for _, resolution := range root.All("Resolution") {
		mailbox, contact := resolution.First("Mailbox"), resolution.First("Contact")
		kind := mailbox.First("MailboxType").Text
		if kind == "PublicDL" || kind == "PrivateDL" {
			reply.Truncated = true
			continue
		}
		email := ""
		if routing := mailbox.First("RoutingType").Text; routing == "" || strings.EqualFold(routing, "SMTP") {
			email = directoryEmail(mailbox.First("EmailAddress").Text)
		}
		if email == "" {
			for _, entry := range contact.First("EmailAddresses").All("Entry") {
				if email = directoryEmail(entry.Text); email != "" {
					break
				}
			}
		}
		if email == "" {
			reply.Truncated = true
			continue
		}
		name := clean(contact.First("DisplayName").Text)
		if name == "" {
			name = clean(mailbox.First("Name").Text)
		}
		if name == "" {
			name = clean(contact.First("GivenName").Text + " " + contact.First("Surname").Text)
		}
		id := contact.First("ItemId").Attr["Id"]
		if id == "" {
			id = mailbox.First("ItemId").Attr["Id"]
		}
		if id == "" {
			id = email
		}
		c := addressBookContactData{ExternalID: id, Name: name, Email: email, Company: contact.First("CompanyName").Text, Department: contact.First("Department").Text, JobTitle: contact.First("JobTitle").Text}
		for _, phone := range contact.First("PhoneNumbers").All("Entry") {
			c.Phones = append(c.Phones, addressBookPhone{phone.Attr["Key"], phone.Text})
		}
		if normalized, valid := normalizeAddressBookContact(c); valid {
			reply.Items = append(reply.Items, normalized)
		} else {
			return addressBookReply{Error: "invalid_response"}
		}
	}
	if len(reply.Items) > limit {
		reply.Items = reply.Items[:limit]
		reply.Truncated = true
	}
	return reply
}

type addressBookOutput struct{ bytes.Buffer }

func (b *addressBookOutput) Write(data []byte) (int, error) {
	if b.Len()+len(data) > 4<<20 {
		return 0, io.ErrShortBuffer
	}
	return b.Buffer.Write(data)
}

func (s *Server) pluginAddressBookSearch(ctx context.Context, id, packageID, digest string, packageBytes []byte, handler string, settings map[string]string, query string, limit int) addressBookReply {
	directory, _, err := extractPluginPackage(filepath.Join(s.Config.DataDir, "plugins"), id, packageID, digest, packageBytes)
	if err != nil {
		return addressBookReply{Error: "invalid_package"}
	}
	defer os.RemoveAll(directory)
	node := pluginNodeBinary()
	command := exec.CommandContext(ctx, node, pluginNodeArgs(node, directory, handler, directory, nil)...)
	command.Dir = directory
	command.Env = []string{"HOME=" + directory, "TMPDIR=" + directory}
	if runtime.GOOS == "windows" {
		for _, key := range []string{"SystemRoot", "WINDIR"} {
			if value := os.Getenv(key); value != "" {
				command.Env = append(command.Env, key+"="+value)
			}
		}
	}
	command.Stdin = bytes.NewReader(workflowJSON(M{"version": 1, "action": "search", "query": query, "limit": limit, "settings": settings}))
	var output addressBookOutput
	command.Stdout = &output
	// Contacts and queries must never leak through plugin stdout/stderr logs.
	command.Stderr = io.Discard
	if err = command.Run(); err != nil {
		if ctx.Err() != nil {
			return addressBookReply{Error: addressBookError(ctx.Err())}
		}
		return addressBookReply{Error: "unavailable"}
	}
	var wire struct {
		Version   int                `json:"version"`
		Items     *[]json.RawMessage `json:"items"`
		Truncated *bool              `json:"truncated"`
		Error     string             `json:"error,omitempty"`
	}
	decoder := json.NewDecoder(bytes.NewReader(output.Bytes()))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&wire) != nil || decoder.Decode(new(any)) != io.EOF || wire.Version != 1 {
		return addressBookReply{Error: "invalid_response"}
	}
	if wire.Error == "unavailable" || wire.Error == "auth_required" || wire.Error == "timeout" {
		return addressBookReply{Error: wire.Error}
	}
	if wire.Error != "" || wire.Items == nil || wire.Truncated == nil || len(*wire.Items) > limit {
		return addressBookReply{Error: "invalid_response"}
	}
	result := addressBookReply{Items: []addressBookContactData{}, Truncated: *wire.Truncated}
	for _, raw := range *wire.Items {
		normalized, valid := decodeAddressBookContact(raw)
		if !valid {
			return addressBookReply{Error: "invalid_response"}
		}
		result.Items = append(result.Items, normalized)
	}
	return result
}

func decodeAddressBookContact(raw json.RawMessage) (addressBookContactData, bool) {
	var data addressBookContactData
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&data) != nil {
		return data, false
	}
	var fields map[string]any
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return data, false
	}
	for _, key := range []string{"name", "email"} {
		if _, ok := fields[key].(string); !ok {
			return data, false
		}
	}
	for _, key := range []string{"external_id", "login", "company", "department", "job_title"} {
		if value, exists := fields[key]; exists {
			if _, ok := value.(string); !ok {
				return data, false
			}
		}
	}
	if value, exists := fields["phones"]; exists {
		phones, ok := value.([]any)
		if !ok {
			return data, false
		}
		for _, rawPhone := range phones {
			p, ok := rawPhone.(map[string]any)
			if !ok {
				return data, false
			}
			if _, ok = p["label"].(string); !ok {
				return data, false
			}
			if _, ok = p["value"].(string); !ok {
				return data, false
			}
		}
	}
	return normalizeAddressBookContact(data)
}
