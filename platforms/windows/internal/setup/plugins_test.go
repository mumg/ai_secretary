package setup

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCurrentInstalledPluginIsNotReplaced(t *testing.T) {
	for _, installedVersion := range []string{"1.2.4", "1.3.0"} {
		t.Run(installedVersion, func(t *testing.T) {
			var archive bytes.Buffer
			writer := zip.NewWriter(&archive)
			manifest, err := writer.Create("manifest.json")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := manifest.Write([]byte(`{"id":"jira_resources","version":"1.2.4"}`)); err != nil {
				t.Fatal(err)
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(t.TempDir(), "jira.secretary-plugin")
			if err := os.WriteFile(file, archive.Bytes(), 0600); err != nil {
				t.Fatal(err)
			}
			uploads := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodGet {
					fmt.Fprintf(w, `{"items":[{"id":"jira_resources","package_version":%q,"package_sha256":"different-package-digest"}]}`, installedVersion)
					return
				}
				uploads++
				w.WriteHeader(http.StatusConflict)
			}))
			defer server.Close()
			if err := installPluginPackages(server.URL, []string{file}, server.Client()); err != nil || uploads != 0 {
				t.Fatalf("same or newer installed package was replaced: uploads=%d err=%v", uploads, err)
			}
		})
	}
}

func TestPluginListAndAutomaticInstallation(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "Первый плагин.secretary-plugin")
	second := filepath.Join(dir, "second.secretary-plugin")
	for name, content := range map[string]string{first: "first package", second: "second package"} {
		if err := os.WriteFile(name, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	list := filepath.Join(dir, "plugins.txt")
	if err := os.WriteFile(list, []byte(first+"\n"+second+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	files, err := LoadPluginList(list)
	if err != nil || len(files) != 2 {
		t.Fatal(files, err)
	}
	installed := map[string]bool{}
	uploads := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/v1/admin/plugins":
			items := []string{}
			for checksum := range installed {
				items = append(items, fmt.Sprintf(`{"package_sha256":%q}`, checksum))
			}
			fmt.Fprintf(w, `{"items":[%s]}`, strings.Join(items, ","))
		case "POST /api/v1/admin/plugins/packages":
			if r.Header.Get("Content-Type") != "application/octet-stream" ||
				!strings.HasSuffix(r.Header.Get("X-Plugin-Filename"), ".secretary-plugin") {
				t.Error("plugin upload headers missing")
			}
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Error(err)
			}
			checksum := sha256.Sum256(body)
			installed[hex.EncodeToString(checksum[:])] = true
			uploads++
			w.WriteHeader(http.StatusCreated)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
	}))
	defer server.Close()
	if err := installPluginPackages(server.URL, files, server.Client()); err != nil {
		t.Fatal(err)
	}
	if err := installPluginPackages(server.URL, files, server.Client()); err != nil {
		t.Fatal(err)
	}
	if uploads != 2 {
		t.Fatalf("expected each package once, got %d uploads", uploads)
	}
}

func TestPluginInstallationStopsOnRejectedPackage(t *testing.T) {
	dir := t.TempDir()
	packageFile := filepath.Join(dir, "invalid.secretary-plugin")
	if err := os.WriteFile(packageFile, []byte("invalid archive"), 0600); err != nil {
		t.Fatal(err)
	}
	uploads := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"items":[]}`)
			return
		}
		uploads++
		w.WriteHeader(http.StatusUnprocessableEntity)
		fmt.Fprint(w, `{"detail":"Invalid plugin package or checksum"}`)
	}))
	defer server.Close()
	err := installPluginPackages(server.URL, []string{packageFile, packageFile}, server.Client())
	if err == nil || !strings.Contains(err.Error(), "HTTP 422") || uploads != 1 {
		t.Fatalf("package rejection was ignored: uploads=%d err=%v", uploads, err)
	}
}

func TestPluginListRejectsMissingAndDuplicatePackages(t *testing.T) {
	dir := t.TempDir()
	packageFile := filepath.Join(dir, "source.secretary-plugin")
	if err := os.WriteFile(packageFile, []byte("package"), 0600); err != nil {
		t.Fatal(err)
	}
	list := filepath.Join(dir, "plugins.txt")
	for _, content := range []string{packageFile + "\n" + packageFile + "\n", packageFile + "\n" + filepath.Join(dir, "missing.secretary-plugin") + "\n", packageFile + "\n\n"} {
		if err := os.WriteFile(list, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadPluginList(list); err == nil {
			t.Fatalf("accepted invalid plugin list %q", content)
		}
	}
}
