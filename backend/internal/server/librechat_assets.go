package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"fmt"
	"io/fs"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

//go:embed librechatui/client.zip librechatui/LICENSE librechatui/embed.css librechatui/embed.js
var libreChatAssets embed.FS

const libreChatPath = "/librechat"
const libreChatURL = libreChatPath + "/c/new?endpoint=agents&agent_id=" + libreChatAgentID

func (s *Server) libreChatAssetsRoutes() {
	packed := must(libreChatAssets.ReadFile("librechatui/client.zip"))
	static := must(zip.NewReader(bytes.NewReader(packed), int64(len(packed))))
	page := must(fs.ReadFile(static, "index.html"))
	// Give modules and their relative imports a fresh URL when the client changes.
	digest := sha256.Sum256(packed)
	modules := fmt.Sprintf("assets/%x/", digest[:8])
	page = bytes.ReplaceAll(page, []byte(`"./assets/`), []byte(`"./`+modules))
	inlineScripts := regexp.MustCompile(`(?s)<script>(.*?)</script>`).FindAllSubmatch(page, -1)
	scriptSrc := "script-src 'self'"
	for _, script := range inlineScripts {
		digest := sha256.Sum256(script[1])
		scriptSrc += " 'sha256-" + base64.StdEncoding.EncodeToString(digest[:]) + "'"
	}
	policy := strings.Join([]string{
		"default-src 'self'", "base-uri 'self'", "form-action 'self'", "frame-ancestors 'self'",
		"img-src 'self' data: blob:", "font-src 'self' data:", "style-src 'self' 'unsafe-inline'",
		"worker-src 'self' blob:", scriptSrc,
	}, "; ")
	for _, route := range []string{"GET /librechat/{$}", "GET /librechat/c/{conversation}"} {
		s.mux.HandleFunc(route, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Security-Policy", policy)
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Content-Length", strconv.Itoa(len(page)))
			if r.Method != http.MethodHead {
				_, _ = w.Write(page)
			}
		})
	}
	asset := func(source fs.FS, name string, cache string, w http.ResponseWriter, r *http.Request) {
		data, err := fs.ReadFile(source, name)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", cache)
		http.ServeContent(w, r, path.Base(name), time.Time{}, bytes.NewReader(data))
	}
	serveAsset := func(w http.ResponseWriter, r *http.Request) {
		asset(static, "assets/"+r.PathValue("file"), "public, max-age=3600", w, r)
	}
	for _, prefix := range []string{"assets/", modules} {
		s.mux.HandleFunc("GET /librechat/"+prefix+"{file...}", serveAsset)
	}
	for _, name := range []string{"manifest.webmanifest", "theme-boot.json"} {
		s.mux.HandleFunc("GET /librechat/"+name, func(w http.ResponseWriter, r *http.Request) {
			asset(static, name, "no-cache", w, r)
		})
	}
	for _, name := range []string{"LICENSE", "embed.css", "embed.js"} {
		s.mux.HandleFunc("GET /librechat/"+name, func(w http.ResponseWriter, r *http.Request) {
			asset(libreChatAssets, "librechatui/"+name, "no-cache", w, r)
		})
	}
}
