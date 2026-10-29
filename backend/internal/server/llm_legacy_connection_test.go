package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mumg/ai_secretary/backend/internal/config"
	"github.com/mumg/ai_secretary/backend/internal/store"
)

// Build the real historical schema before seeding settings, rather than merely
// changing a revision marker on a current database.
func legacyLLMServer(t *testing.T, revision int, payload M) *Server {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL")
	}
	ctx := t.Context()
	admin := must(pgxpool.New(ctx, dsn))
	schema := "go_test_" + strings.ReplaceAll(newID(), "-", "")
	_, err := admin.Exec(ctx, "CREATE SCHEMA "+store.Quote(schema))
	if err != nil {
		admin.Close()
		t.Fatal(err)
	}
	pc := must(pgxpool.ParseConfig(dsn))
	pc.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	pool := must(pgxpool.NewWithConfig(ctx, pc))
	t.Cleanup(func() {
		pool.Close()
		admin.Exec(context.Background(), "DROP SCHEMA "+store.Quote(schema)+" CASCADE")
		admin.Close()
	})
	for n := 1; n <= revision; n++ {
		sql := must(os.ReadFile(filepath.Join("..", "store", "migrations", fmt.Sprintf("%04d.sql", n))))
		if _, err := pool.Exec(ctx, string(sql)); err != nil {
			t.Fatal("historical migration", n, err)
		}
	}
	key := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(key, []byte(strings.Repeat("synthetic-secret-", 4)), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{MasterKeyFile: key, PublicURL: "https://localhost", LLMURL: "http://127.0.0.1:11434", WebDir: "../../../platforms/web/public"}
	payload = copyMap(payload)
	if plain := str(payload, "synthetic_key"); plain != "" {
		payload["llm_api_key_encrypted"] = must(cfg.Encrypt(plain))
		delete(payload, "synthetic_key")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO system_settings(id,payload) VALUES(1,$1)`, must(json.Marshal(payload))); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TABLE alembic_version(version_num varchar(32) PRIMARY KEY); INSERT INTO alembic_version VALUES('%04d')`, revision)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.Migrate(ctx, pool); err != nil {
			t.Fatal("upgrade", err)
		}
	}
	return New(pool, cfg, strings.TrimSpace(string(must(os.ReadFile("../../../version")))))
}

func legacyLLMItems(t *testing.T, s *Server) []M {
	t.Helper()
	result := M(call(t, s, "GET", "/api/v1/admin/llm/connections", nil, 200).(map[string]any))
	raw := string(must(json.Marshal(result)))
	if strings.Contains(raw, "synthetic-private-key") || strings.Contains(raw, "llm_api_key_encrypted") || strings.Contains(raw, "\"api_key\":") {
		t.Fatal("connection registry exposed a credential")
	}
	return workflowRecords(result["items"])
}

func TestLegacyLLMConnectionSurvivesHistoricalUpgrade(t *testing.T) {
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-private-key" {
			t.Error("legacy authentication was not retained")
		}
		writeJSON(w, 200, M{"choices": []M{{"message": M{"content": "Synthetic answer"}}}})
	}))
	defer endpoint.Close()
	for _, revision := range []int{58, 62, 76, 99} {
		t.Run(fmt.Sprint(revision), func(t *testing.T) {
			s := legacyLLMServer(t, revision, M{"llm": M{"provider": "openai_compatible", "base_url": endpoint.URL, "model": "synthetic-original", "temperature": 0.35, "request_timeout_seconds": 180, "max_parallel_requests": 2}, "synthetic_key": "synthetic-private-key"})
			var before string
			if err := s.Pool.QueryRow(t.Context(), "SELECT payload::text FROM system_settings WHERE id=1").Scan(&before); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				items := legacyLLMItems(t, s)
				if len(items) != 1 {
					t.Fatal("legacy model missing or duplicated", len(items))
				}
				c := items[0]
				if c["id"] != "default" || c["provider"] != "openai_compatible" || c["model"] != "synthetic-original" || c["base_url"] != endpoint.URL || !boolean(c, "is_selected_default") || !boolean(c, "api_key_configured") || num(obj(c, "settings"), "temperature") != 0.35 || num(obj(c, "settings"), "max_parallel_requests") != 2 {
					t.Fatal("legacy connection settings changed", c)
				}
			}
			var after string
			if err := s.Pool.QueryRow(t.Context(), "SELECT payload::text FROM system_settings WHERE id=1").Scan(&after); err != nil || before != after {
				t.Fatal("listing rewrote inherited settings", err)
			}
			if result, err := runRoutedLLM(t, s, "archive_answer"); err != nil || str(result, "answer") != "Synthetic answer" {
				t.Fatal("legacy route stopped working", err)
			}
			other := routingConnection(t, s, "Additional fixture", "ollama", "https://another.example.test", "synthetic-other", "", M{})
			if items := legacyLLMItems(t, s); len(items) != 2 || items[0]["id"] != other["id"] || items[1]["id"] != "default" {
				t.Fatal("additional connection hid legacy model", len(items))
			}
			original := legacyLLMItems(t, s)[1]
			body := pick(original, "label", "provider", "base_url", "model", "settings", "enabled")
			body["model"] = "synthetic-edited"
			edited := M(call(t, s, "PUT", "/api/v1/admin/llm/connections/default", body, 200).(map[string]any))
			if edited["id"] == "default" || !boolean(edited, "api_key_configured") {
				t.Fatal("legacy edit did not create a managed connection")
			}
			items := legacyLLMItems(t, s)
			if len(items) != 2 {
				t.Fatal("legacy edit left a duplicate model", len(items))
			}
			selected := 0
			for _, c := range items {
				if boolean(c, "is_selected_default") {
					selected++
					if c["id"] != edited["id"] || c["model"] != "synthetic-edited" {
						t.Fatal("edited model not selected", c)
					}
				}
			}
			if selected != 1 {
				t.Fatal("edited legacy default not retained")
			}
			policyJob(t, s, func(q *request) {
				cfg, err := q.llmConnection("default")
				if err != nil || num(cfg, "temperature") != 0.35 || num(cfg, "max_parallel_requests") != 2 || num(cfg, "request_timeout_seconds") != 180 {
					t.Fatal("editing changed inherited generation parameters", err)
				}
				if len(obj(q.one("SELECT settings FROM llm_connections WHERE id=$1", edited["id"]), "settings")) != 0 {
					t.Fatal("editing froze unchanged global parameters")
				}
			})
			if _, err := runRoutedLLM(t, s, "archive_answer"); err != nil {
				t.Fatal("edited model lost its key", err)
			}
		})
	}
}

func TestLegacyLLMConnectionPreservesFileInheritance(t *testing.T) {
	s := testServer(t)
	s.Config.Preconfiguration = config.Preconfiguration{Settings: config.Object{"llm": config.Object{"provider": "openai_compatible", "base_url": "https://first.example.test", "model": "synthetic-first"}}, LLMAPIKey: "synthetic-private-key"}
	if items := legacyLLMItems(t, s); len(items) != 1 || items[0]["model"] != "synthetic-first" {
		t.Fatal("file-configured model missing")
	}
	s.Config.Preconfiguration.Settings["llm"] = config.Object{"provider": "openai_compatible", "base_url": "https://second.example.test", "model": "synthetic-second"}
	items := legacyLLMItems(t, s)
	if len(items) != 1 || items[0]["model"] != "synthetic-second" || items[0]["base_url"] != "https://second.example.test" {
		t.Fatal("listing froze inherited file settings")
	}
	var count int
	if err := s.Pool.QueryRow(t.Context(), "SELECT count(*) FROM llm_connections").Scan(&count); err != nil || count != 0 {
		t.Fatal("file model was silently copied to database", count, err)
	}
}

func TestLegacyLLMConnectionEditScopesCredentials(t *testing.T) {
	for _, tc := range []struct {
		name             string
		clear, changeURL bool
		wantKey          string
	}{
		{name: "keep", wantKey: "synthetic-private-key"}, {name: "clear", clear: true}, {name: "different endpoint", changeURL: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			s.Config.Preconfiguration = config.Preconfiguration{Settings: config.Object{"llm": config.Object{"provider": "openai_compatible", "base_url": "https://original.example.test", "model": "synthetic-model"}}, LLMAPIKey: "synthetic-private-key"}
			body := pick(legacyLLMItems(t, s)[0], "label", "provider", "base_url", "model", "settings", "enabled")
			body["clear_api_key"] = tc.clear
			if tc.changeURL {
				body["base_url"] = "https://changed.example.test"
			}
			disabled := copyMap(body)
			disabled["enabled"] = false
			call(t, s, "PUT", "/api/v1/admin/llm/connections/default", disabled, 409)
			edited := M(call(t, s, "PUT", "/api/v1/admin/llm/connections/default", body, 200).(map[string]any))
			policyJob(t, s, func(q *request) {
				cfg, err := q.llmConnection("default")
				if err != nil || str(cfg, "api_key") != tc.wantKey || q.llmDefaultConnectionID() != str(edited, "id") {
					t.Fatal("legacy credential scope changed", err)
				}
			})
		})
	}
}

func TestLegacyLLMDefaultsStayVisibleWithBundledRuntime(t *testing.T) {
	t.Setenv("LOCAL_LLM_URL", "http://127.0.0.1:18090")
	fresh := testServer(t)
	if len(legacyLLMItems(t, fresh)) != 0 {
		t.Fatal("fresh installation acquired an unselected local model")
	}
	old := legacyLLMServer(t, 62, M{"llm": M{"model": "synthetic-ollama"}})
	items := legacyLLMItems(t, old)
	if len(items) != 1 || items[0]["provider"] != "ollama" || items[0]["base_url"] != old.Config.LLMURL || items[0]["model"] != "synthetic-ollama" {
		t.Fatal("old model was replaced by bundled defaults")
	}
}

func TestLegacyLLMConnectionSurvivesDefaultSwitch(t *testing.T) {
	for _, same := range []bool{false, true} {
		t.Run(fmt.Sprint(same), func(t *testing.T) {
			originalURL := "https://original.example.test"
			if same {
				originalURL += "/v1/"
			}
			s := legacyLLMServer(t, 99, M{"llm": M{"provider": "openai_compatible", "base_url": originalURL, "model": "synthetic-original", "temperature": 0.35}, "synthetic_key": "synthetic-private-key"})
			url, model, key, settings := "https://replacement.example.test", "synthetic-replacement", "synthetic-replacement-key", M{"temperature": 0.8}
			if same {
				url, model, key, settings = "https://original.example.test", "synthetic-original", "synthetic-private-key", M{}
			}
			next := routingConnection(t, s, "Replacement fixture", "openai_compatible", url, model, key, settings)
			for range 2 {
				call(t, s, "POST", "/api/v1/admin/llm/connections/"+str(next, "id")+"/default", M{}, 200)
			}
			items := legacyLLMItems(t, s)
			if same {
				if len(items) != 1 {
					t.Fatal("equivalent legacy model was duplicated")
				}
				return
			}
			if len(items) != 2 {
				t.Fatal("changing default discarded original model", len(items))
			}
			for _, item := range items {
				if item["id"] == next["id"] {
					if !boolean(item, "is_selected_default") {
						t.Fatal("replacement not selected")
					}
					continue
				}
				if item["id"] == "default" || item["model"] != "synthetic-original" || boolean(item, "is_selected_default") {
					t.Fatal("original connection identity changed")
				}
				policyJob(t, s, func(q *request) {
					cfg, err := q.llmConnection(str(item, "id"))
					if err != nil || str(cfg, "api_key") != "synthetic-private-key" || num(cfg, "temperature") != 0.35 {
						t.Fatal("original connection credentials or parameters lost", err)
					}
				})
			}
		})
	}
}
