// Command exchange-diagnostic checks an EWS endpoint without printing secrets.
// Credentials are accepted only as JSON on stdin, never as command arguments.
package main

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/Azure/go-ntlmssp"
)

type input struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	Password string `json:"password"`
}

const envelope = `<?xml version="1.0" encoding="utf-8"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/" xmlns:m="http://schemas.microsoft.com/exchange/services/2006/messages" xmlns:t="http://schemas.microsoft.com/exchange/services/2006/types"><s:Header><t:RequestServerVersion Version="Exchange2013_SP1"/></s:Header><s:Body><m:GetFolder><m:FolderShape><t:BaseShape>IdOnly</t:BaseShape></m:FolderShape><m:FolderIds><t:DistinguishedFolderId Id="inbox"/></m:FolderIds></m:GetFolder></s:Body></s:Envelope>`

func request(ctx context.Context, url string) (*http.Request, error) {
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, url, strings.NewReader(envelope))
	if err == nil {
		r.Header.Set("Content-Type", "text/xml; charset=utf-8")
	}
	return r, err
}

func http1Transport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ForceAttemptHTTP2 = false
	t.TLSNextProto = map[string]func(string, *tls.Conn) http.RoundTripper{}
	t.TLSClientConfig = &tls.Config{NextProtos: []string{"http/1.1"}}
	p := new(http.Protocols)
	p.SetHTTP1(true)
	t.Protocols = p
	return t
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
		return "HTTP protocol mismatch (HTTP/2 response to HTTP/1.1 client)"
	case errors.Is(err, io.EOF):
		return "connection closed by server"
	default:
		return fmt.Sprintf("network error (%T)", err)
	}
}

func check(label string, client *http.Client, cfg input, auth bool) {
	r, err := request(context.Background(), cfg.URL)
	if err != nil {
		fmt.Printf("%s: invalid URL\n", label)
		return
	}
	if auth {
		r.SetBasicAuth(cfg.Username, cfg.Password)
	}
	response, err := client.Do(r)
	if err != nil {
		fmt.Printf("%s: %s\n", label, errorKind(err))
		return
	}
	defer response.Body.Close()
	fmt.Printf("%s: HTTP %d, %s\n", label, response.StatusCode, response.Proto)
	if !auth || response.StatusCode != http.StatusOK {
		return
	}
	decoder := xml.NewDecoder(io.LimitReader(response.Body, 2<<20))
	for {
		token, err := decoder.Token()
		if err != nil {
			if err != io.EOF {
				fmt.Println("EWS: invalid XML response")
			}
			return
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == "ResponseCode" {
			var code string
			if decoder.DecodeElement(&code, &start) == nil {
				fmt.Println("EWS response code:", code)
			}
			return
		}
	}
}

func main() {
	var cfg input
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 16<<10)).Decode(&cfg); err != nil {
		fmt.Fprintln(os.Stderr, "Invalid diagnostic input")
		os.Exit(2)
	}
	if !strings.HasPrefix(cfg.URL, "https://") || cfg.Username == "" || cfg.Password == "" {
		fmt.Fprintln(os.Stderr, "HTTPS URL, username and password are required")
		os.Exit(2)
	}
	defaultClient := &http.Client{Timeout: 15 * time.Second}
	check("Default Go transport (without credentials)", defaultClient, cfg, false)
	t := http1Transport()
	defer t.CloseIdleConnections()
	check("NTLM over forced HTTP/1.1", &http.Client{Transport: ntlmssp.Negotiator{RoundTripper: t}, Timeout: 30 * time.Second}, cfg, true)
}
