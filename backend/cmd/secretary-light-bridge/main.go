// secretary-light-bridge serves the bundled web UI on loopback and transports
// only user API requests through the gateway's mobile mTLS channel.
package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/gatewaylink"
)

func main() {
	webDir := flag.String("web-dir", "", "bundled web assets")
	flag.Parse()
	if *webDir == "" {
		log.Fatal("missing web assets")
	}
	var identity gatewaylink.DesktopIdentity
	if err := json.NewDecoder(io.LimitReader(os.Stdin, 65536)).Decode(&identity); err != nil {
		log.Fatal("invalid connection file")
	}
	if err := identity.Validate(); err != nil {
		log.Fatal(err)
	}
	transport, err := gatewaylink.DesktopTransport(identity)
	if err != nil {
		log.Fatal(err)
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatal(err)
	}
	origin := "http://" + listener.Addr().String()
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		log.Fatal(err)
	}
	token := hex.EncodeToString(secret)
	handler := newHandler(*webDir, origin, token, transport)
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 15 * time.Second, IdleTimeout: time.Minute}
	fmt.Println(origin + "/app/?connect=" + token)
	if err := server.Serve(listener); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatal(err)
	}
}

func newHandler(webDir, origin, token string, transport http.RoundTripper) http.Handler {
	target, _ := url.Parse("https://secretary.internal")
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.Transport = transport
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		log.Printf("gateway request failed: %T", err)
		http.Error(w, "Сервер временно недоступен", http.StatusBadGateway)
	}
	proxy.ModifyResponse = func(response *http.Response) error {
		if strings.Contains(response.Header.Get("Content-Security-Policy"), "/api/v1/editor-assets/") {
			// Package CSP paths must point at this authenticated local bridge,
			// rather than the gateway's internal upstream host name.
			parts := strings.Fields(response.Header.Get("Content-Security-Policy"))
			for i, part := range parts {
				if at := strings.Index(part, "/api/v1/editor-assets/"); at > 0 {
					parts[i] = strings.TrimPrefix(origin, "http://") + part[at:]
				}
			}
			response.Header.Set("Content-Security-Policy", strings.Join(parts, " "))
		}
		return nil
	}
	baseDirector := proxy.Director
	proxy.Director = func(r *http.Request) {
		baseDirector(r)
		r.Host = "secretary.internal"
		for _, header := range []string{"Origin", "Referer", "Cookie", "Forwarded", "X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"} {
			r.Header.Del(header)
		}
	}
	assets := http.StripPrefix("/app/assets/", http.FileServer(http.Dir(filepath.Join(webDir, "assets"))))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		editorAsset := strings.HasPrefix(r.URL.Path, "/api/v1/editor-assets/") && (r.Method == http.MethodGet || r.Method == http.MethodHead)
		if r.Host != strings.TrimPrefix(origin, "http://") || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != origin && !(editorAsset && r.Header.Get("Origin") == "null")) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if (r.URL.Path == "/app/" || r.URL.Path == "/app") && r.URL.Query().Get("connect") == token {
			http.SetCookie(w, &http.Cookie{Name: "secretary_light_session", Value: token, Path: "/", HttpOnly: true, SameSite: http.SameSiteStrictMode})
			http.Redirect(w, r, "/app/", http.StatusSeeOther)
			return
		}
		cookie, err := r.Cookie("secretary_light_session")
		if !editorAsset && (err != nil || cookie.Value != token) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if editorAsset {
			proxy.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Security-Policy", "default-src 'self'; base-uri 'self'; connect-src 'self' ws://"+strings.TrimPrefix(origin, "http://")+"; img-src 'self' data:; form-action 'self'; frame-ancestors 'none'; script-src 'self'; style-src 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/v1/") && !strings.HasPrefix(r.URL.Path, "/api/v1/admin/") && r.URL.Path != "/api/v1/admin" {
			proxy.ServeHTTP(w, r)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/admin") {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		switch r.URL.Path {
		case "/":
			http.Redirect(w, r, "/app/", http.StatusTemporaryRedirect)
		case "/app", "/app/":
			servePage(w, r, filepath.Join(webDir, "app.html"))
		case "/app/reports":
			servePage(w, r, filepath.Join(webDir, "reports.html"))
		case "/app/report/new":
			servePage(w, r, filepath.Join(webDir, "report-new.html"))
		case "/app/help":
			servePage(w, r, filepath.Join(webDir, "help.html"))
		case "/app/assets/light-client.css":
			w.Header().Set("Content-Type", "text/css; charset=utf-8")
			_, _ = io.WriteString(w, `a[href="/admin"],a[href="/admin/"]{display:none!important}`)
		default:
			if strings.HasPrefix(r.URL.Path, "/app/assets/") {
				assets.ServeHTTP(w, r)
			} else {
				http.NotFound(w, r)
			}
		}
	})
}

func servePage(w http.ResponseWriter, r *http.Request, path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		http.Error(w, "Bundled interface unavailable", http.StatusInternalServerError)
		return
	}
	page := strings.Replace(string(data), "<a class=\"icon-button\" href=\"/admin\"", "<a class=\"icon-button\" href=\"/admin\" hidden", 1)
	page = strings.Replace(page, "<a id=\"help-settings\" href=\"/admin\"", "<a id=\"help-settings\" href=\"/admin\" hidden", 1)
	page = strings.ReplaceAll(page, "<script src=\"/app/assets/setup-wizard-redirect.js?v=1\" defer></script>", "")
	page = strings.Replace(page, "</head>", "<link rel=\"stylesheet\" href=\"/app/assets/light-client.css\"></head>", 1)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if r.Method == http.MethodGet {
		_, _ = io.WriteString(w, page)
	}
}
