package server

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/url"
	"path"
	"regexp"
	"strings"
)

const maxPluginPackage = 32 << 20

var pluginVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
var pluginCallbackScheme = regexp.MustCompile(`^[a-z][a-z0-9+.-]*$`)

type pluginManifest struct {
	ID             string                `json:"id"`
	Label          string                `json:"label"`
	Version        string                `json:"version"`
	APIVersion     string                `json:"api_version"`
	Permissions    []string              `json:"permissions"`
	Runtime        string                `json:"runtime"`
	Entrypoint     string                `json:"entrypoint"`
	AdoptSourceID  string                `json:"adopt_source_id,omitempty"`
	AuthFlows      []pluginAuthFlow      `json:"auth_flows,omitempty"`
	SettingsFields []pluginSettingsField `json:"settings_fields,omitempty"`
	SHA256         map[string]string     `json:"sha256"`
}

type pluginAuthFlow struct {
	ID              string            `json:"id"`
	Label           string            `json:"label"`
	StartURL        string            `json:"start_url"`
	Capture         pluginAuthCapture `json:"capture"`
	Verification    pluginAuthVerify  `json:"verification"`
	CredentialField string            `json:"credential_field"`
	CookieField     string            `json:"cookie_field,omitempty"`
	ValuePrefix     string            `json:"value_prefix,omitempty"`
}

type pluginAuthCapture struct {
	Kind        string `json:"kind"`
	Origin      string `json:"origin"`
	StorageKey  string `json:"storage_key,omitempty"`
	TokenField  string `json:"token_field,omitempty"`
	CallbackURL string `json:"callback_url,omitempty"`
	Parameter   string `json:"parameter,omitempty"`
}

type pluginAuthVerify struct {
	URL      string `json:"url,omitempty"`
	JSONPath string `json:"json_path,omitempty"`
	Equals   string `json:"equals,omitempty"`
}

func pluginHTTPS(raw string) (*url.URL, bool) {
	u, err := url.Parse(raw)
	return u, err == nil && u.Scheme == "https" && u.Hostname() != "" &&
		strings.Contains(u.Hostname(), ".") && net.ParseIP(u.Hostname()) == nil &&
		u.User == nil && u.Fragment == ""
}

func validPluginAuthFlow(flow pluginAuthFlow, fields map[string]pluginSettingsField) bool {
	start, ok := pluginHTTPS(flow.StartURL)
	if !ok || len(flow.StartURL) > 2048 || !sourceID.MatchString(flow.ID) ||
		clean(flow.Label) == "" || len([]rune(flow.Label)) > 100 || len(flow.ValuePrefix) > 100 ||
		strings.ContainsFunc(flow.ValuePrefix, func(r rune) bool { return r < 32 || r > 126 }) {
		return false
	}
	origin, ok := pluginHTTPS(flow.Capture.Origin)
	if !ok || origin.String() != origin.Scheme+"://"+origin.Host ||
		start.Hostname() == "" || flow.Capture.Origin == "" {
		return false
	}
	credential := fields[flow.CredentialField]
	if !credential.Secret || !credential.Hidden {
		return false
	}
	if flow.CookieField != "" {
		cookie := fields[flow.CookieField]
		if !cookie.Secret || !cookie.Hidden || flow.CookieField == flow.CredentialField {
			return false
		}
	}
	switch flow.Capture.Kind {
	case "local_storage_token":
		if flow.Capture.StorageKey == "" || len(flow.Capture.StorageKey) > 128 ||
			!sourceID.MatchString(flow.Capture.TokenField) ||
			flow.Capture.CallbackURL != "" || flow.Capture.Parameter != "" {
			return false
		}
	case "redirect_query":
		callback, valid := pluginHTTPS(flow.Capture.CallbackURL)
		if !valid || callback.RawQuery != "" || callback.Scheme+"://"+callback.Host != origin.Scheme+"://"+origin.Host ||
			flow.Capture.Parameter == "" || len(flow.Capture.Parameter) > 128 ||
			flow.Capture.StorageKey != "" || flow.Capture.TokenField != "" {
			return false
		}
	case "response_location_query":
		callback, err := url.Parse(flow.Capture.CallbackURL)
		if err != nil || !pluginCallbackScheme.MatchString(callback.Scheme) ||
			callback.Host == "" || callback.User != nil || callback.RawQuery != "" || callback.Fragment != "" ||
			len(flow.Capture.CallbackURL) > 2048 || flow.Capture.Parameter == "" ||
			len(flow.Capture.Parameter) > 128 || flow.Capture.StorageKey != "" || flow.Capture.TokenField != "" {
			return false
		}
	default:
		return false
	}
	if flow.Verification.URL != "" {
		check, valid := pluginHTTPS(flow.Verification.URL)
		if !valid || check.Scheme+"://"+check.Host != origin.Scheme+"://"+origin.Host || len(flow.Verification.URL) > 2048 ||
			flow.Verification.JSONPath == "" || len(flow.Verification.JSONPath) > 255 ||
			len(flow.Verification.Equals) > 255 {
			return false
		}
	} else if flow.Verification.JSONPath != "" || flow.Verification.Equals != "" {
		return false
	}
	return true
}

type pluginSettingsField struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Secret    bool   `json:"secret"`
	Multiline bool   `json:"multiline,omitempty"`
	Hidden    bool   `json:"hidden,omitempty"`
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
		if (permission != pluginConversationWrite && permission != pluginTaskWrite && permission != "auth.interactive") || seen[permission] {
			return manifest, "", invalid
		}
		seen[permission] = true
	}
	if len(seen) == 0 {
		return manifest, "", invalid
	}
	if manifest.AdoptSourceID != "" && (!sourceID.MatchString(manifest.AdoptSourceID) ||
		len(manifest.AdoptSourceID) > 110 || !seen[pluginTaskWrite]) {
		return manifest, "", invalid
	}
	if len(manifest.SettingsFields) > 16 {
		return manifest, "", invalid
	}
	fieldIDs := map[string]bool{}
	fieldDefs := map[string]pluginSettingsField{}
	for _, field := range manifest.SettingsFields {
		if !sourceID.MatchString(field.ID) || len(field.ID) > 64 ||
			fieldIDs[field.ID] || clean(field.Label) == "" || len([]rune(field.Label)) > 100 {
			return manifest, "", invalid
		}
		fieldIDs[field.ID] = true
		fieldDefs[field.ID] = field
	}
	if len(manifest.AuthFlows) > 4 || len(manifest.AuthFlows) > 0 && !seen["auth.interactive"] {
		return manifest, "", invalid
	}
	flowIDs := map[string]bool{}
	for _, flow := range manifest.AuthFlows {
		if flowIDs[flow.ID] || !validPluginAuthFlow(flow, fieldDefs) {
			return manifest, "", invalid
		}
		flowIDs[flow.ID] = true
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
