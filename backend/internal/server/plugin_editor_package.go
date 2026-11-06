package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"path"
	"regexp"
	"strings"
	"sync"
)

type cachedEditorAssets struct {
	raw     []byte
	archive *zip.Reader
}

var editorAssetCache = struct {
	sync.Mutex
	entries map[string]cachedEditorAssets
	order   []string
}{entries: map[string]cachedEditorAssets{}}

func cachedEditorResources(digest, assets string) (cachedEditorAssets, bool) {
	editorAssetCache.Lock()
	defer editorAssetCache.Unlock()
	entry, ok := editorAssetCache.entries[digest+":"+assets]
	return entry, ok
}
func cacheEditorResources(digest, assets string, entry cachedEditorAssets) {
	editorAssetCache.Lock()
	defer editorAssetCache.Unlock()
	key := digest + ":" + assets
	if _, ok := editorAssetCache.entries[key]; ok {
		return
	}
	for len(editorAssetCache.order) >= 3 {
		delete(editorAssetCache.entries, editorAssetCache.order[0])
		editorAssetCache.order = editorAssetCache.order[1:]
	}
	editorAssetCache.entries[key] = entry
	editorAssetCache.order = append(editorAssetCache.order, key)
}

// Editors are format-neutral package capabilities. The archive contains only
// sandboxed web resources; neither the API nor the desktop interprets documents.
type pluginEditor struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Extensions []string `json:"extensions"`
	MediaType  string   `json:"media_type"`
	Assets     string   `json:"assets"`
	Entrypoint string   `json:"entrypoint"`
	Operations []string `json:"operations"`
}

var editorExtension = regexp.MustCompile(`^\.[a-z][a-z0-9]{0,15}$`)

func editorArchive(raw []byte) (*zip.Reader, error) {
	invalid := errors.New("invalid editor resources")
	if len(raw) == 0 || len(raw) > 32<<20 {
		return nil, invalid
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, invalid
	}
	seen := map[string]bool{}
	var total uint64
	for _, f := range z.File {
		n := f.Name
		total += f.UncompressedSize64
		if n == "" || n == "." || n == ".." || path.Clean(n) != n || strings.Contains(n, "\\") || strings.HasPrefix(n, "/") || strings.HasPrefix(n, "../") || !f.Mode().IsRegular() || f.Mode().Perm()&0111 != 0 || seen[n] || len(seen) >= 4096 || f.UncompressedSize64 > 32<<20 || total > 96<<20 {
			return nil, invalid
		}
		seen[n] = true
		r, e := f.Open()
		if e != nil {
			return nil, invalid
		}
		prefix := make([]byte, 4)
		_, _ = io.ReadFull(r, prefix)
		r.Close()
		if nativePluginFile(n, prefix) {
			return nil, invalid
		}
	}
	return z, nil
}

func validPluginEditors(m pluginManifest, files map[string]*zip.File) bool {
	if len(m.Editors) > 8 || len(m.Editors) > 0 && (m.Kind != "tools" || m.FileTransport != "binary") {
		return false
	}
	seen := map[string]bool{}
	extensions := map[string]bool{}
	for _, e := range m.Editors {
		if !pluginMetricName.MatchString(e.ID) || seen[e.ID] || len(e.Name) == 0 || len(e.Name) > 200 || len(e.Extensions) == 0 || len(e.Extensions) > 16 || files[e.Assets] == nil || !strings.HasSuffix(e.Assets, ".zip") || len(e.Operations) == 0 || len(e.Operations) > 16 {
			return false
		}
		media, params, err := mime.ParseMediaType(e.MediaType)
		if err != nil || len(params) > 0 || !strings.HasPrefix(media, "application/") || media == "application/javascript" || media == "application/xhtml+xml" {
			return false
		}
		seen[e.ID] = true
		validSave := false
		ops := map[string]bool{}
		for _, op := range e.Operations {
			if !pluginMetricName.MatchString(op) || ops[op] {
				return false
			}
			ops[op] = true
			validSave = validSave || op == "validate"
		}
		if !validSave {
			return false
		}
		for _, ext := range e.Extensions {
			if !editorExtension.MatchString(ext) || extensions[ext] || pluginFileTypes[ext] != "" || chatInputTypes[ext] != "" || nativePluginFile(ext, nil) {
				return false
			}
			extensions[ext] = true
		}
		r, err := files[e.Assets].Open()
		if err != nil {
			return false
		}
		raw, err := io.ReadAll(io.LimitReader(r, (32<<20)+1))
		r.Close()
		if err != nil {
			return false
		}
		z, err := editorArchive(raw)
		if err != nil {
			return false
		}
		found := false
		for _, f := range z.File {
			found = found || f.Name == e.Entrypoint
		}
		if !found || !strings.HasSuffix(e.Entrypoint, ".html") {
			return false
		}
	}
	return true
}

func packageEditorResources(raw []byte, digest string, editor pluginEditor, asset string) ([]byte, error) {
	if cached, ok := cachedEditorResources(digest, editor.Assets); ok {
		return readEditorAsset(cached, asset)
	}
	sum := sha256.Sum256(raw)
	if hex.EncodeToString(sum[:]) != digest {
		return nil, errors.New("package integrity failure")
	}
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	for _, f := range z.File {
		if f.Name == editor.Assets {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			b, err := io.ReadAll(io.LimitReader(r, (32<<20)+1))
			r.Close()
			if err != nil {
				return nil, err
			}
			assets, err := editorArchive(b)
			if err != nil {
				return nil, err
			}
			cached := cachedEditorAssets{b, assets}
			cacheEditorResources(digest, editor.Assets, cached)
			return readEditorAsset(cached, asset)
		}
	}
	return nil, errors.New("editor resource unavailable")
}

func readEditorAsset(cached cachedEditorAssets, asset string) ([]byte, error) {
	if asset == "" {
		return cached.raw, nil
	}
	for _, entry := range cached.archive.File {
		if entry.Name == asset {
			r, err := entry.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			return io.ReadAll(io.LimitReader(r, (32<<20)+1))
		}
	}
	return nil, errors.New("editor resource unavailable")
}
