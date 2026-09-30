package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestExchangeNTLMTransportUsesHTTP11WhenServerOffersHTTP2(t *testing.T) {
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("WWW-Authenticate", "NTLM")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	server.EnableHTTP2 = true
	server.StartTLS()
	defer server.Close()

	transport := exchangeNTLMTransport()
	transport.TLSClientConfig.RootCAs = server.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	transport.TLSClientConfig.InsecureSkipVerify = server.Client().Transport.(*http.Transport).TLSClientConfig.InsecureSkipVerify
	defer transport.CloseIdleConnections()
	if transport.Protocols.HTTP2() || !transport.Protocols.HTTP1() || len(transport.TLSClientConfig.NextProtos) != 1 || transport.TLSClientConfig.NextProtos[0] != "http/1.1" {
		t.Fatal("NTLM transport advertises HTTP/2")
	}
	client := &http.Client{Transport: transport}
	response, err := client.Get(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.ProtoMajor != 1 || response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("got %s %s; NTLM requires an HTTP/1.1 challenge", response.Proto, response.Status)
	}
}
