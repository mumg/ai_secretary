package server

import (
	"context"
	"encoding/base64"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/gatewaylink"
)

// A short-lived, authenticated loopback proxy gives a repository adapter the
// selected route (including NTLM) without disclosing the corporate proxy secret.
func repositoryProxy(ctx context.Context, origin string, mode string, settings gatewaylink.ProxySettings) (string, func(), error) {
	u, err := skillCatalogURL(origin)
	if err != nil {
		return "", nil, err
	}
	if mode == "system" || mode == "" {
		p, e := http.ProxyFromEnvironment(&http.Request{URL: u})
		if e != nil {
			return "", nil, e
		}
		settings = gatewaylink.ProxySettings{}
		if p != nil {
			copy := *p
			if p.User != nil {
				settings.Username = p.User.Username()
				settings.Password, _ = p.User.Password()
				copy.User = nil
			}
			settings.URL = copy.String()
		}
	}
	if mode == "direct" {
		settings = gatewaylink.ProxySettings{}
	}
	dial, err := gatewaylink.ProxyTunnelDialer(settings)
	if err != nil {
		return "", nil, err
	}
	client, err := skillCatalogClient("custom", settings)
	if settings.URL == "" {
		client, err = skillCatalogClient("direct", settings)
	}
	if err != nil {
		return "", nil, err
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	secret := pluginSecret()
	authorization := "Basic " + base64.StdEncoding.EncodeToString([]byte("catalog:"+secret))
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	allowed := net.JoinHostPort(u.Hostname(), port)
	var mu sync.Mutex
	connections := map[net.Conn]bool{}
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Proxy-Authorization") != authorization {
			http.Error(w, "Proxy authentication required", 407)
			return
		}
		if r.Method == http.MethodConnect {
			if r.Host != allowed {
				http.Error(w, "Host denied", 403)
				return
			}
			remote, e := dial(ctx, "tcp", r.Host)
			if e != nil {
				http.Error(w, "Upstream unavailable", 502)
				return
			}
			local, buffer, e := w.(http.Hijacker).Hijack()
			if e != nil {
				remote.Close()
				return
			}
			mu.Lock()
			connections[local] = true
			connections[remote] = true
			mu.Unlock()
			defer func() {
				local.Close()
				remote.Close()
				mu.Lock()
				delete(connections, local)
				delete(connections, remote)
				mu.Unlock()
			}()
			_ = local.SetDeadline(time.Now().Add(60 * time.Second))
			_ = remote.SetDeadline(time.Now().Add(60 * time.Second))
			_, _ = buffer.WriteString("HTTP/1.1 200 Connection Established\r\n\r\n")
			if buffer.Flush() != nil {
				return
			}
			done := make(chan struct{})
			go func() { _, _ = io.Copy(remote, buffer); remote.Close(); close(done) }()
			_, _ = io.Copy(local, remote)
			local.Close()
			<-done
			return
		}
		if r.URL.Scheme != u.Scheme || r.URL.Host != u.Host {
			http.Error(w, "Host denied", 403)
			return
		}
		request := r.Clone(ctx)
		request.RequestURI = ""
		request.Header = request.Header.Clone()
		request.Header.Del("Proxy-Authorization")
		response, e := client.Do(request)
		if e != nil {
			http.Error(w, "Upstream unavailable", 502)
			return
		}
		defer response.Body.Close()
		for key, values := range response.Header {
			for _, value := range values {
				w.Header().Add(key, value)
			}
		}
		w.WriteHeader(response.StatusCode)
		_, _ = io.Copy(w, response.Body)
	})}
	go func() { _ = server.Serve(listener) }()
	cleanup := func() {
		_ = server.Close()
		client.CloseIdleConnections()
		mu.Lock()
		for conn := range connections {
			_ = conn.Close()
		}
		mu.Unlock()
	}
	address := (&url.URL{Scheme: "http", Host: listener.Addr().String(), User: url.UserPassword("catalog", secret)}).String()
	return address, cleanup, nil
}
