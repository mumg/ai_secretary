package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"strings"
)

const maxPluginPackage = 32 << 20

var pluginVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)

type pluginManifest struct {
	ID          string            `json:"id"`
	Label       string            `json:"label"`
	Version     string            `json:"version"`
	APIVersion  string            `json:"api_version"`
	Permissions []string          `json:"permissions"`
	Runtime     string            `json:"runtime"`
	Entrypoint  string            `json:"entrypoint"`
	SHA256      map[string]string `json:"sha256"`
}

func nativePluginFile(name string, prefix []byte) bool {
	lower := strings.ToLower(name)
	for _, suffix := range []string{".node", ".dylib", ".dll", ".exe", ".wasm", ".a", ".o"} {
		if strings.HasSuffix(lower, suffix) {
			return true
		}
	}
	if strings.HasSuffix(lower, ".so") || strings.Contains(lower, ".so.") {
		return true
	}
	return bytes.HasPrefix(prefix, []byte("\x7fELF")) || bytes.HasPrefix(prefix, []byte("MZ")) ||
		bytes.HasPrefix(prefix, []byte("\x00asm")) ||
		(len(prefix) >= 4 && (bytes.Equal(prefix[:4], []byte("\xcf\xfa\xed\xfe")) ||
			bytes.Equal(prefix[:4], []byte("\xfe\xed\xfa\xcf")) ||
			bytes.Equal(prefix[:4], []byte("\xca\xfe\xba\xbe")) ||
			bytes.Equal(prefix[:4], []byte("\xbe\xba\xfe\xca"))))
}

// Inspect every archive entry before storing a package. No ZIP member is
// extracted by the API process; future runners must use only verified paths.
func inspectPluginPackage(raw []byte) (pluginManifest, string, error) {
	invalid := errors.New("invalid plugin package")
	var manifest pluginManifest
	if len(raw) == 0 || len(raw) > maxPluginPackage {
		return manifest, "", invalid
	}
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return manifest, "", invalid
	}
	files := map[string]*zip.File{}
	var total uint64
	for _, file := range archive.File {
		name := file.Name
		if name == "" || strings.Contains(name, "\\") || strings.HasPrefix(name, "/") ||
			path.Clean(name) != name || name == ".." || strings.HasPrefix(name, "../") ||
			!file.Mode().IsRegular() || file.Mode().Perm()&0111 != 0 || files[name] != nil || len(files) >= 4096 {
			return manifest, "", invalid
		}
		total += file.UncompressedSize64
		if file.UncompressedSize64 > 64<<20 || total > 96<<20 {
			return manifest, "", invalid
		}
		files[name] = file
	}
	entry := files["manifest.json"]
	if entry == nil || entry.UncompressedSize64 > 65536 {
		return manifest, "", invalid
	}
	reader, err := entry.Open()
	if err != nil {
		return manifest, "", invalid
	}
	content, err := io.ReadAll(io.LimitReader(reader, 65537))
	_ = reader.Close()
	if err != nil || len(content) > 65536 {
		return manifest, "", invalid
	}
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&manifest) != nil || decoder.Decode(new(any)) != io.EOF {
		return manifest, "", invalid
	}
	if !sourceID.MatchString(manifest.ID) || len(manifest.ID) > 110 ||
		clean(manifest.Label) == "" || len([]rune(manifest.Label)) > 255 ||
		!pluginVersion.MatchString(manifest.Version) || manifest.APIVersion != "0.1.0" ||
		manifest.Runtime != "nodejs" || len(manifest.SHA256) != len(files)-1 ||
		len(manifest.Entrypoint) == 0 || files[manifest.Entrypoint] == nil ||
		!(strings.HasSuffix(manifest.Entrypoint, ".js") || strings.HasSuffix(manifest.Entrypoint, ".cjs") ||
			strings.HasSuffix(manifest.Entrypoint, ".mjs")) {
		return manifest, "", invalid
	}
	manifest.Label = clean(manifest.Label)
	seen := map[string]bool{}
	for _, permission := range manifest.Permissions {
		if (permission != pluginConversationWrite && permission != "auth.interactive") || seen[permission] {
			return manifest, "", invalid
		}
		seen[permission] = true
	}
	if len(seen) == 0 {
		return manifest, "", invalid
	}
	for name, file := range files {
		if name == "manifest.json" {
			continue
		}
		if file.UncompressedSize64 > 64<<20 || len(manifest.SHA256[name]) != 64 ||
			name == manifest.Entrypoint && file.UncompressedSize64 == 0 {
			return manifest, "", invalid
		}
		reader, err := file.Open()
		if err != nil {
			return manifest, "", invalid
		}
		content, readErr := io.ReadAll(io.LimitReader(reader, (64<<20)+1))
		_ = reader.Close()
		if readErr != nil || len(content) > 64<<20 || nativePluginFile(name, content[:min(len(content), 4)]) {
			return manifest, "", invalid
		}
		digest := sha256.Sum256(content)
		if hex.EncodeToString(digest[:]) != manifest.SHA256[name] {
			return manifest, "", invalid
		}
	}
	digest := sha256.Sum256(raw)
	return manifest, hex.EncodeToString(digest[:]), nil
}
