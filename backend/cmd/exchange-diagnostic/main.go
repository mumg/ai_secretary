// Command exchange-diagnostic checks Exchange using the application's EWS client.
// Credentials are never accepted as command-line arguments or printed.
package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/mumg/ai_secretary/backend/internal/exchangeclient"
)

type input struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
	AuthType string `json:"auth_type"`
}

const defaultEWSURL = "https://e-mail.mts.ru/EWS/Exchange.asmx"

func promptInput() (input, error) {
	r := bufio.NewReader(os.Stdin)
	ask := func(label string) (string, error) {
		fmt.Print(label)
		line, err := r.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		return strings.TrimSpace(line), nil
	}
	var cfg input
	var err error
	cfg.URL, err = ask("EWS URL [" + defaultEWSURL + "]: ")
	if err != nil {
		return cfg, err
	}
	if cfg.URL == "" {
		cfg.URL = defaultEWSURL
	}
	cfg.AuthType, err = ask("Auth type [ntlm/basic/digest/noauth] (default ntlm): ")
	if err != nil {
		return cfg, err
	}
	cfg.Username, err = ask("Exchange username: ")
	if err != nil {
		return cfg, err
	}
	if !strings.EqualFold(cfg.AuthType, "noauth") {
		fmt.Print("Exchange password (hidden): ")
		cfg.Password, err = readPassword(r)
		fmt.Println()
		if err != nil {
			return cfg, err
		}
	}
	return cfg, nil
}

func validate(cfg *input) error {
	endpoint, err := url.Parse(cfg.URL)
	if err != nil || endpoint.Scheme != "https" || endpoint.Hostname() == "" || endpoint.User != nil {
		return errors.New("EWS URL must be HTTPS without embedded credentials")
	}
	cfg.AuthType = strings.ToLower(strings.TrimSpace(cfg.AuthType))
	if cfg.AuthType == "" {
		cfg.AuthType = "ntlm"
	}
	if cfg.AuthType != "ntlm" && cfg.AuthType != "basic" && cfg.AuthType != "digest" && cfg.AuthType != "noauth" {
		return errors.New("auth type must be ntlm, basic, digest or noauth")
	}
	if cfg.AuthType != "noauth" && (cfg.Username == "" || cfg.Password == "") {
		return errors.New("username and password are required")
	}
	return nil
}

func errorKind(err error) string {
	var dns *net.DNSError
	var tlsErr *tls.CertificateVerificationError
	var netErr net.Error
	switch {
	case errors.As(err, &dns):
		return "DNS error"
	case errors.As(err, &tlsErr):
		return "TLS certificate verification error"
	case errors.As(err, &netErr) && netErr.Timeout():
		return "timeout"
	case strings.Contains(err.Error(), "malformed HTTP response"):
		return "HTTP protocol mismatch"
	case errors.Is(err, io.EOF):
		return "connection closed by server"
	default:
		return fmt.Sprintf("network error (%T)", err)
	}
}

type soapResult struct {
	codes      []string
	rootFolder bool
	messages   []mailMessage
}

type mailMessage struct {
	ItemID struct {
		ID string `xml:"Id,attr"`
	} `xml:"ItemId"`
	Subject string `xml:"Subject"`
	Date    string `xml:"DateTimeReceived"`
	From    struct {
		Mailbox struct {
			Address string `xml:"EmailAddress"`
		} `xml:"Mailbox"`
	} `xml:"From"`
}

func parseSOAP(body io.Reader) (soapResult, error) {
	result := soapResult{}
	decoder := xml.NewDecoder(body)
	for {
		token, err := decoder.Token()
		if errors.Is(err, io.EOF) {
			return result, nil
		}
		if err != nil {
			return soapResult{}, errors.New("invalid EWS XML response")
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "ResponseCode":
			var code string
			if err := decoder.DecodeElement(&code, &start); err != nil {
				return soapResult{}, errors.New("invalid EWS response code")
			}
			result.codes = append(result.codes, code)
		case "RootFolder":
			result.rootFolder = true
		case "Message", "MeetingRequest", "MeetingResponse", "MeetingCancellation":
			var message mailMessage
			if err := decoder.DecodeElement(&message, &start); err != nil {
				return soapResult{}, errors.New("invalid EWS message")
			}
			result.messages = append(result.messages, message)
		}
	}
}

func checkEWS(ctx context.Context, cfg input, operation string) (soapResult, error) {
	status, body, err := exchangeclient.Do(ctx, exchangeclient.Config{URL: cfg.URL, Username: cfg.Username, Password: cfg.Password, AuthType: cfg.AuthType}, operation)
	if err != nil {
		return soapResult{}, errors.New(errorKind(err))
	}
	if status != 200 {
		return soapResult{}, fmt.Errorf("HTTP %d", status)
	}
	result, err := parseSOAP(bytes.NewReader(body))
	if err != nil {
		return soapResult{}, err
	}
	if len(result.codes) == 0 {
		return soapResult{}, errors.New("EWS response code missing")
	}
	for _, code := range result.codes {
		if code != "NoError" {
			return soapResult{}, fmt.Errorf("EWS response code %s", code)
		}
	}
	return result, nil
}

func checkMail(ctx context.Context, cfg input) ([]mailMessage, error) {
	// Without a Mailbox element EWS selects the mailbox of the authenticated user.
	inbox := `<t:DistinguishedFolderId Id="inbox"/>`
	getFolder := `<m:GetFolder><m:FolderShape><t:BaseShape>IdOnly</t:BaseShape></m:FolderShape><m:FolderIds>` + inbox + `</m:FolderIds></m:GetFolder>`
	if _, err := checkEWS(ctx, cfg, getFolder); err != nil {
		return nil, fmt.Errorf("authentication or folder access: %w", err)
	}
	list := `<m:FindItem Traversal="Shallow"><m:ItemShape><t:BaseShape>IdOnly</t:BaseShape></m:ItemShape><m:IndexedPageItemView MaxEntriesReturned="10" Offset="0" BasePoint="Beginning"/><m:SortOrder><t:FieldOrder Order="Descending"><t:FieldURI FieldURI="item:DateTimeReceived"/></t:FieldOrder></m:SortOrder><m:ParentFolderIds>` + inbox + `</m:ParentFolderIds></m:FindItem>`
	result, err := checkEWS(ctx, cfg, list)
	if err != nil {
		return nil, fmt.Errorf("mail listing: %w", err)
	}
	if !result.rootFolder {
		return nil, errors.New("mail listing: EWS RootFolder missing")
	}
	if len(result.messages) == 0 {
		return []mailMessage{}, nil
	}
	var ids strings.Builder
	for _, message := range result.messages {
		if message.ItemID.ID == "" {
			return nil, errors.New("mail listing: EWS ItemId missing")
		}
		ids.WriteString(`<t:ItemId Id="` + exchangeclient.Escape(message.ItemID.ID) + `"/>`)
	}
	getItems := `<m:GetItem><m:ItemShape><t:BaseShape>AllProperties</t:BaseShape><t:IncludeMimeContent>true</t:IncludeMimeContent><t:BodyType>Text</t:BodyType></m:ItemShape><m:ItemIds>` + ids.String() + `</m:ItemIds></m:GetItem>`
	full, err := checkEWS(ctx, cfg, getItems)
	if err != nil {
		return nil, fmt.Errorf("mail details: %w", err)
	}
	if len(full.messages) == 0 {
		return nil, errors.New("mail details: EWS returned no messages")
	}
	return full.messages, nil
}

func singleLine(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

func run() int {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "Exchange diagnostic. Run without arguments for interactive input, or pipe JSON with url, username, password, auth_type.")
	}
	flag.Parse()
	if flag.NArg() != 0 {
		flag.Usage()
		return 2
	}
	var cfg input
	var err error
	if info, statErr := os.Stdin.Stat(); statErr == nil && info.Mode()&os.ModeCharDevice != 0 {
		cfg, err = promptInput()
	} else {
		err = json.NewDecoder(io.LimitReader(os.Stdin, 16<<10)).Decode(&cfg)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "Invalid diagnostic input:", err)
		return 2
	}
	if err = validate(&cfg); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 2
	}
	fmt.Println("Checking Exchange EWS authentication and mailbox access...")
	messages, err := checkMail(context.Background(), cfg)
	if err != nil {
		fmt.Fprintln(os.Stderr, "Exchange diagnostic failed:", err)
		return 1
	}
	fmt.Printf("Exchange authentication and Inbox access: OK\nLatest messages: %d\n", len(messages))
	for i, message := range messages {
		fmt.Printf("%2d. %s | %s | %s\n", i+1, singleLine(message.Date), singleLine(message.From.Mailbox.Address), singleLine(message.Subject))
	}
	return 0
}

func main() { os.Exit(run()) }
