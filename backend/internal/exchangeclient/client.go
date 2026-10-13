package exchangeclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Azure/go-ntlmssp"
	"github.com/icholy/digest"
)

type Config struct {
	URL, Username, Password, AuthType string
}

type Diagnostics struct {
	AuthChallenges []string
	ContentType    string
	Server         string
	RedirectHost   string
	TLSVersion     string
	ResponseBytes  int64
	DiskCached     bool
}

const memoryResponseLimit = 64 << 20

// ResponseBody keeps small EWS responses in memory and spills larger ones to a
// private temporary file. Closing it always removes the temporary file.
type ResponseBody struct {
	reader io.ReadCloser
	path   string
}

func (b *ResponseBody) Read(p []byte) (int, error) { return b.reader.Read(p) }
func (b *ResponseBody) Close() error {
	err := b.reader.Close()
	if b.path != "" {
		if removeErr := os.Remove(b.path); err == nil {
			err = removeErr
		}
	}
	return err
}

func NTLMTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.ForceAttemptHTTP2 = false
	transport.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	transport.TLSClientConfig = &tls.Config{NextProtos: []string{"http/1.1"}}
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	transport.Protocols = protocols
	return transport
}

// Do uses the same authentication, SOAP envelope, timeout and HTTP behavior for
// the application connector and the standalone diagnostic.
func Do(ctx context.Context, cfg Config, operation string) (int, []byte, error) {
	status, body, _, err := DoDetailed(ctx, cfg, operation)
	return status, body, err
}

// DoDetailed exposes transport metadata useful when diagnosing every EWS call.
// Challenge payloads and redirect queries are deliberately excluded.
func DoDetailed(ctx context.Context, cfg Config, operation string) (int, []byte, Diagnostics, error) {
	status, response, diagnostic, err := DoDetailedSpool(ctx, cfg, operation)
	if err != nil {
		return status, nil, diagnostic, err
	}
	defer response.Close()
	body, err := io.ReadAll(response)
	return status, body, diagnostic, err
}

// DoDetailedSpool preserves a large response on disk until its caller finishes
// parsing it, avoiding the former silent 64 MiB truncation.
func DoDetailedSpool(ctx context.Context, cfg Config, operation string) (int, *ResponseBody, Diagnostics, error) {
	auth := strings.ToLower(cfg.AuthType)
	var transport http.RoundTripper = http.DefaultTransport
	if auth == "" || auth == "ntlm" {
		ntlmTransport := NTLMTransport()
		defer ntlmTransport.CloseIdleConnections()
		transport = ntlmssp.Negotiator{RoundTripper: ntlmTransport}
	} else if auth == "digest" {
		transport = &digest.Transport{Username: cfg.Username, Password: cfg.Password}
	} else if auth != "basic" && auth != "noauth" {
		return 0, nil, Diagnostics{}, fmt.Errorf("unsupported Exchange auth_type")
	}
	envelope := `<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" xmlns:m="http://schemas.microsoft.com/exchange/services/2006/messages" xmlns:t="http://schemas.microsoft.com/exchange/services/2006/types"><s:Header><t:RequestServerVersion Version="Exchange2013_SP1"/></s:Header><s:Body>` + operation + `</s:Body></s:Envelope>`
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL, strings.NewReader(envelope))
	if err != nil {
		return 0, nil, Diagnostics{}, err
	}
	req.Header.Set("Content-Type", "text/xml; charset=utf-8")
	if auth != "noauth" {
		req.SetBasicAuth(cfg.Username, cfg.Password)
	}
	client := http.Client{Transport: transport, Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return 0, nil, Diagnostics{}, err
	}
	defer response.Body.Close()
	diagnostic := Diagnostics{ContentType: response.Header.Get("Content-Type"), Server: response.Header.Get("Server")}
	for _, header := range response.Header.Values("WWW-Authenticate") {
		for _, challenge := range strings.Split(header, ",") {
			if fields := strings.Fields(strings.TrimSpace(challenge)); len(fields) > 0 {
				diagnostic.AuthChallenges = append(diagnostic.AuthChallenges, fields[0])
			}
		}
	}
	if location, parseErr := url.Parse(response.Header.Get("Location")); parseErr == nil {
		diagnostic.RedirectHost = location.Hostname()
	}
	if response.TLS != nil {
		diagnostic.TLSVersion = tls.VersionName(response.TLS.Version)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, memoryResponseLimit+1))
	diagnostic.ResponseBytes = int64(len(body))
	if err != nil {
		return response.StatusCode, nil, diagnostic, err
	}
	if len(body) <= memoryResponseLimit {
		return response.StatusCode, &ResponseBody{reader: io.NopCloser(bytes.NewReader(body))}, diagnostic, nil
	}
	file, err := os.CreateTemp("", "ai-secretary-ews-*")
	if err != nil {
		return response.StatusCode, nil, diagnostic, err
	}
	closeAndRemove := func() {
		file.Close()
		os.Remove(file.Name())
	}
	if _, err = file.Write(body); err == nil {
		var copied int64
		copied, err = io.Copy(file, response.Body)
		diagnostic.ResponseBytes += copied
	}
	if err == nil {
		_, err = file.Seek(0, io.SeekStart)
	}
	if err != nil {
		closeAndRemove()
		return response.StatusCode, nil, diagnostic, err
	}
	diagnostic.DiskCached = true
	return response.StatusCode, &ResponseBody{reader: file, path: file.Name()}, diagnostic, nil
}

func Escape(value string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(value))
	return b.String()
}

func Folder(name, mailbox string) string {
	return `<t:DistinguishedFolderId Id="` + Escape(name) + `"><t:Mailbox><t:EmailAddress>` + Escape(mailbox) + `</t:EmailAddress></t:Mailbox></t:DistinguishedFolderId>`
}

func FindItem(folder, field string, since time.Time, offset int) string {
	return `<m:FindItem Traversal="Shallow"><m:ItemShape><t:BaseShape>IdOnly</t:BaseShape></m:ItemShape><m:IndexedPageItemView MaxEntriesReturned="100" Offset="` + strconv.Itoa(offset) + `" BasePoint="Beginning"/><m:Restriction><t:IsGreaterThanOrEqualTo><t:FieldURI FieldURI="` + field + `"/><t:FieldURIOrConstant><t:Constant Value="` + since.Format(time.RFC3339) + `"/></t:FieldURIOrConstant></t:IsGreaterThanOrEqualTo></m:Restriction><m:SortOrder><t:FieldOrder Order="Ascending"><t:FieldURI FieldURI="` + field + `"/></t:FieldOrder></m:SortOrder><m:ParentFolderIds>` + folder + `</m:ParentFolderIds></m:FindItem>`
}
