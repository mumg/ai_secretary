package gatewaylink

import (
	"net/http"
)

// ExplicitProxyTransport never falls back to direct access. Callers that select
// a corporate proxy must not bypass it when it is unavailable.
func ExplicitProxyTransport(base *http.Transport, settings ProxySettings) (*http.Transport, error) {
	u, err := proxyURL(settings)
	if err != nil {
		return nil, err
	}
	t := base.Clone()
	t.Proxy = nil
	if u != nil {
		if settings.AuthMode == "ntlm" {
			t.DialContext = ntlmProxyDialer(u, settings)
		} else {
			t.Proxy = http.ProxyURL(u)
		}
	}
	return t, nil
}
