package server

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/mail"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/exchangeclient"
)

type xmlNode struct {
	Name     string
	Attr     map[string]string
	Text     string
	Children []*xmlNode
	text     strings.Builder
}

func parseXML(data []byte) (*xmlNode, error) {
	return parseXMLReader(bytes.NewReader(data))
}

func parseXMLReader(reader io.Reader) (*xmlNode, error) {
	decoder := xml.NewDecoder(reader)
	root := &xmlNode{}
	stack := []*xmlNode{root}
	for {
		token, e := decoder.Token()
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, e
		}
		switch t := token.(type) {
		case xml.StartElement:
			n := &xmlNode{Name: t.Name.Local, Attr: map[string]string{}}
			for _, a := range t.Attr {
				n.Attr[a.Name.Local] = a.Value
			}
			parent := stack[len(stack)-1]
			parent.Children = append(parent.Children, n)
			stack = append(stack, n)
		case xml.CharData:
			stack[len(stack)-1].text.Write(t)
		case xml.EndElement:
			stack[len(stack)-1].Text = stack[len(stack)-1].text.String()
			stack = stack[:len(stack)-1]
		}
	}
	return root, nil
}
func (n *xmlNode) all(name string) []*xmlNode {
	out := []*xmlNode{}
	if n.Name == name {
		out = append(out, n)
	}
	for _, c := range n.Children {
		out = append(out, c.all(name)...)
	}
	return out
}
func (n *xmlNode) first(name string) *xmlNode {
	if n.Name == name {
		return n
	}
	for _, c := range n.Children {
		if found := c.first(name); found.Name != "" {
			return found
		}
	}
	return &xmlNode{Attr: map[string]string{}}
}
func esc(s string) string {
	var b bytes.Buffer
	check(xml.EscapeText(&b, []byte(s)))
	return b.String()
}
func (q *request) ews(source M, operation string) *xmlNode {
	return q.ewsAllow(source, operation, nil)
}

// NTLM is bound to a connection. IIS can advertise HTTP/2 before challenging
// the request, but Windows authentication must finish over HTTP/1.1.
func exchangeNTLMTransport() *http.Transport {
	return exchangeclient.NTLMTransport()
}

func (q *request) ewsAllow(source M, operation string, ignored map[string]bool) *xmlNode {
	settings := obj(source, "settings")
	password, _ := q.sourceTokens(source)
	operationName := "unknown"
	if _, tail, ok := strings.Cut(operation, "<m:"); ok {
		if parts := strings.FieldsFunc(tail, func(r rune) bool { return r == ' ' || r == '>' || r == '/' }); len(parts) > 0 {
			operationName = parts[0]
		}
	}
	var status int
	var err error
	var root *xmlNode
	var parseErr error
	var diagnostic exchangeclient.Diagnostics
	for attempt := 1; attempt <= 2; attempt++ {
		started := time.Now()
		var response *exchangeclient.ResponseBody
		status, response, diagnostic, err = exchangeclient.DoDetailedSpool(q.Context, exchangeclient.Config{URL: str(settings, "ews_url"), Username: str(settings, "username"), Password: password, AuthType: str(settings, "auth_type")}, operation)
		if err != nil {
			slog.Warn("Exchange EWS request failed", "_log_component", "exchange", "source_id", source["id"], "operation", operationName, "auth_type", str(settings, "auth_type"), "error", sourceErrorText(err, password), "response_bytes", diagnostic.ResponseBytes, "duration_ms", time.Since(started).Milliseconds())
		} else {
			level := slog.LevelInfo
			if status != http.StatusOK {
				level = slog.LevelWarn
			}
			slog.Log(q.Context, level, "Exchange EWS response", "_log_component", "exchange", "source_id", source["id"], "operation", operationName, "auth_type", str(settings, "auth_type"), "http_status", status, "response_bytes", diagnostic.ResponseBytes, "disk_cached", diagnostic.DiskCached, "content_type", diagnostic.ContentType, "server", diagnostic.Server, "auth_challenges", diagnostic.AuthChallenges, "redirect_host", diagnostic.RedirectHost, "tls_version", diagnostic.TLSVersion, "duration_ms", time.Since(started).Milliseconds())
			root, parseErr = parseXMLReader(response)
			if closeErr := response.Close(); closeErr != nil {
				slog.Warn("Exchange EWS cache cleanup failed", "_log_component", "exchange", "source_id", source["id"], "error", closeErr)
			}
		}
		if operationName != "GetItem" || attempt == 2 || q.Context.Err() != nil || !exchangeTruncatedResponse(err, parseErr) {
			break
		}
		slog.Warn("Exchange EWS response truncated; retrying GetItem", "_log_component", "exchange", "source_id", source["id"], "operation", operationName, "attempt", attempt, "response_bytes", diagnostic.ResponseBytes)
	}
	if err != nil {
		panic(&sourceFailure{message: "Не удалось связаться с Exchange. Проверьте адрес, VPN и сертификат сервера."})
	}
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		panic(&sourceFailure{message: fmt.Sprintf("Exchange отклонил авторизацию (HTTP %d). Проверьте логин, пароль и способ входа.", status), httpStatus: status})
	}
	if status != 200 {
		if root != nil {
			for _, fault := range root.all("Fault") {
				slog.Warn("Exchange EWS SOAP fault", "_log_component", "exchange", "source_id", source["id"], "operation", operationName, "fault_code", fault.first("faultcode").Text, "fault_message", sourceErrorText(fmt.Errorf("%s", bounded(fault.first("faultstring").Text, 1000)), password))
			}
			for _, code := range root.all("ResponseCode") {
				if code.Text != "NoError" {
					slog.Warn("Exchange EWS response error", "_log_component", "exchange", "source_id", source["id"], "operation", operationName, "response_code", code.Text, "message_text", sourceErrorText(fmt.Errorf("%s", bounded(root.first("MessageText").Text, 1000)), password))
				}
			}
		} else if parseErr != nil {
			logSourceFailure(source, "ews_http_body_"+operationName, parseErr)
		}
		panic(&sourceFailure{message: fmt.Sprintf("Exchange вернул HTTP %d. Проверьте адрес EWS и доступность сервиса.", status), httpStatus: status})
	}
	if parseErr != nil {
		logSourceFailure(source, "ews_xml_"+operationName, parseErr)
		panic(&sourceFailure{message: "Exchange вернул некорректный ответ EWS; проверьте адрес и журнал."})
	}
	for _, fault := range root.all("Fault") {
		slog.Warn("Exchange EWS SOAP fault", "_log_component", "exchange", "source_id", source["id"], "operation", operationName, "fault_code", fault.first("faultcode").Text, "fault_message", sourceErrorText(fmt.Errorf("%s", bounded(fault.first("faultstring").Text, 1000)), password))
		panic(&sourceFailure{message: "Exchange вернул SOAP Fault; подробности в журнале."})
	}
	for _, code := range root.all("ResponseCode") {
		if code.Text != "NoError" {
			// Игнорируемый код — ожидаемый ответ каталога (например, ResolveNames
			// без совпадений для внешнего организатора); синхронизация
			// продолжается, поэтому это не предупреждение.
			level := slog.LevelWarn
			if ignored[code.Text] {
				level = slog.LevelInfo
			}
			slog.Log(q.Context, level, "Exchange EWS response error", "_log_component", "exchange", "source_id", source["id"], "operation", operationName, "response_code", code.Text, "message_text", sourceErrorText(fmt.Errorf("%s", bounded(root.first("MessageText").Text, 1000)), password), "ignored", ignored[code.Text])
			if ignored[code.Text] {
				continue
			}
			panic(fmt.Errorf("Exchange error %s", code.Text))
		}
	}
	return root
}

func exchangeTruncatedResponse(requestErr, parseErr error) bool {
	if errors.Is(requestErr, io.ErrUnexpectedEOF) {
		return true
	}
	var syntaxErr *xml.SyntaxError
	return errors.As(parseErr, &syntaxErr) && strings.Contains(syntaxErr.Msg, "unexpected EOF")
}
func ewsFolder(source M, name string) string {
	return exchangeclient.Folder(name, str(obj(source, "settings"), "primary_smtp_address"))
}

type exchangeMailSpec struct {
	folder, cursorFolder, direction, filterField string
	movedFolder, modifiedCursor                  bool
}

// FindItem only searches one folder. Enumerate the whole mail hierarchy so
// rules and user moves into nested folders do not hide messages from the sync.
func (q *request) exchangeMailFolders(source M) []exchangeMailSpec {
	known := []string{"inbox", "sentitems", "deleteditems", "drafts", "outbox"}
	var ids strings.Builder
	for _, name := range known {
		ids.WriteString(ewsFolder(source, name))
	}
	response := q.ews(source, `<m:GetFolder><m:FolderShape><t:BaseShape>IdOnly</t:BaseShape></m:FolderShape><m:FolderIds>`+ids.String()+`</m:FolderIds></m:GetFolder>`)
	knownIDs := map[string]bool{}
	deletedID := ""
	messages := response.all("GetFolderResponseMessage")
	if len(messages) != len(known) {
		panic(fmt.Errorf("Exchange returned %d of %d distinguished folders", len(messages), len(known)))
	}
	for index, message := range messages {
		id := message.first("FolderId").Attr["Id"]
		if id == "" {
			panic(fmt.Errorf("Exchange returned an empty %s folder ID", known[index]))
		}
		knownIDs[id] = true
		if known[index] == "deleteditems" {
			deletedID = id
		}
	}

	parents := map[string]string{}
	candidates := map[string]bool{}
	for offset := 0; offset < 100000; offset += 100 {
		operation := `<m:FindFolder Traversal="Deep"><m:FolderShape><t:BaseShape>IdOnly</t:BaseShape><t:AdditionalProperties><t:FieldURI FieldURI="folder:ParentFolderId"/></t:AdditionalProperties></m:FolderShape><m:IndexedPageFolderView MaxEntriesReturned="100" Offset="` + strconv.Itoa(offset) + `" BasePoint="Beginning"/><m:ParentFolderIds>` + ewsFolder(source, "msgfolderroot") + `</m:ParentFolderIds></m:FindFolder>`
		page := q.ews(source, operation)
		folders := page.first("Folders").Children
		for _, folder := range folders {
			id := folder.first("FolderId").Attr["Id"]
			if id == "" {
				panic(fmt.Errorf("Exchange folder listing contains an empty ID"))
			}
			parents[id] = folder.first("ParentFolderId").Attr["Id"]
			if folder.Name == "Folder" && !knownIDs[id] {
				candidates[id] = true
			}
		}
		if page.first("RootFolder").Attr["IncludesLastItemInRange"] == "true" {
			break
		}
		if len(folders) == 0 {
			panic(fmt.Errorf("Exchange folder listing did not advance"))
		}
	}
	customIDs := make([]string, 0, len(candidates))
	for id := range candidates {
		// The deleted-items subtree is not mail to import, even if it contains
		// user-created folders with ordinary message items.
		excluded := false
		seen := map[string]bool{}
		for ancestor := id; ancestor != "" && !seen[ancestor]; ancestor = parents[ancestor] {
			if ancestor == deletedID {
				excluded = true
				break
			}
			seen[ancestor] = true
		}
		if !excluded {
			customIDs = append(customIDs, id)
		}
	}
	sort.Strings(customIDs)
	specs := make([]exchangeMailSpec, 0, len(customIDs))
	for _, id := range customIDs {
		digest := fmt.Sprintf("%x", sha256.Sum256([]byte(id)))[:24]
		specs = append(specs, exchangeMailSpec{folder: `<t:FolderId Id="` + esc(id) + `"/>`, cursorFolder: "folder:" + digest, filterField: "item:LastModifiedTime", movedFolder: true, modifiedCursor: true})
	}
	return specs
}

// ResolveNames accepts a legacy Exchange DN and returns its current SMTP
// address. A display name alone is not a safe substitute: names are ambiguous.
func (q *request) resolveExchangeAddress(source M, address string, cache map[string]string) string {
	if !legacyExchangeAddress(address) {
		return address
	}
	key := strings.ToLower(strings.TrimSpace(address))
	if resolved, ok := cache[key]; ok {
		return resolved
	}
	cache[key] = ""
	defer func() {
		// A directory lookup must not make calendar synchronization fail.
		_ = recover()
	}()
	response := q.ewsAllow(source, `<m:ResolveNames ReturnFullContactData="false" SearchScope="ActiveDirectory"><m:UnresolvedEntry>`+esc(address)+`</m:UnresolvedEntry></m:ResolveNames>`, map[string]bool{"ErrorNameResolutionNoResults": true, "ErrorNameResolutionMultipleResults": true})
	resolutions := response.all("Resolution")
	if len(resolutions) != 1 || response.first("ResolutionSet").Attr["IncludesLastItemInRange"] == "false" {
		return ""
	}
	mailbox := resolutions[0].first("Mailbox")
	resolved := strings.TrimSpace(mailbox.first("EmailAddress").Text)
	if routing := mailbox.first("RoutingType").Text; routing != "" && !strings.EqualFold(routing, "SMTP") {
		return ""
	}
	parsed, err := mail.ParseAddress(resolved)
	if err != nil || parsed.Address != resolved || legacyExchangeAddress(resolved) {
		return ""
	}
	cache[key] = resolved
	return resolved
}

func (q *request) backfillExchangeMeetingAddresses(source M, cache map[string]string) {
	sourceID := str(source, "id")
	const cursorKey = "exchange_legacy_address_backfill_v1"
	if last := timestamp(q.cursor(sourceID, cursorKey)); last != nil && time.Since(*last) < 24*time.Hour {
		return
	}
	for _, meeting := range q.rows("SELECT * FROM meetings WHERE source_id=$1 AND (organizer::text ILIKE '%/O=%' OR attendees::text ILIKE '%/O=%')", sourceID) {
		updates := M{}
		organizer := copyMap(meetingPerson(meeting["organizer"]))
		if old := str(organizer, "address"); legacyExchangeAddress(old) {
			if resolved := q.resolveExchangeAddress(source, old, cache); resolved != "" {
				organizer["address"] = resolved
				updates["organizer"] = organizer
			}
		}
		attendees := meetingAttendees(meeting["attendees"])
		changed := false
		for i, value := range attendees {
			person := copyMap(meetingPerson(value))
			if old := str(person, "address"); legacyExchangeAddress(old) {
				if resolved := q.resolveExchangeAddress(source, old, cache); resolved != "" {
					person["address"] = resolved
					attendees[i] = person
					changed = true
				}
			}
		}
		if changed {
			updates["attendees"] = attendees
		}
		if len(updates) > 0 {
			q.update("meetings", meeting["id"], updates)
		}
	}
	q.setCursor(sourceID, cursorKey, time.Now().UTC().Format(time.RFC3339))
}
func (q *request) exchangeSync(source M, testOnly bool) int {
	if testOnly {
		q.ews(source, `<m:GetFolder><m:FolderShape><t:BaseShape>IdOnly</t:BaseShape></m:FolderShape><m:FolderIds>`+ewsFolder(source, "inbox")+ewsFolder(source, "sentitems")+`</m:FolderIds></m:GetFolder>`)
		return 0
	}
	count := 0
	sourceID := str(source, "id")
	settings := q.settings()
	specs := []exchangeMailSpec{
		{folder: ewsFolder(source, "inbox"), cursorFolder: "inbox", direction: "INCOMING", filterField: "item:DateTimeReceived"},
		{folder: ewsFolder(source, "sentitems"), cursorFolder: "sent", direction: "OUTGOING", filterField: "item:DateTimeSent"},
		// The normal scans retain historical mail order. Change scans also
		// discover older messages moved into these folders after that scan.
		{folder: ewsFolder(source, "inbox"), cursorFolder: "inbox_modified", direction: "INCOMING", filterField: "item:LastModifiedTime", modifiedCursor: true},
		{folder: ewsFolder(source, "sentitems"), cursorFolder: "sent_modified", direction: "OUTGOING", filterField: "item:LastModifiedTime", modifiedCursor: true},
	}
	specs = append(specs, q.exchangeMailFolders(source)...)
	ownAddresses := q.ownMeetingAddresses()
	ownAddresses[strings.ToLower(strings.TrimSpace(str(obj(source, "settings"), "primary_smtp_address")))] = true
	for _, spec := range specs {
		cursorFolder := spec.cursorFolder
		key := "exchange_time:" + cursorFolder
		progressKey := "exchange_progress:" + cursorFolder
		since := time.Now().UTC().AddDate(0, 0, -int(num(obj(settings, "communication_sources"), "initial_sync_days")))
		latest := since
		if previous := timestamp(q.cursor(sourceID, key)); previous != nil {
			since = previous.Add(-5 * time.Minute)
			latest = *previous
		}
		type mailProgress struct {
			Since  time.Time `json:"since"`
			Latest time.Time `json:"latest"`
			Offset int       `json:"offset"`
			Start  int       `json:"start"`
		}
		progress := mailProgress{Since: since, Latest: latest}
		if raw := q.cursor(sourceID, progressKey); raw != "" {
			if json.Unmarshal([]byte(raw), &progress) != nil || progress.Since.IsZero() || progress.Offset < 0 || progress.Start < 0 {
				panic(fmt.Errorf("invalid Exchange mail checkpoint for %s", cursorFolder))
			}
			since, latest = progress.Since, progress.Latest
		}
		for offset := progress.Offset; offset < 100000; offset += 100 {
			request := exchangeclient.FindItem(spec.folder, spec.filterField, since, offset)
			page := q.ews(source, request)
			ids := page.first("Items").all("ItemId")
			if len(ids) == 0 {
				break
			}
			first := 0
			if offset == progress.Offset {
				first = min(progress.Start, len(ids))
			}
			for start := first; start < len(ids); start += 20 {
				end := min(start+20, len(ids))
				var items strings.Builder
				for _, id := range ids[start:end] {
					items.WriteString(`<t:ItemId Id="` + esc(id.Attr["Id"]) + `"/>`)
				}
				// A message can be deleted or moved after FindItem. EWS reports that
				// item as missing while returning the other messages in this batch.
				response := q.ewsAllow(source, `<m:GetItem><m:ItemShape><t:BaseShape>AllProperties</t:BaseShape><t:IncludeMimeContent>true</t:IncludeMimeContent><t:BodyType>Text</t:BodyType></m:ItemShape><m:ItemIds>`+items.String()+`</m:ItemIds></m:GetItem>`, map[string]bool{"ErrorItemNotFound": true})
				for _, container := range response.all("Items") {
					for _, item := range container.Children {
						mime := item.first("MimeContent").Text
						if mime == "" {
							continue
						}
						raw := must(base64.StdEncoding.DecodeString(mime))
						parsed := must(parseMail(raw, item.first("ItemId").Attr["Id"]))
						if id := item.first("ConversationId").Attr["Id"]; id != "" {
							parsed.Event["thread_external_id"] = id
						}
						field := "DateTimeReceived"
						if spec.direction == "OUTGOING" {
							field = "DateTimeSent"
						}
						if occurred := timestamp(item.first(field).Text); occurred != nil {
							parsed.Event["occurred_at"] = *occurred
							if !spec.modifiedCursor && occurred.After(latest) {
								latest = *occurred
							}
						}
						if spec.modifiedCursor {
							if modified := timestamp(item.first("LastModifiedTime").Text); modified != nil && modified.After(latest) {
								latest = *modified
							}
						}
						calendar := obj(obj(parsed.Event, "raw_headers"), "Calendar-Event")
						if len(calendar) > 0 {
							location := must(time.LoadLocation(str(obj(settings, "server"), "timezone")))
							for _, key := range []string{"starts_at", "ends_at"} {
								if t := timestamp(calendar[key]); t != nil {
									_, offset := t.Zone()
									if offset == 0 {
										calendar[key] = time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, location).Format(time.RFC3339)
									}
								}
							}
						}
						direction := spec.direction
						if spec.movedFolder {
							direction = "INCOMING"
							if addresses, err := mail.ParseAddressList(str(parsed.Event, "author")); err == nil {
								for _, address := range addresses {
									if ownAddresses[strings.ToLower(address.Address)] {
										direction = "OUTGOING"
										break
									}
								}
							}
							if direction == "OUTGOING" {
								if sent := timestamp(item.first("DateTimeSent").Text); sent != nil {
									parsed.Event["occurred_at"] = *sent
								}
							}
						}
						if q.persistMail(source, direction, parsed) {
							count++
						}
					}
				}
				progress = mailProgress{Since: since, Latest: latest, Offset: offset, Start: end}
				if end == len(ids) {
					progress.Offset, progress.Start = offset+100, 0
				}
				q.setCursor(sourceID, progressKey, string(must(json.Marshal(progress))))
				q.checkpointSource(sourceID)
			}
			if page.first("RootFolder").Attr["IncludesLastItemInRange"] == "true" {
				break
			}
		}
		q.setCursor(sourceID, key, latest.Format(time.RFC3339Nano))
		q.setCursor(sourceID, progressKey, "")
		q.checkpointSource(sourceID)
	}
	count += q.exchangeCalendar(source)
	return count
}
func (q *request) exchangeCalendar(source M) int {
	sourceID := str(source, "id")
	progressKey := "exchange_calendar_progress"
	rawProgress := q.cursor(sourceID, progressKey)
	if last := timestamp(q.cursor(sourceID, "exchange_calendar_sync")); rawProgress == "" && last != nil && time.Since(*last) < 15*time.Minute {
		return 0
	}
	now := time.Now().UTC()
	type calendarProgress struct {
		Now  time.Time `json:"now"`
		From time.Time `json:"from"`
		Seen []string  `json:"seen"`
	}
	progress := calendarProgress{}
	if rawProgress != "" {
		if json.Unmarshal([]byte(rawProgress), &progress) != nil || progress.Now.IsZero() || progress.From.IsZero() {
			panic(fmt.Errorf("invalid Exchange calendar checkpoint"))
		}
		now = progress.Now
	}
	// Calendar invitations may need manual linking after the mail-sync depth
	// has elapsed. Keep a wider calendar window for older meeting results.
	start, end := now.AddDate(0, 0, -90), now.AddDate(0, 0, 365)
	from := start
	if rawProgress != "" {
		if progress.From.Before(start) || progress.From.After(end) {
			panic(fmt.Errorf("Exchange calendar checkpoint is outside the scan window"))
		}
		from = progress.From
	}
	count := 0
	seen := map[string]bool{}
	for _, id := range progress.Seen {
		seen[id] = true
	}
	own := q.ownMeetingAddresses()
	resolvedAddresses := map[string]string{}
	mailbox := func(node *xmlNode) M {
		return M{"name": node.first("Name").Text, "address": node.first("EmailAddress").Text}
	}
	attendeesOf := func(item *xmlNode) []M {
		attendees := []M{}
		for _, name := range []string{"RequiredAttendees", "OptionalAttendees", "Resources"} {
			for _, attendee := range item.first(name).all("Attendee") {
				attendees = append(attendees, mailbox(attendee))
			}
		}
		return attendees
	}
	type calendarItem struct {
		find, detail                     *xmlNode
		uid, series, external, changeKey string
		previous                         M
	}
	for from.Before(end) {
		to := from.AddDate(0, 0, 31)
		if to.After(end) {
			to = end
		}
		response := q.ews(source, `<m:FindItem Traversal="Shallow"><m:ItemShape><t:BaseShape>AllProperties</t:BaseShape><t:BodyType>Text</t:BodyType></m:ItemShape><m:CalendarView MaxEntriesReturned="500" StartDate="`+from.Format(time.RFC3339)+`" EndDate="`+to.Format(time.RFC3339)+`"/><m:ParentFolderIds>`+ewsFolder(source, "calendar")+`</m:ParentFolderIds></m:FindItem>`)
		if response.first("RootFolder").Attr["IncludesLastItemInRange"] == "false" {
			panic(fmt.Errorf("Exchange calendar window exceeds 500 items; cursor not advanced"))
		}
		items := []*calendarItem{}
		for _, item := range response.all("CalendarItem") {
			starts, ends := timestamp(item.first("Start").Text), timestamp(item.first("End").Text)
			if starts == nil || ends == nil {
				continue
			}
			uid := item.first("UID").Text
			if uid == "" {
				uid = item.first("ItemId").Attr["Id"]
			}
			recurring := item.first("IsRecurring").Text == "true" || item.first("CalendarItemType").Text == "Occurrence" || item.first("CalendarItemType").Text == "Exception"
			series := uid
			if recurring {
				original := timestamp(item.first("OriginalStart").Text)
				if original == nil {
					original = starts
				}
				stamp := original.UTC().Format("2006-01-02T15:04:05.999999") + "+00:00"
				digest := fmt.Sprintf("%x", sha256.Sum256([]byte(series+"\x00"+stamp)))[:24]
				suffix := "::" + stamp + "::" + digest
				uid = string([]rune(series)[:min(len([]rune(series)), 512-len([]rune(suffix)))]) + suffix
			}
			external := "calendar:" + fmt.Sprintf("%x", sha256.Sum256([]byte(uid)))
			rows := q.rows("SELECT * FROM communication_events WHERE source_id=$1 AND external_id=$2", sourceID, external)
			entry := &calendarItem{find: item, uid: uid, series: series, external: external, changeKey: item.first("ItemId").Attr["ChangeKey"]}
			if len(rows) > 0 {
				entry.previous = rows[0]
			}
			items = append(items, entry)
		}
		// FindItem's calendar view can omit the attendee collections even with
		// AllProperties. Retrieve full items in small batches, as EWS recommends.
		pending := []*calendarItem{}
		for _, entry := range items {
			previous := obj(obj(entry.previous, "raw_headers"), "Calendar-Event")
			if entry.find.first("ItemId").Attr["Id"] == "" ||
				(entry.changeKey != "" && boolean(previous, "details_loaded") && boolean(previous, "legacy_address_checked") && str(previous, "exchange_change_key") == entry.changeKey) {
				continue
			}
			pending = append(pending, entry)
		}
		for i := 0; i < len(pending); i += 10 {
			batch := pending[i:min(i+10, len(pending))]
			var ids strings.Builder
			byID := map[string]*calendarItem{}
			for _, entry := range batch {
				id := entry.find.first("ItemId").Attr["Id"]
				ids.WriteString(`<t:ItemId Id="` + esc(id) + `"/>`)
				byID[id] = entry
			}
			details := q.ewsAllow(source, `<m:GetItem><m:ItemShape><t:BaseShape>AllProperties</t:BaseShape><t:BodyType>Text</t:BodyType></m:ItemShape><m:ItemIds>`+ids.String()+`</m:ItemIds></m:GetItem>`, map[string]bool{"ErrorItemNotFound": true, "ErrorCalendarOccurrenceIsDeletedFromRecurrence": true})
			for _, item := range details.all("CalendarItem") {
				if entry := byID[item.first("ItemId").Attr["Id"]]; entry != nil {
					entry.detail = item
				}
			}
		}
		for _, entry := range items {
			item, uid, series, external := entry.find, entry.uid, entry.series, entry.external
			starts, ends := timestamp(item.first("Start").Text), timestamp(item.first("End").Text)
			recurring := item.first("IsRecurring").Text == "true" || item.first("CalendarItemType").Text == "Occurrence" || item.first("CalendarItemType").Text == "Exception"
			if seen[external] {
				continue
			}
			seen[external] = true
			organizer := mailbox(item.first("Organizer"))
			attendees := attendeesOf(item)
			body := item.first("Body").Text
			loaded := len(attendees) > 0
			if entry.detail != nil {
				if entry.detail.first("Organizer").Name != "" {
					organizer = mailbox(entry.detail.first("Organizer"))
				}
				attendees = attendeesOf(entry.detail)
				if entry.detail.first("Body").Name != "" {
					body = entry.detail.first("Body").Text
				}
				loaded = true
			} else if previous := obj(obj(entry.previous, "raw_headers"), "Calendar-Event"); entry.changeKey != "" && boolean(previous, "details_loaded") && str(previous, "exchange_change_key") == entry.changeKey {
				organizer = meetingPerson(previous["organizer"])
				attendees = []M{}
				for _, attendee := range meetingAttendees(previous["attendees"]) {
					attendees = append(attendees, meetingPerson(attendee))
				}
				body = str(entry.previous, "body")
				loaded = true
			}
			organizer["address"] = q.resolveExchangeAddress(source, str(organizer, "address"), resolvedAddresses)
			for _, attendee := range attendees {
				attendee["address"] = q.resolveExchangeAddress(source, str(attendee, "address"), resolvedAddresses)
			}
			people, visible := meetingForDisplay(M{"organizer": organizer, "attendees": attendees}, own)
			if !visible {
				continue
			}
			organizer = meetingPerson(people["organizer"])
			attendees = []M{}
			for _, attendee := range meetingAttendees(people["attendees"]) {
				attendees = append(attendees, meetingPerson(attendee))
			}
			status, method := "CONFIRMED", "REQUEST"
			if item.first("IsCancelled").Text == "true" {
				status, method = "CANCELLED", "CANCEL"
			}
			title := item.first("Subject").Text
			if title == "" {
				title = "Встреча"
			}
			calendar := M{"uid": uid, "series_uid": series, "title": bounded(title, 500), "starts_at": starts.Format(time.RFC3339), "ends_at": ends.Format(time.RFC3339), "all_day": item.first("IsAllDayEvent").Text == "true", "location": item.first("Location").Text, "organizer": people["organizer"], "attendees": attendees, "status": status, "method": method, "calendar_view": true, "recurring": recurring}
			if entry.changeKey != "" {
				calendar["exchange_change_key"] = entry.changeKey
				calendar["details_loaded"] = loaded
				calendar["legacy_address_checked"] = entry.detail != nil || (boolean(obj(obj(entry.previous, "raw_headers"), "Calendar-Event"), "legacy_address_checked") && loaded)
			}
			occurred := now
			if modified := timestamp(item.first("LastModifiedTime").Text); modified != nil {
				occurred = *modified
			}
			participants := append([]M{}, attendees...)
			if people["organizer"] != nil {
				participants = append([]M{organizer}, participants...)
			}
			event := M{"source_id": sourceID, "source_type": "exchange", "external_id": external, "event_type": "meeting_invitation", "direction": "INTERNAL", "thread_external_id": "calendar-series:" + fmt.Sprintf("%x", sha256.Sum256([]byte(series))), "subject": bounded(title, 500), "author": organizer["address"], "participants": participants, "occurred_at": occurred, "body": body, "raw_headers": M{"Calendar-Event": calendar, "Calendar-View": true}, "content_hash": hash([]any{calendar, body})}
			if entry.previous == nil {
				q.insert("communication_events", event)
				count++
			} else if entry.previous["content_hash"] != event["content_hash"] {
				previousCalendar := copyMap(obj(obj(entry.previous, "raw_headers"), "Calendar-Event"))
				delete(previousCalendar, "legacy_address_checked")
				withoutMarker := copyMap(calendar)
				delete(withoutMarker, "legacy_address_checked")
				if hash([]any{previousCalendar, str(entry.previous, "body")}) == hash([]any{withoutMarker, body}) {
					q.update("communication_events", entry.previous["id"], M{"raw_headers": event["raw_headers"], "content_hash": event["content_hash"]})
					continue
				}
				delete(event, "source_id")
				event["analysis_state"] = "PENDING"
				q.update("communication_events", entry.previous["id"], event)
				count++
			}
		}
		from = to
		ids := make([]string, 0, len(seen))
		for id := range seen {
			ids = append(ids, id)
		}
		q.setCursor(sourceID, progressKey, string(must(json.Marshal(calendarProgress{Now: now, From: from, Seen: ids}))))
		q.checkpointSource(sourceID)
	}
	for _, event := range q.rows("SELECT * FROM communication_events WHERE source_id=$1 AND event_type='meeting_invitation' AND external_id LIKE 'calendar:%'", sourceID) {
		if seen[str(event, "external_id")] {
			continue
		}
		headers := obj(event, "raw_headers")
		payload := obj(headers, "Calendar-Event")
		t := timestamp(payload["starts_at"])
		if !boolean(payload, "calendar_view") || t == nil || t.Before(start) || t.After(end) || payload["status"] == "CANCELLED" {
			continue
		}
		payload["status"] = "CANCELLED"
		payload["method"] = "CANCEL"
		headers["Calendar-Event"] = payload
		q.update("communication_events", event["id"], M{"raw_headers": headers, "content_hash": hash(headers), "analysis_state": "PENDING", "analysis_error": nil, "next_analysis_at": nil})
		count++
	}
	q.backfillExchangeMeetingAddresses(source, resolvedAddresses)
	q.setCursor(sourceID, "exchange_calendar_sync", now.Format(time.RFC3339))
	q.setCursor(sourceID, progressKey, "")
	return count
}
