package setup

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const maxInstallerPluginPackage = 32 << 20

var pluginChecksumPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

// LoadPluginList reads paths staged by Inno Setup before an older installation
// is removed. Windows file names cannot contain a newline or a pipe.
func LoadPluginList(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("cannot read plugin list: %w", err)
	}
	if len(data) > 16<<10 {
		return nil, errors.New("plugin list is too large")
	}
	lines := strings.Split(strings.TrimSuffix(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n"), "\n")
	if len(lines) == 0 || len(lines) > 32 {
		return nil, errors.New("plugin list must contain 1 to 32 packages")
	}
	seen := map[string]bool{}
	for _, name := range lines {
		if name == "" || strings.TrimSpace(name) != name || !filepath.IsAbs(name) ||
			!strings.EqualFold(filepath.Ext(name), ".secretary-plugin") || seen[strings.ToLower(name)] {
			return nil, errors.New("plugin list contains an invalid or duplicate path")
		}
		seen[strings.ToLower(name)] = true
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxInstallerPluginPackage {
			return nil, fmt.Errorf("plugin package is missing or too large: %s", name)
		}
	}
	return lines, nil
}

// The bundle manifest is shared by every desktop build. Keep bundled packages
// separate from optional user packages so installer command-line limits cannot
// silently exclude a built-in tool.
func installBundledPluginPackages(baseURL, directory string, client *http.Client) error {
	raw, err := os.ReadFile(filepath.Join(directory, "plugins.json"))
	if err != nil {
		return fmt.Errorf("cannot read bundled plugin manifest: %w", err)
	}
	var packages []struct {
		ID      string `json:"id"`
		File    string `json:"file"`
		Version string `json:"version"`
		SHA256  string `json:"sha256"`
	}
	if len(raw) > 64<<10 || json.Unmarshal(raw, &packages) != nil || len(packages) == 0 || len(packages) > 32 {
		return errors.New("invalid bundled plugin manifest")
	}
	names, ids := map[string]bool{}, map[string]bool{}
	files := make([]string, 0, len(packages))
	for _, item := range packages {
		if !bundledPluginFilePattern.MatchString(item.File) || !pluginVersionPattern.MatchString(item.Version) || !pluginChecksumPattern.MatchString(item.SHA256) || names[item.File] || ids[item.ID] || item.ID == "" {
			return errors.New("invalid bundled plugin identity")
		}
		names[item.File], ids[item.ID] = true, true
		name := filepath.Join(directory, item.File)
		info, err := os.Stat(name)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > maxInstallerPluginPackage {
			return fmt.Errorf("invalid bundled plugin file: %s", item.File)
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		checksum := sha256.Sum256(data)
		if hex.EncodeToString(checksum[:]) != item.SHA256 {
			return fmt.Errorf("invalid bundled plugin checksum: %s", item.File)
		}
		if id, version := packageIdentity(data); id != item.ID || version != item.Version {
			return fmt.Errorf("bundled plugin identity mismatch: %s", item.File)
		}
		files = append(files, name)
	}
	return installPluginPackages(baseURL, files, client)
}

var bundledPluginFilePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*\.secretary-plugin$`)

func installPluginPackages(baseURL string, files []string, client *http.Client) error {
	if len(files) == 0 {
		return nil
	}
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.Proxy = nil
		defer transport.CloseIdleConnections()
		client = &http.Client{Timeout: 60 * time.Second, Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	}
	request, err := http.NewRequest(http.MethodGet, baseURL+"/api/v1/admin/plugins", nil)
	if err != nil {
		return err
	}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("cannot list installed plugins: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return fmt.Errorf("cannot list installed plugins: HTTP %d", response.StatusCode)
	}
	var listing struct {
		Items []struct {
			ID      string `json:"id"`
			Version string `json:"package_version"`
			SHA256  string `json:"package_sha256"`
		} `json:"items"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 2<<20)).Decode(&listing)
	response.Body.Close()
	if err != nil {
		return fmt.Errorf("invalid installed plugin list: %w", err)
	}
	installed := map[string]bool{}
	for _, item := range listing.Items {
		if item.SHA256 != "" {
			installed[item.SHA256] = true
		}
	}
	for _, name := range files {
		data, err := os.ReadFile(name)
		if err != nil {
			return fmt.Errorf("cannot read plugin package %s: %w", name, err)
		}
		if len(data) == 0 || len(data) > maxInstallerPluginPackage {
			return fmt.Errorf("plugin package is empty or too large: %s", name)
		}
		digest := sha256.Sum256(data)
		checksum := hex.EncodeToString(digest[:])
		if installed[checksum] {
			continue
		}
		if id, version := packageIdentity(data); id != "" {
			currentInstalled := false
			for _, item := range listing.Items {
				if item.ID == id && comparePluginVersions(item.Version, version) >= 0 {
					currentInstalled = true
					break
				}
			}
			if currentInstalled {
				continue
			}
		}
		request, err := http.NewRequest(http.MethodPost, baseURL+"/api/v1/admin/plugins/packages", bytes.NewReader(data))
		if err != nil {
			return err
		}
		request.Header.Set("Content-Type", "application/octet-stream")
		request.Header.Set("X-Plugin-Filename", filepath.Base(name))
		response, err := client.Do(request)
		if err != nil {
			return fmt.Errorf("cannot install plugin %s: %w", name, err)
		}
		body, _ := io.ReadAll(io.LimitReader(response.Body, 2<<10))
		response.Body.Close()
		if response.StatusCode != http.StatusCreated && response.StatusCode != http.StatusOK {
			return fmt.Errorf("cannot install plugin %s: HTTP %d: %s", name, response.StatusCode, strings.TrimSpace(string(body)))
		}
		installed[checksum] = true
	}
	return nil
}

var pluginVersionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+$`)

func packageIdentity(data []byte) (string, string) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", ""
	}
	for _, file := range archive.File {
		if file.Name != "manifest.json" || file.UncompressedSize64 > 1<<20 {
			continue
		}
		reader, err := file.Open()
		if err != nil {
			return "", ""
		}
		var manifest struct {
			ID      string `json:"id"`
			Version string `json:"version"`
		}
		err = json.NewDecoder(io.LimitReader(reader, 1<<20)).Decode(&manifest)
		reader.Close()
		if err == nil && pluginVersionPattern.MatchString(manifest.Version) {
			return manifest.ID, manifest.Version
		}
		return "", ""
	}
	return "", ""
}

func comparePluginVersions(a, b string) int {
	if !pluginVersionPattern.MatchString(a) || !pluginVersionPattern.MatchString(b) {
		return 0
	}
	var av, bv [3]int
	if _, err := fmt.Sscanf(a, "%d.%d.%d", &av[0], &av[1], &av[2]); err != nil {
		return 0
	}
	if _, err := fmt.Sscanf(b, "%d.%d.%d", &bv[0], &bv[1], &bv[2]); err != nil {
		return 0
	}
	for i := range av {
		if av[i] > bv[i] {
			return 1
		}
		if av[i] < bv[i] {
			return -1
		}
	}
	return 0
}
