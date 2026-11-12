package setup

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBundledSkillsInstallCompleteDesktopManifest(t *testing.T) {
	directory := t.TempDir()
	data := []byte("synthetic skill archive")
	sum := sha256.Sum256(data)
	ids := []string{"mts-presentation", "merge-request-review", "mts-arch-c4", "mts-arch-adr", "mts-arch-ops", "skill-creator"}
	manifest := []map[string]any{}
	for _, id := range ids {
		manifest = append(manifest, map[string]any{"id": id, "file": id + ".zip", "sha256": hex.EncodeToString(sum[:])})
		if err := os.WriteFile(filepath.Join(directory, id+".zip"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	writeManifest := func(items []map[string]any) {
		t.Helper()
		raw, err := json.Marshal(items)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(directory, "skills.json"), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	uploads := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			json.NewEncoder(w).Encode(map[string]any{"items": []any{}})
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/admin/skills/packages" {
			t.Error("unexpected skill request", r.Method, r.URL)
		}
		uploads++
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()
	writeManifest(manifest)
	if err := installBundledSkillPackages(server.URL, directory, server.Client()); err != nil {
		t.Fatal("complete desktop manifest was rejected", err)
	}
	if uploads != len(ids) {
		t.Fatal("not all bundled skills were uploaded", uploads)
	}
	// Malformed manifests must fail before any network operation.
	for name, items := range map[string][]map[string]any{
		"empty":     {},
		"duplicate": {manifest[0], manifest[0]},
		"too_many":  append(append([]map[string]any{}, manifest...), manifest[0]),
		"unknown":   {{"id": "unknown", "file": "unknown.zip", "sha256": hex.EncodeToString(sum[:])}},
	} {
		t.Run(name, func(t *testing.T) {
			writeManifest(items)
			client := &http.Client{Transport: skillManifestRejectNetwork{t: t}}
			if err := installBundledSkillPackages(server.URL, directory, client); err == nil {
				t.Fatal("invalid manifest accepted")
			}
		})
	}
}

type skillManifestRejectNetwork struct{ t *testing.T }

func (transport skillManifestRejectNetwork) RoundTrip(*http.Request) (*http.Response, error) {
	transport.t.Error("invalid manifest reached the network")
	return nil, os.ErrInvalid
}

func TestBundledSkillsInstallPreserveLocalAndVerifyChecksum(t *testing.T) {
	for _, skillID := range []string{"mts-presentation", "merge-request-review", "mts-arch-c4", "mts-arch-adr", "mts-arch-ops", "skill-creator"} {
		t.Run(skillID, func(t *testing.T) {
			directory := t.TempDir()
			data := []byte("synthetic skill archive")
			sum := sha256.Sum256(data)
			previous := strings.Repeat("b", 64)
			manifest := []map[string]any{{"id": skillID, "file": skillID + ".zip", "sha256": hex.EncodeToString(sum[:]), "replaces": []string{previous}}}
			raw, _ := json.Marshal(manifest)
			if err := os.WriteFile(filepath.Join(directory, "skills.json"), raw, 0600); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(directory, skillID+".zip")
			if err := os.WriteFile(file, data, 0600); err != nil {
				t.Fatal(err)
			}
			installed := ""
			uploads := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method == "GET" {
					items := []map[string]any{}
					if installed != "" {
						items = append(items, map[string]any{"id": skillID, "digest": installed, "enabled": false})
					}
					json.NewEncoder(w).Encode(map[string]any{"items": items})
					return
				}
				if r.URL.Path != "/api/v1/admin/skills/packages" || r.Header.Get("Content-Type") != "application/zip" {
					t.Error("Invalid skill upload", r.URL)
				}
				if installed != "" && r.URL.Query().Get("replace_digest") != previous {
					t.Error("Missing exact predecessor")
				}
				uploads++
				w.WriteHeader(201)
			}))
			defer server.Close()
			install := func() {
				t.Helper()
				if err := installBundledSkillPackages(server.URL, directory, server.Client()); err != nil {
					t.Fatal(err)
				}
			}
			install()
			installed = previous
			install()
			installed = strings.Repeat("c", 64)
			install()
			if uploads != 2 {
				t.Fatal("Local skill was overwritten", uploads)
			}
			installed = ""
			if err := os.WriteFile(file, []byte("corrupt"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := installBundledSkillPackages(server.URL, directory, server.Client()); err == nil || !strings.Contains(err.Error(), "checksum") {
				t.Fatal("Corrupt skill was accepted", err)
			}
			manifest[0]["file"] = "../" + skillID + ".zip"
			raw, _ = json.Marshal(manifest)
			os.WriteFile(filepath.Join(directory, "skills.json"), raw, 0600)
			if err := installBundledSkillPackages(server.URL, directory, server.Client()); err == nil {
				t.Fatal("Traversal was accepted")
			}
		})
	}
}
