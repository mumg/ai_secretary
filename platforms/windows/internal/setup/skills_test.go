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
