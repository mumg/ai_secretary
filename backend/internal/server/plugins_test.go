package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/contracts"
	"github.com/mumg/ai_secretary/backend/internal/safelog"
)

func testPluginPackage(t *testing.T, digest string) []byte {
	return testPluginPackageVersion(t, digest, "1.0.0")
}

func testPluginPackageVersion(t *testing.T, digest, version string) []byte {
	t.Helper()
	module := []byte("export default async function run() { return 'ready'; }\n")
	dependency := []byte("export const marker = 'sample';\n")
	if digest == "" {
		sum := sha256.Sum256(module)
		digest = hex.EncodeToString(sum[:])
	}
	dependencySum := sha256.Sum256(dependency)
	manifest := M{"id": "sample_chat", "label": "Sample chat", "version": version, "api_version": "0.1.0",
		"permissions": []string{"conversations.write"}, "runtime": "nodejs", "entrypoint": "dist/index.mjs",
		"sha256": M{"dist/index.mjs": digest, "node_modules/sample/index.mjs": hex.EncodeToString(dependencySum[:])}}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, data := range map[string][]byte{"manifest.json": must(json.Marshal(manifest)), "dist/index.mjs": module,
		"node_modules/sample/index.mjs": dependency} {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		writer, err := archive.CreateHeader(header)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func rewritePluginManifest(t *testing.T, raw []byte, edit func(M)) []byte {
	t.Helper()
	archive, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, file := range archive.File {
		reader, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		content, err := io.ReadAll(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		if file.Name == "manifest.json" {
			var manifest M
			if err := json.Unmarshal(content, &manifest); err != nil {
				t.Fatal(err)
			}
			edit(manifest)
			content = must(json.Marshal(manifest))
		}
		header := &zip.FileHeader{Name: file.Name, Method: zip.Deflate}
		header.SetMode(0600)
		if _, err := must(writer.CreateHeader(header)).Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return output.Bytes()
}

func testSourcePluginPackage(t *testing.T, version string, edit func(M)) []byte {
	t.Helper()
	module := []byte("export default async function run() {}\n")
	digest := sha256.Sum256(module)
	manifest := M{"id": "sample_wiki", "label": "Sample wiki", "version": version,
		"api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "plugin.mjs",
		"permissions": []string{pluginResourceRead}, "sha256": M{"plugin.mjs": hex.EncodeToString(digest[:])},
		"source_capabilities": []M{{"id": "pages", "label": "Pages",
			"permissions":         []string{pluginResourceRead},
			"settings_fields":     []M{{"id": "url", "label": "URL", "required": true}},
			"configuration_steps": []M{{"id": "connection", "label": "Connection", "fields": []string{"url"}}},
			"resource_rules": []M{{"url_setting": "url", "pattern": `pages/[0-9]+`, "type": "document",
				"operations": []string{"availability", "get"}}}}},
	}
	if edit != nil {
		edit(manifest)
	}
	var body bytes.Buffer
	archive := zip.NewWriter(&body)
	for name, content := range map[string][]byte{"manifest.json": must(json.Marshal(manifest)), "plugin.mjs": module} {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		if _, err := must(archive.CreateHeader(header)).Write(content); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}

func TestPluginConfigurationUnchanged(t *testing.T) {
	base := M{"settings_fields": []M{{"id": "url", "label": "URL"}},
		"configuration_steps": []M{{"id": "connection", "fields": []string{"url"}}},
		"resource_rules":      []M{{"url_setting": "url", "pattern": "pages/[0-9]+"}}}
	copyManifest := func() M {
		var result M
		check(json.Unmarshal(must(json.Marshal(base)), &result))
		return result
	}
	if !pluginConfigurationUnchanged(base, copyManifest(), []string{pluginResourceRead}, []string{pluginResourceRead}) {
		t.Fatal("identical configuration was treated as changed")
	}
	for _, key := range []string{"settings_fields", "configuration_steps", "resource_rules"} {
		changed := copyManifest()
		changed[key] = []any{}
		if pluginConfigurationUnchanged(base, changed, []string{pluginResourceRead}, []string{pluginResourceRead}) {
			t.Fatalf("removed %s did not require reconfiguration", key)
		}
	}
	if pluginConfigurationUnchanged(base, copyManifest(), []string{pluginResourceRead}, []string{pluginResourceRead, pluginTaskWrite}) {
		t.Fatal("permission change did not require reconfiguration")
	}
}

func uploadSourcePluginPackage(t *testing.T, s *Server, raw []byte, want int) M {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(raw))
	r.Header.Set("Content-Type", "application/octet-stream")
	r.Header.Set("X-Plugin-Filename", "sample.secretary-plugin")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("package upload: %d %s", w.Code, w.Body.String())
	}
	var result M
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func signedPluginCall(t *testing.T, s *Server, id, secret, nonce string, body any, want int) map[string]any {
	return signedPluginPathCall(t, s, id, secret, nonce, "conversations:batch", body, want)
}

func signedPluginPathCall(t *testing.T, s *Server, id, secret, nonce, resource string, body any, want int) map[string]any {
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/plugins/" + id + "/" + resource
	r := httptest.NewRequest("POST", path, bytes.NewReader(raw))
	timestamp := strconv.FormatInt(time.Now().Unix(), 10)
	digest := sha256.Sum256(raw)
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write([]byte(timestamp + "\n" + nonce + "\nPOST\n" + path + "\n" + hex.EncodeToString(digest[:])))
	r.Header.Set("X-Plugin-Timestamp", timestamp)
	r.Header.Set("X-Plugin-Nonce", nonce)
	r.Header.Set("X-Plugin-Signature", hex.EncodeToString(mac.Sum(nil)))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != want {
		t.Fatalf("got %d, want %d: %s", w.Code, want, w.Body.String())
	}
	var result map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	return result
}

func TestConversationPluginCanReportSourceStatistics(t *testing.T) {
	s := testServer(t)
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "conversation_source", "label": "Sample conversation source", "permissions": []string{"conversations.write"},
	}, 201).(map[string]any)
	signedPluginPathCall(t, s, "conversation_source", str(created, "secret"), "conversation_status_01", "status",
		M{"status": "OK", "metrics": M{"poll_records": 0}}, 200)
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	found := false
	for _, raw := range status["components"].([]any) {
		component := raw.(map[string]any)
		if component["id"] != "plugin-conversation_source" {
			continue
		}
		found = true
		metrics := component["metrics"].(map[string]any)
		if metrics["poll_records"] != float64(0) || metrics["source_events"] != float64(0) {
			t.Fatal("conversation source statistics missing", metrics)
		}
	}
	if !found {
		t.Fatal("conversation source missing from monitoring")
	}
}

func TestPluginStatusReportsOnlyRepeatedFailuresAndClearsOnSuccess(t *testing.T) {
	s := testServer(t)
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "retry_source", "label": "Sample retry source", "permissions": []string{"conversations.write"},
	}, 201).(map[string]any)
	secret := str(created, "secret")
	read := func() (string, *string, int) {
		t.Helper()
		var status string
		var message *string
		var failures int
		if err := s.Pool.QueryRow(context.Background(), `SELECT c.status,s.last_error,s.sync_failure_count
			FROM communication_sources s JOIN component_statuses c ON c.id='plugin-retry_source'
			WHERE s.id='plugin_retry_source'`).Scan(&status, &message, &failures); err != nil {
			t.Fatal(err)
		}
		return status, message, failures
	}
	for attempt := 1; attempt <= 3; attempt++ {
		signedPluginPathCall(t, s, "retry_source", secret, "retry_status_fail_0"+strconv.Itoa(attempt), "status",
			M{"status": "DEGRADED", "message": "Sample upstream unavailable"}, 200)
		status, message, failures := read()
		if failures != attempt {
			t.Fatal("unexpected failure count", failures)
		}
		if attempt < 3 && (status != "UNKNOWN" || message != nil) {
			t.Fatal("transient plugin failure became visible", status, message)
		}
		if attempt == 3 && (status != "DEGRADED" || message == nil) {
			t.Fatal("persistent plugin failure was not reported", status, message)
		}
	}
	success := signedPluginPathCall(t, s, "retry_source", secret, "retry_status_success_01", "status", M{"status": "OK", "message": "Synthetic synchronization complete"}, 200)
	if success["message"] != "Synthetic synchronization complete" {
		t.Fatal("success status message was discarded")
	}
	var ttl float64
	var runtimeState string
	if err := s.Pool.QueryRow(context.Background(), `SELECT extract(epoch FROM c.expires_at-c.observed_at),p.runtime_state FROM component_statuses c
		JOIN plugin_installations p ON p.id='retry_source' WHERE c.id='plugin-retry_source'`).Scan(&ttl, &runtimeState); err != nil {
		t.Fatal(err)
	}
	if ttl < 900 || runtimeState != "RUNNING" {
		t.Fatal("plugin status expired before next poll or runtime was not restored", ttl, runtimeState)
	}
	if status, message, failures := read(); status != "OK" || message != nil || failures != 0 {
		t.Fatal("plugin success did not reset failure", status, message, failures)
	}
	signedPluginPathCall(t, s, "retry_source", secret, "retry_status_fail_04", "status",
		M{"status": "ERROR", "message": "Sample upstream unavailable"}, 200)
	if status, message, failures := read(); status != "OK" || message != nil || failures != 1 {
		t.Fatal("first plugin failure after recovery became visible", status, message, failures)
	}
}

func TestPluginTasksDoNotReopenCompletedTask(t *testing.T) {
	s := testServer(t)
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "task_source", "label": "Sample task source", "permissions": []string{"tasks.write"},
	}, 201).(map[string]any)
	secret := str(created, "secret")
	first := M{"tasks": []M{{"external_id": "sample-1", "title": "Review neutral request",
		"status": "NEW", "priority": "HIGH", "due_at": "2026-10-10T10:00:00Z"}}, "close_missing": false}
	result := signedPluginPathCall(t, s, "task_source", secret, "task_nonce_00000001", "tasks:batch", first, 200)
	if result["created"] != float64(1) {
		t.Fatal(result)
	}
	taskID := result["items"].([]any)[0].(map[string]any)["task_id"]
	if _, err := s.Pool.Exec(context.Background(), "UPDATE tasks SET status='COMPLETED' WHERE id=$1", taskID); err != nil {
		t.Fatal(err)
	}
	second := M{"tasks": []M{{"external_id": "sample-1", "title": "Changed source title",
		"status": "NEW", "priority": "HIGH", "due_at": "2026-10-20T10:00:00Z"}}, "close_missing": false}
	result = signedPluginPathCall(t, s, "task_source", secret, "task_nonce_00000002", "tasks:batch", second, 200)
	if result["unchanged"] != float64(1) || result["items"].([]any)[0].(map[string]any)["status"] != "COMPLETED" {
		t.Fatal("plugin reopened a completed task", result)
	}
	signedPluginPathCall(t, s, "task_source", secret, "task_nonce_00000003", "status",
		M{"status": "BUSY", "message": "Loading sample data", "metrics": M{"poll_records": 3, "poll_created": 1}}, 200)
	var status string
	if err := s.Pool.QueryRow(context.Background(), "SELECT status FROM component_statuses WHERE id='plugin-task_source'").Scan(&status); err != nil || status != "BUSY" {
		t.Fatal("plugin status was not recorded", status, err)
	}
	monitoring := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	seen := false
	for _, raw := range monitoring["components"].([]any) {
		component := raw.(map[string]any)
		if component["id"] != "plugin-task_source" {
			continue
		}
		seen = true
		metrics := component["metrics"].(map[string]any)
		if metrics["source_tasks"] != float64(1) || metrics["poll_records"] != float64(3) {
			t.Fatal("plugin source statistics are incomplete", metrics)
		}
	}
	if !seen {
		t.Fatal("plugin source missing from monitoring")
	}
	signedPluginPathCall(t, s, "task_source", secret, "task_nonce_00000005", "status",
		M{"status": "OK", "metrics": M{"source_tasks": 999}}, 422)
	signedPluginPathCall(t, s, "task_source", secret, "task_nonce_00000004", "conversations:batch", M{"messages": []any{}}, 403)
}

func TestPluginTaskStateAndManualAnalysisAreSourceScoped(t *testing.T) {
	s := testServer(t)
	first := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "gitlab_sample", "label": "Fictional GitLab", "permissions": []string{pluginTaskWrite, pluginLLMAnalyze},
	}, 201).(map[string]any)
	second := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "other_sample", "label": "Other source", "permissions": []string{pluginTaskWrite},
	}, 201).(map[string]any)
	created := signedPluginPathCall(t, s, "gitlab_sample", str(first, "secret"), "gitlab_nonce_0001", "tasks:batch",
		M{"mode": "assigned_delta", "tasks": []M{{"external_id": "gitlab:42:issue:7",
			"title": "Neutral task", "description": "Analyze fictional item", "status": "NEW"}}}, 200)
	taskID := created["items"].([]any)[0].(map[string]any)["task_id"]
	signedPluginPathCall(t, s, "gitlab_sample", str(first, "secret"), "gitlab_nonce_0002", "tasks:state",
		M{"external_id": "gitlab:42:issue:7", "value": M{"sha": "fictional"}}, 200)
	foreign := signedPluginPathCall(t, s, "other_sample", str(second, "secret"), "gitlab_nonce_0003", "tasks:state",
		M{"external_id": "gitlab:42:issue:7"}, 200)
	if foreign["found"] != false {
		t.Fatal("plugin task state crossed a source boundary", foreign)
	}
	queued := call(t, s, "POST", "/api/v1/tasks/"+str(M{"id": taskID}, "id")+"/source-analysis", M{}, 200).(map[string]any)
	if queued["queued"] != true {
		t.Fatal("manual analysis was not queued", queued)
	}
	pending := signedPluginPathCall(t, s, "gitlab_sample", str(first, "secret"), "gitlab_nonce_0004", "tasks:list",
		M{"pending_only": true, "limit": 1}, 200)
	items := pending["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["manual_requested_at"] != queued["requested_at"] {
		t.Fatal("manual analysis was not visible to source plugin", pending)
	}
	signedPluginPathCall(t, s, "gitlab_sample", str(first, "secret"), "gitlab_nonce_0005", "tasks:analysis-result",
		M{"external_id": "gitlab:42:issue:7", "requested_at": queued["requested_at"], "result": "no_changes"}, 200)
	detail := call(t, s, "GET", "/api/v1/tasks/"+str(M{"id": taskID}, "id"), nil, 200).(map[string]any)
	source := detail["source"].(map[string]any)
	if source["analysis_action_available"] != true || source["manual_analysis_result"] != "no_changes" {
		t.Fatal("manual analysis result is missing from task card", source)
	}
}

func TestPluginDocumentExtractionUsesLocalParser(t *testing.T) {
	s := testServer(t)
	parser := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/extract" || r.Method != http.MethodPost {
			t.Error("unexpected parser request", r.URL.Path, r.Method)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Error(err)
			return
		}
		defer file.Close()
		if header.Filename != "sample.pdf" {
			t.Error("wrong filename", header.Filename)
		}
		_, _ = w.Write([]byte(`{"text":"Fictional document text","truncated":false}`))
	}))
	defer parser.Close()
	s.Config.ParserURL = parser.URL
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "document_source", "label": "Fictional documents",
		"permissions": []string{pluginTaskWrite, pluginDocumentExtract},
	}, 201).(map[string]any)
	result := signedPluginPathCall(t, s, "document_source", str(created, "secret"), "document_nonce_0001",
		"documents:extract", M{"filename": "sample.pdf", "data_base64": base64.StdEncoding.EncodeToString([]byte("sample bytes"))}, 200)
	if result["text"] != "Fictional document text" {
		t.Fatal("parser result missing", result)
	}
	signedPluginPathCall(t, s, "document_source", str(created, "secret"), "document_nonce_0002",
		"documents:extract", M{"filename": "sample.exe", "data_base64": base64.StdEncoding.EncodeToString([]byte("sample bytes"))}, 415)
}

func TestTaskPluginAdoptsExistingExternalSource(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	call(t, s, "PUT", "/api/v1/external-task-sources/legacy_tasks", M{
		"label": "Legacy tasks", "enabled": true,
	}, 200)
	previous := call(t, s, "POST", "/api/v1/external-task-sources/legacy_tasks/tasks:batch", M{
		"tasks": []M{{"external_id": "sample-1", "title": "Legacy sample task"}},
	}, 200).(map[string]any)
	oldID := previous["items"].([]any)[0].(map[string]any)["task_id"]
	module := []byte("export default async function run() {}\n")
	digest := sha256.Sum256(module)
	manifest := M{"id": "task_plugin", "label": "Sample task plugin", "version": "1.0.0",
		"api_version": "0.1.0", "runtime": "nodejs", "permissions": []string{"tasks.write"},
		"entrypoint": "plugin.mjs", "adopt_source_id": "legacy_tasks",
		"settings_fields": []M{{"id": "cookie", "label": "Sample cookie", "secret": true}},
		"sha256":          M{"plugin.mjs": hex.EncodeToString(digest[:])}}
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, content := range map[string][]byte{"manifest.json": must(json.Marshal(manifest)), "plugin.mjs": module} {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		_, _ = must(archive.CreateHeader(header)).Write(content)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(buffer.Bytes()))
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("X-Plugin-Filename", "sample.secretary-plugin")
	response := httptest.NewRecorder()
	s.ServeHTTP(response, request)
	if response.Code != 201 {
		t.Fatal(response.Code, response.Body.String())
	}
	var installed M
	if err := json.Unmarshal(response.Body.Bytes(), &installed); err != nil {
		t.Fatal(err)
	}
	if installed["source_id"] != "legacy_tasks" {
		t.Fatal("existing source was not adopted", installed)
	}
	call(t, s, "POST", "/api/v1/external-task-sources/legacy_tasks/tasks:batch", M{
		"tasks": []M{{"external_id": "sample-2", "title": "Legacy writer after adoption"}},
	}, 409)
	call(t, s, "PUT", "/api/v1/admin/plugins/task_plugin/settings", M{
		"values": M{"cookie": "sample=secret"},
	}, 200)
	listed := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if len(listed) != 1 || listed[0].(map[string]any)["settings_configured"] != true {
		t.Fatal("plugin settings were not recorded", listed)
	}
	listedJSON := string(must(json.Marshal(listed)))
	if strings.Contains(listedJSON, "sample=secret") {
		t.Fatal("plugin settings leaked through listing")
	}
	file := s.pluginSettingsPath("task_plugin")
	info, err := os.Stat(file)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("plugin settings permissions are not private", err, info)
	}
	call(t, s, "POST", "/api/v1/admin/plugins/task_plugin/enable", M{}, 200)
	imported := signedPluginPathCall(t, s, "task_plugin", str(installed, "secret"),
		"adopt_nonce_000001", "tasks:batch", M{"tasks": []M{{
			"external_id": "sample-1", "title": "New title after adoption", "status": "NEW",
		}}}, 200)
	if imported["unchanged"] != float64(1) || imported["items"].([]any)[0].(map[string]any)["task_id"] != oldID {
		t.Fatal("adoption duplicated or changed the task", imported)
	}
}

func TestLocallyBuiltTabsPluginPackage(t *testing.T) {
	path := os.Getenv("TEST_TABS_PLUGIN_PACKAGE")
	if path == "" {
		t.Skip("set TEST_TABS_PLUGIN_PACKAGE for a local package check")
	}
	packageBytes, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := inspectPluginPackage(packageBytes)
	if err != nil || manifest.ID != "tabs_new_services" ||
		manifest.AdoptSourceID != "" ||
		manifest.Version != "1.4.1" || manifest.Icon != "assets/tabs-icon.png" || len(manifest.AuthFlows) != 0 ||
		len(manifest.Permissions) != 1 || manifest.Permissions[0] != pluginTaskWrite ||
		len(manifest.SettingsFields) != 0 || len(manifest.SourceCapabilities) != 1 ||
		manifest.SourceCapabilities[0].ID != "approvals" ||
		len(manifest.SourceCapabilities[0].SettingsFields) != 2 ||
		manifest.SourceCapabilities[0].SettingsFields[1].ID != "api_key" ||
		!manifest.SourceCapabilities[0].SettingsFields[1].Secret {
		t.Fatal("built Tabs plugin package is invalid", err)
	}
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	request := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(packageBytes))
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("X-Plugin-Filename", "tabs.secretary-plugin")
	response := httptest.NewRecorder()
	s.ServeHTTP(response, request)
	if response.Code != 201 {
		t.Fatal("Tabs package upload failed", response.Code, response.Body.String())
	}
	items := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["is_template"] != true {
		t.Fatal("Tabs must install as a source template", items)
	}
	if items[0].(map[string]any)["icon_url"] != "/api/v1/admin/plugin-icons/tabs_new_services" {
		t.Fatal("Tabs icon URL is missing", items)
	}
	iconResponse := httptest.NewRecorder()
	s.ServeHTTP(iconResponse, httptest.NewRequest("GET", "/api/v1/admin/plugin-icons/tabs_new_services", nil))
	if iconResponse.Code != 200 || iconResponse.Header().Get("Content-Type") != "image/png" || len(iconResponse.Body.Bytes()) == 0 {
		t.Fatal("Tabs icon could not be loaded", iconResponse.Code)
	}
	first := call(t, s, "POST", "/api/v1/admin/plugins/tabs_new_services/sources", M{
		"capability_id": "approvals", "label": "Tabs A"}, 201).(map[string]any)
	second := call(t, s, "POST", "/api/v1/admin/plugins/tabs_new_services/sources", M{
		"capability_id": "approvals", "label": "Tabs B"}, 201).(map[string]any)
	for _, item := range []struct{ id, cluster, key string }{
		{first["id"].(string), "Example cluster A", "fictional-first-key"},
		{second["id"].(string), "Example cluster B", "fictional-second-key"},
	} {
		call(t, s, "PUT", "/api/v1/admin/plugins/"+item.id+"/settings", M{
			"values": M{"cluster": item.cluster, "api_key": item.key},
		}, 200)
	}
	saved, err := os.ReadFile(s.pluginSettingsPath(first["id"].(string)))
	if err != nil || !bytes.Contains(saved, []byte("fictional-first-key")) || bytes.Contains(saved, []byte("fictional-second-key")) {
		t.Fatal("source settings are not independent", err)
	}
	items = call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if len(items) != 3 || strings.Contains(string(must(json.Marshal(items))), "fictional-first-key") ||
		strings.Contains(string(must(json.Marshal(items))), "fictional-second-key") {
		t.Fatal("source settings leaked", items)
	}
	for _, expected := range []struct{ id, cluster string }{
		{first["id"].(string), "Example cluster A"},
		{second["id"].(string), "Example cluster B"},
	} {
		var source map[string]any
		for _, raw := range items {
			candidate := raw.(map[string]any)
			if candidate["id"] == expected.id {
				source = candidate
				break
			}
		}
		if source == nil || source["settings_values"].(map[string]any)["cluster"] != expected.cluster ||
			len(source["settings_values"].(map[string]any)) != 1 ||
			!slices.Contains(source["configured_fields"].([]any), "api_key") {
			t.Fatal("visible settings or secret presence were not restored", source)
		}
	}
}

func TestTabsLegacyPackageMigratesToIndependentSource(t *testing.T) {
	path := os.Getenv("TEST_TABS_PLUGIN_PACKAGE")
	if path == "" {
		t.Skip("set TEST_TABS_PLUGIN_PACKAGE for a local package check")
	}
	modern, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	legacy := rewritePluginManifest(t, modern, func(m M) {
		capability := m["source_capabilities"].([]any)[0].(map[string]any)
		m["version"] = "1.3.1"
		m["adopt_source_id"] = "legacy_tabs_source"
		m["settings_fields"] = capability["settings_fields"]
		delete(m, "source_capabilities")
	})
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	call(t, s, "PUT", "/api/v1/external-task-sources/legacy_tabs_source", M{"label": "Legacy example"}, 200)
	upload := func(raw []byte, want int) M {
		request := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(raw))
		request.Header.Set("Content-Type", "application/octet-stream")
		request.Header.Set("X-Plugin-Filename", "tabs.secretary-plugin")
		response := httptest.NewRecorder()
		s.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatal(response.Code, response.Body.String())
		}
		var result M
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	upload(legacy, 201)
	call(t, s, "PUT", "/api/v1/admin/plugins/tabs_new_services/settings", M{
		"values": M{"cluster": "Legacy cluster", "api_key": "fictional-legacy-key"},
	}, 200)
	cipher := must(s.Config.Encrypt(`"2026-10-05T09:00:00Z"`))
	if _, err := s.Pool.Exec(context.Background(),
		"INSERT INTO plugin_context_entries(plugin_id,key,value_cipher) VALUES($1,$2,$3)",
		"tabs_new_services", "last_sync_at", cipher); err != nil {
		t.Fatal(err)
	}
	updated := upload(modern, 200)
	instanceID := str(updated, "instance_id")
	if instanceID == "" || updated["source_id"] != "legacy_tabs_source" {
		t.Fatal("legacy source identity was lost", updated)
	}
	saved, err := os.ReadFile(s.pluginSettingsPath(instanceID))
	if err != nil || !bytes.Contains(saved, []byte("fictional-legacy-key")) {
		t.Fatal("legacy source settings were lost", err)
	}
	var moved string
	if err := s.Pool.QueryRow(context.Background(),
		"SELECT value_cipher FROM plugin_context_entries WHERE plugin_id=$1 AND key=$2",
		instanceID, "last_sync_at").Scan(&moved); err != nil || moved != cipher {
		t.Fatal("legacy plugin context was lost", err)
	}
	items := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["id"] == items[1].(map[string]any)["id"] {
		t.Fatal("package and source were not separated", items)
	}
	upload(rewritePluginManifest(t, modern, func(m M) { m["version"] = "1.4.1" }), 200)
	if _, err := os.ReadFile(s.pluginSettingsPath(instanceID)); err != nil {
		t.Fatal("source settings disappeared during package update", err)
	}
}

func TestPluginAuthFlowValidationAllowsDeclaredInterceptsOnly(t *testing.T) {
	fields := map[string]pluginSettingsField{
		"auth_code": {ID: "auth_code", Label: "Authorization code", Secret: true, Hidden: true},
	}
	flow := pluginAuthFlow{ID: "company_sso", Label: "Company sign-in",
		StartURL: "https://login.example.test/start", CredentialField: "auth_code",
		Capture: pluginAuthCapture{Kind: "response_location_query", Origin: "https://login.example.test",
			CallbackURL: "customapp://mobile/login", Parameter: "authCode"}}
	if !validPluginAuthFlow(flow, fields) {
		t.Fatal("registered response interception was rejected")
	}
	flow.StartURLCallbackParam = "returnUrl"
	flow.ExchangePath = "/api/v1/admin/plugin-auth/{plugin}/exchange"
	if !validPluginAuthFlow(flow, fields) {
		t.Fatal("prepared SSO exchange was rejected")
	}
	flow.ExchangePath = "/api/v1/admin/plugins/{plugin}/settings"
	if validPluginAuthFlow(flow, fields) {
		t.Fatal("arbitrary exchange route was accepted")
	}
	flow.ExchangePath = "/api/v1/admin/plugin-auth/{plugin}/exchange"
	flow.Capture.Origin = "https://login.example.test.evil.test"
	flow.Verification = pluginAuthVerify{URL: "https://login.example.test/verify", JSONPath: "status", Equals: "ok"}
	if validPluginAuthFlow(flow, fields) {
		t.Fatal("verification across undeclared origins was accepted")
	}
	flow.Capture.Origin = "https://login.example.test"
	fields["auth_code"] = pluginSettingsField{ID: "auth_code", Label: "Authorization code", Secret: true}
	if validPluginAuthFlow(flow, fields) {
		t.Fatal("visible credential field was accepted")
	}
}

func TestPluginSourceAuthHandlerOwnsDiscoveryAndTokenExchange(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is unavailable")
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	files := map[string][]byte{
		"plugin.mjs": []byte("export default async function run() {}\n"),
		"auth.mjs": []byte(`let raw=''; for await (const part of process.stdin) raw+=part;
const input=JSON.parse(raw); let result;
if(input.action==='discover') result={choices:[{id:'org:0',label:'Fictional Organization (SAML)'}]};
else if(input.action==='prepare') result={authorization_url:'https://login.example.test/sso/start?returnUrl=sampleapp%3A%2F%2Fmobile%2Flogin'};
else result={credentials:{access_token:'fictional-access',refresh_token:'fictional-refresh'}};
process.stdout.write(JSON.stringify(result));`),
	}
	checksums := M{}
	for name, contents := range files {
		digest := sha256.Sum256(contents)
		checksums[name] = hex.EncodeToString(digest[:])
	}
	flow := M{"id": "corporate_sso", "label": "Corporate SSO", "start_url": "https://login.example.test/sso/",
		"start_url_callback_param": "returnUrl", "exchange_path": "/api/v1/admin/plugin-auth/{plugin}/exchange",
		"handler": "auth.mjs", "identity_label": "Work email", "extra_credential_fields": []string{"refresh_token"},
		"capture": M{"kind": "response_location_query", "origin": "https://login.example.test",
			"callback_url": "sampleapp://mobile/login", "parameter": "authCode"},
		"verification": M{}, "credential_field": "access_token"}
	manifest := M{"id": "sample_auth", "label": "Sample auth", "version": "1.0.0", "api_version": "0.1.0",
		"runtime": "nodejs", "entrypoint": "plugin.mjs", "permissions": []string{pluginMeetingWrite, "auth.interactive"},
		"sha256": checksums, "source_capabilities": []M{{"id": "meetings", "label": "Meetings",
			"permissions": []string{pluginMeetingWrite, "auth.interactive"},
			"settings_fields": []M{{"id": "base_url", "label": "Gateway", "required": true},
				{"id": "access_token", "label": "Access", "secret": true, "hidden": true, "required": true},
				{"id": "refresh_token", "label": "Refresh", "secret": true, "hidden": true, "required": true}},
			"auth_flows": []M{flow}, "configuration_steps": []M{
				{"id": "connection", "label": "Connection", "fields": []string{"base_url"}},
				{"id": "corporate_sso", "label": "Corporate SSO", "auth_flow": "corporate_sso"}}}}}
	files["manifest.json"] = must(json.Marshal(manifest))
	var packed bytes.Buffer
	archive := zip.NewWriter(&packed)
	for name, contents := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		_, _ = must(archive.CreateHeader(header)).Write(contents)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	uploadSourcePluginPackage(t, s, packed.Bytes(), 201)
	created := call(t, s, "POST", "/api/v1/admin/plugins/sample_auth/sources",
		M{"label": "Fictional meetings", "capability_id": "meetings"}, 201).(map[string]any)
	id := created["id"].(string)
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings",
		M{"values": M{"base_url": "https://login.example.test"}}, 200)
	path := "/api/v1/admin/plugin-auth/" + id + "/corporate_sso"
	call(t, s, "POST", "/api/v1/admin/plugin-auth/sample_auth/corporate_sso/discover",
		M{"identity": "user@example.test"}, 404)
	discovered := call(t, s, "POST", path+"/discover", M{"identity": "user@example.test"}, 200).(map[string]any)
	if len(discovered["choices"].([]any)) != 1 {
		t.Fatal("source auth choices unavailable")
	}
	prepared := call(t, s, "POST", path+"/prepare", M{"identity": "user@example.test", "choice": "org:0"}, 200).(map[string]any)
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings",
		M{"values": M{"base_url": "https://changed.example.test"}}, 200)
	call(t, s, "POST", "/api/v1/admin/plugin-auth/"+id+"/exchange",
		M{"ticket": prepared["ticket"], "auth_code": "fictional-code", "authorization_url": prepared["authorization_url"]}, 409)
	prepared = call(t, s, "POST", path+"/prepare", M{"identity": "user@example.test", "choice": "org:0"}, 200).(map[string]any)
	call(t, s, "POST", "/api/v1/admin/plugin-auth/"+id+"/exchange",
		M{"ticket": prepared["ticket"], "auth_code": "fictional-code",
			"authorization_url": "https://login.example.test/sso/other?returnUrl=sampleapp%3A%2F%2Fmobile%2Flogin"}, 409)
	finished := call(t, s, "POST", "/api/v1/admin/plugin-auth/"+id+"/exchange",
		M{"ticket": prepared["ticket"], "auth_code": "fictional-code", "authorization_url": prepared["authorization_url"]}, 200).(map[string]any)
	if finished["saved"] != true || finished["access_token"] != nil {
		t.Fatal("plugin auth response leaked a credential", finished)
	}
	saved, err := os.ReadFile(s.pluginSettingsPath(id))
	if err != nil || !bytes.Contains(saved, []byte("fictional-refresh")) {
		t.Fatal("plugin source credentials were not stored", err)
	}
	listed := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)
	for _, raw := range listed["items"].([]any) {
		item := raw.(map[string]any)
		if item["id"] == id && item["auth_configured"] != true {
			t.Fatal("source authorization not visible to wizard")
		}
		if item["id"] == "sample_auth" && item["auth_configured"] == true {
			t.Fatal("package template must not have account settings")
		}
	}
}

func TestPluginAuthFailuresAreLoggedWithPluginContext(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js is unavailable")
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	files := map[string][]byte{
		"plugin.mjs": []byte("export default async function run() {}\n"),
		"auth.mjs": []byte(`let raw=''; for await (const part of process.stdin) raw+=part;
if (JSON.parse(raw).identity === 'broken@example.test') {
process.stdout.write('{"credentials":{"access_token":"fictional-secret-not-for-logs"}');
} else {
process.stderr.write('fictional transport diagnostics\n');
process.stdout.write(JSON.stringify({error:'fetch failed: unable to verify the first certificate'})); }`),
	}
	checksums := M{}
	for name, contents := range files {
		digest := sha256.Sum256(contents)
		checksums[name] = hex.EncodeToString(digest[:])
	}
	flow := M{"id": "corporate_sso", "label": "Corporate SSO", "start_url": "https://login.example.test/sso/",
		"start_url_callback_param": "returnUrl", "exchange_path": "/api/v1/admin/plugin-auth/{plugin}/exchange",
		"handler": "auth.mjs", "identity_label": "Work email", "credential_field": "access_token",
		"capture": M{"kind": "response_location_query", "origin": "https://login.example.test",
			"callback_url": "sampleapp://mobile/login", "parameter": "authCode"}, "verification": M{}}
	manifest := M{"id": "sample_auth", "label": "Sample auth", "version": "1.0.0", "api_version": "0.1.0",
		"runtime": "nodejs", "entrypoint": "plugin.mjs", "permissions": []string{pluginMeetingWrite, "auth.interactive"},
		"sha256": checksums, "source_capabilities": []M{{"id": "meetings", "label": "Meetings",
			"permissions": []string{pluginMeetingWrite, "auth.interactive"},
			"settings_fields": []M{{"id": "base_url", "label": "Gateway", "required": true},
				{"id": "access_token", "label": "Access", "secret": true, "hidden": true, "required": true}},
			"auth_flows": []M{flow}, "configuration_steps": []M{
				{"id": "connection", "label": "Connection", "fields": []string{"base_url"}},
				{"id": "corporate_sso", "label": "Corporate SSO", "auth_flow": "corporate_sso"}}}}}
	files["manifest.json"] = must(json.Marshal(manifest))
	var packed bytes.Buffer
	archive := zip.NewWriter(&packed)
	for name, contents := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		_, _ = must(archive.CreateHeader(header)).Write(contents)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	uploadSourcePluginPackage(t, s, packed.Bytes(), 201)
	created := call(t, s, "POST", "/api/v1/admin/plugins/sample_auth/sources",
		M{"label": "Fictional meetings", "capability_id": "meetings"}, 201).(map[string]any)
	id := created["id"].(string)
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(safelog.NewHandler(&logs, "server")))
	t.Cleanup(func() { slog.SetDefault(previous) })
	failed := call(t, s, "POST", "/api/v1/admin/plugin-auth/"+id+"/corporate_sso/discover",
		M{"identity": "user@example.test"}, 502).(map[string]any)
	if failed["detail"] != "fetch failed: unable to verify the first certificate" {
		t.Fatal("authorization error detail was not surfaced", failed)
	}
	record := logs.String()
	for _, expected := range []string{`"msg":"plugin authorization failed"`, `"plugin":"sample_auth"`,
		`"plugin_id":"` + id + `"`, `"action":"discover"`,
		"unable to verify the first certificate", "fictional transport diagnostics"} {
		if !strings.Contains(record, expected) {
			t.Fatalf("authorization failure diagnostics missing %q in %s", expected, record)
		}
	}
	logs.Reset()
	invalid := call(t, s, "POST", "/api/v1/admin/plugin-auth/"+id+"/corporate_sso/discover",
		M{"identity": "broken@example.test"}, 502).(map[string]any)
	if invalid["detail"] != "Invalid plugin authorization response" {
		t.Fatal("malformed response was not rejected", invalid)
	}
	if !strings.Contains(logs.String(), "plugin authorization response invalid") ||
		!strings.Contains(logs.String(), "invalid JSON response") || strings.Contains(logs.String(), "fictional-secret-not-for-logs") {
		t.Fatal("malformed response diagnostics must omit raw credentials", logs.String())
	}
}

func TestPluginBrowserCookieFlowUsesOnlyDeclaredSourceFields(t *testing.T) {
	fields := map[string]pluginSettingsField{
		"base_url": {ID: "base_url", Label: "Address", Required: true},
		"session":  {ID: "session", Label: "Session", Secret: true, Hidden: true},
	}
	flow := pluginAuthFlow{ID: "corporate_sso", Label: "Sign in", StartURLSetting: "base_url",
		VerifyPath: "/rest/api/user/current", CredentialField: "session",
		Capture: pluginAuthCapture{Kind: "browser_cookie"}}
	if !validPluginAuthFlow(flow, fields) {
		t.Fatal("declared cookie flow was rejected")
	}
	flow.VerifyPath = "//outside.example.test/login"
	if validPluginAuthFlow(flow, fields) {
		t.Fatal("external verification URL was accepted")
	}
}

func TestConfluencePluginPackageMatchesServerContract(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "confluence.secretary-plugin")
	command := exec.Command("python3", "../../../plugins/confluence/build_plugin.py", "--output", archive)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build Confluence plugin: %v: %s", err, output)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := inspectPluginPackage(data)
	if err != nil {
		t.Fatalf("Confluence package is invalid: %v", err)
	}
	if len(manifest.SourceCapabilities) != 3 || manifest.SourceCapabilities[2].ID != "publication" || len(manifest.SourceCapabilities[2].WorkflowComponents) != 1 || manifest.SourceCapabilities[1].ID != "knowledge" || manifest.SourceCapabilities[0].ID != "pages" ||
		len(manifest.SourceCapabilities[0].AuthFlows) != 0 {
		t.Fatal("Confluence package must use manual credentials")
	}
	for _, field := range manifest.SourceCapabilities[1].SettingsFields {
		if (field.ID == "root_page_id" || field.ID == "space_keys") && (!field.CatalogSearch || field.CatalogHandler != "catalog.mjs") {
			t.Fatal("Confluence source selection must use explicit catalog search", field.ID)
		}
	}
	if manifest.ConnectionCheck != "catalog.mjs" {
		t.Fatal("Confluence package must support connection authorization checks")
	}
	component := manifest.SourceCapabilities[2].WorkflowComponents[0]
	if component.ID != "publish_page" || component.Version != 2 || !slices.Contains(component.Reads, "title") || !slices.Contains(component.Reads, "context.body") ||
		!workflowValidateSchema(component.ParametersSchema, M{"parent_page_id": "42"}) || workflowValidateSchema(component.ParametersSchema, M{}) {
		t.Fatal("Confluence publication must expose a required node parent and read the standard envelope")
	}
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	uploadSourcePluginPackage(t, s, data, 201)
	adapter := call(t, s, "POST", "/api/v1/admin/plugins/confluence_resources/adapters", M{"capability_id": "pages", "label": "Synthetic wiki connection"}, 201).(map[string]any)
	endpoint := "/api/v1/admin/plugins/" + str(adapter, "id")
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"base_url": "https://wiki.example.test", "auth_type": "pat", "personal_token": "synthetic-token"}}, 200)
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"root_page_id": "42"}}, 422)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	for _, scope := range []M{{"scope_type": "space", "space_keys": "[\"TEAM\"]"}, {"scope_type": "page", "root_page_id": "42"}} {
		source := call(t, s, "POST", "/api/v1/admin/plugins/confluence_resources/sources", M{"capability_id": "knowledge", "adapter_id": adapter["id"], "label": "Synthetic wiki data"}, 201).(map[string]any)
		sourceEndpoint := "/api/v1/admin/plugins/" + str(source, "id")
		call(t, s, "POST", sourceEndpoint+"/configure:complete", M{}, 422)
		call(t, s, "PUT", sourceEndpoint+"/settings", M{"values": scope}, 200)
		call(t, s, "POST", sourceEndpoint+"/configure:complete", M{}, 200)
		own, err := readPluginConfig(s.pluginSettingsPath(str(source, "id")))
		if err != nil || own["personal_token"] != "" {
			t.Fatal("credentials copied to source", err)
		}
	}

	publication := call(t, s, "POST", "/api/v1/admin/plugins/confluence_resources/sources", M{"capability_id": "publication", "adapter_id": adapter["id"], "label": "Synthetic publication"}, 201).(map[string]any)
	publicationEndpoint := "/api/v1/admin/plugins/" + str(publication, "id")
	call(t, s, "PUT", publicationEndpoint+"/settings", M{"values": M{"publish_space_key": "DEMO", "publish_allow_updates": "true"}}, 200)
	// Parent selection belongs to the workflow node, not to the source wizard.
	call(t, s, "POST", publicationEndpoint+"/configure:complete", M{}, 200)
	catalog := call(t, s, "GET", "/api/v1/admin/workflow-components", nil, 200).(map[string]any)
	found := false
	for _, raw := range catalog["items"].([]any) {
		item := raw.(map[string]any)
		if item["id"] == str(publication, "id")+":publish_page" {
			found = true
			if !strings.Contains(str(item, "icon"), "component=publish_page") || !workflowValidateSchema(obj(item, "parameters_schema"), M{"parent_page_id": "42"}) {
				t.Fatal("editor component declaration missing", item)
			}
		}
	}
	if !found {
		t.Fatal("publication component missing from editor catalogue")
	}

}

func TestJiraPluginPackageMatchesServerContract(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "jira.secretary-plugin")
	command := exec.Command("python3", "../../../plugins/jira/build_plugin.py", "--output", archive)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build Jira plugin: %v: %s", err, output)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := inspectPluginPackage(data)
	if err != nil {
		t.Fatalf("Jira package is invalid: %v", err)
	}
	if len(manifest.SourceCapabilities) != 2 || manifest.SourceCapabilities[0].ID != "cloud" ||
		manifest.SourceCapabilities[1].ID != "data_center" ||
		len(manifest.SourceCapabilities[0].ResourceRules) != 1 ||
		len(manifest.SourceCapabilities[1].AuthFlows) != 0 {
		t.Fatal("Jira package must use manual credentials")
	}
}

func TestGitLabPluginPackageMatchesServerContract(t *testing.T) {
	archive := filepath.Join(t.TempDir(), "gitlab.secretary-plugin")
	command := exec.Command("python3", "../../../plugins/gitlab/build_plugin.py", "--output", archive)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("build GitLab plugin: %v: %s", err, output)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := inspectPluginPackage(data)
	if err != nil {
		t.Fatalf("GitLab package is invalid: %v", err)
	}
	if manifest.Icon != "assets/icon.png" || len(manifest.SourceCapabilities) != 1 ||
		manifest.SourceCapabilities[0].ID != "assignments" ||
		!manifest.SourceCapabilities[0].DeleteImportedDataOnDelete ||
		!slices.Contains(manifest.SourceCapabilities[0].Permissions, pluginLLMAnalyze) ||
		!slices.Contains(manifest.SourceCapabilities[0].Permissions, pluginDocumentExtract) {
		t.Fatal("GitLab source contract is incomplete")
	}
}

func TestMTSLinkPluginMigratesSourceAndKeepsMeetingIdentity(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "sample_meetings", "label": "Sample meetings",
		"source_type": "mts_link", "settings": M{"base_url": "https://gw.mts-link.ru"},
		"credential": "sample-access"}, 201)
	now := time.Now().UTC().Truncate(time.Second)
	_, err := s.job(context.Background(), func(q *request) bool {
		event := q.createEvent(M{"source_id": "sample_meetings", "source_type": "mts_link",
			"external_id": "transcript:100", "event_type": "meeting_transcript", "direction": "INCOMING",
			"thread_external_id": "mts-link:200", "subject": "Sample meeting", "body": "Sample discussion",
			"occurred_at": now, "content_hash": "sample-hash"})
		q.insert("meeting_results", M{"source_id": "sample_meetings", "source_event_id": event["id"],
			"transcript_id": "100", "event_session_id": "200", "origin_type": "mts_transcript",
			"title": "Sample meeting", "starts_at": now.Add(-time.Hour), "ends_at": now,
			"mts_link_keys": []string{"id:200"}, "transcript_status": "ready"})
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	packagePath := filepath.Join(t.TempDir(), "mts_link.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/mts_link/build_plugin.py", "--output", packagePath).CombinedOutput(); err != nil {
		t.Fatalf("build MTS Link plugin: %v: %s", err, output)
	}
	packageBytes, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	uploadSourcePluginPackage(t, s, packageBytes, 201)
	var sourceType, pluginID, encrypted string
	if err := s.Pool.QueryRow(context.Background(), `SELECT s.source_type,p.id,p.secret_encrypted
		FROM communication_sources s JOIN plugin_installations p ON p.source_id=s.id
		WHERE s.id='sample_meetings'`).Scan(&sourceType, &pluginID, &encrypted); err != nil {
		t.Fatal(err)
	}
	if sourceType != "plugin" {
		t.Fatalf("source not migrated: %s", sourceType)
	}
	settings, err := os.ReadFile(s.pluginSettingsPath(pluginID))
	if err != nil || !bytes.Contains(settings, []byte("sample-access")) {
		t.Fatal("MTS Link credentials were not migrated to plugin settings")
	}
	secret, err := s.Config.Decrypt(encrypted)
	if err != nil {
		t.Fatal(err)
	}
	channelID := "11111111-1111-4111-8111-111111111111"
	_, err = s.Pool.Exec(context.Background(), `INSERT INTO plugin_context_entries(plugin_id,key,value_cipher) VALUES
		($1,'mts_channel_catalog_count',$2),($1,'mts_channel_catalog_0',$3)`, pluginID,
		must(s.Config.Encrypt("1")), must(s.Config.Encrypt(string(must(json.Marshal([]M{{"id": channelID, "name": "Sample channel"}}))))))
	if err != nil {
		t.Fatal(err)
	}
	catalog := call(t, s, "GET", "/api/v1/admin/mts-link/plugins/"+pluginID+"/channel-catalog", nil, 200).(map[string]any)
	if len(catalog["items"].([]any)) != 1 {
		t.Fatal("channel catalog is unavailable", catalog)
	}
	call(t, s, "POST", "/api/v1/admin/plugin-auth/"+pluginID+"/exchange",
		M{"ticket": "invalid-ticket", "auth_code": "fictional-code"}, 409)
	transcript := func(id string) M {
		return M{"transcript_id": id, "event_session_id": "200", "event_id": "300",
			"title": "Sample meeting", "body": "Sample discussion", "starts_at": now.Add(-time.Hour).Format(time.RFC3339),
			"ends_at": now.Format(time.RFC3339), "occurred_at": now.Format(time.RFC3339)}
	}
	result := signedPluginPathCall(t, s, pluginID, secret, "mts_meeting_nonce_0001", "meetings:batch",
		M{"transcripts": []M{transcript("100")}}, 200)
	if result["unchanged"] != float64(1) || result["created"] != float64(0) {
		t.Fatal("existing meeting was duplicated", result)
	}
	var keys []byte
	if err := s.Pool.QueryRow(context.Background(), "SELECT mts_link_keys FROM meeting_results WHERE source_id='sample_meetings' AND transcript_id='100'").Scan(&keys); err != nil || !bytes.Contains(keys, []byte("id:300")) {
		t.Fatal("replayed meeting was not enriched with occurrence ID", err)
	}
	result = signedPluginPathCall(t, s, pluginID, secret, "mts_meeting_nonce_0002", "meetings:batch",
		M{"transcripts": []M{transcript("101")}}, 200)
	if result["created"] != float64(1) {
		t.Fatal("new meeting was not imported", result)
	}
	var count int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM meeting_results WHERE source_id='sample_meetings'").Scan(&count); err != nil || count != 2 {
		t.Fatalf("meeting identity changed: count=%d error=%v", count, err)
	}
	if _, err := s.Pool.Exec(context.Background(), `UPDATE plugin_installations SET enabled=false,configuration_completed_at=NULL WHERE id=$1`, pluginID); err != nil {
		t.Fatal(err)
	}
	widgets := call(t, s, "GET", "/api/v1/admin/configuration-widgets", nil, 200).(map[string]any)
	state := widgets["widgets"].(map[string]any)["source:sample_meetings"].(map[string]any)
	if state["verified"] != false {
		t.Fatal("an incomplete migrated plugin must remain in the setup wizard")
	}
	if _, err := s.Pool.Exec(context.Background(), `UPDATE plugin_installations SET enabled=true,configuration_completed_at=now() WHERE id=$1`, pluginID); err != nil {
		t.Fatal(err)
	}
	widgets = call(t, s, "GET", "/api/v1/admin/configuration-widgets", nil, 200).(map[string]any)
	state = widgets["widgets"].(map[string]any)["source:sample_meetings"].(map[string]any)
	if state["configured"] != true || state["verified"] != true {
		t.Fatal("completed plugin setup should not wait for a background synchronization")
	}
}

func TestConfluencePATResolvesForEachSourceAddress(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	archive := filepath.Join(t.TempDir(), "confluence.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/confluence/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
		t.Fatalf("build Confluence plugin: %v: %s", err, output)
	}
	data, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	packageRequest := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(data))
	packageRequest.Header.Set("Content-Type", "application/octet-stream")
	packageRequest.Header.Set("X-Plugin-Filename", "confluence.secretary-plugin")
	response := httptest.NewRecorder()
	s.ServeHTTP(response, packageRequest)
	if response.Code != 201 {
		t.Fatalf("install package: %d %s", response.Code, response.Body.String())
	}
	created := call(t, s, "POST", "/api/v1/admin/plugins/confluence_resources/sources", M{
		"capability_id": "pages", "label": "Sample wiki",
	}, 201).(map[string]any)
	id := str(created, "id")
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{
		"values": M{"base_url": "https://wiki.example.test/confluence", "auth_type": "pat"},
	}, 200)
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/enable", M{}, 409)
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 422)
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{"values": M{
		"personal_token": "fictional-token"}}, 200)
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 200)
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{"values": M{"base_url": "https://other.example.test"}}, 409)
	if _, err := s.job(context.Background(), func(q *request) bool {
		refs := extractResourceReferences("https://wiki.example.test/confluence/pages/viewpage.action?pageId=42 https://other.example.test/confluence/pages/viewpage.action?pageId=42", q.activeResourceRules())
		if len(refs) != 1 || refs[0].Rule.PluginID != id {
			t.Fatal("Confluence pattern not scoped to source", refs)
		}
		return false
	}); err != nil {
		t.Fatal(err)
	}
	listed := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	for _, raw := range listed {
		item := M(raw.(map[string]any))
		if str(item, "id") != id {
			continue
		}
		if flows, ok := item["auth_flows"].([]any); ok && len(flows) != 0 {
			t.Fatal("SSO flow remains available", flows)
		}
		call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:start", M{}, 200)
		call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{"values": M{"base_url": "https://other.example.test/wiki", "auth_type": "pat"}}, 200)
		saved := map[string]string{}
		blob, readErr := os.ReadFile(s.pluginSettingsPath(id))
		if readErr != nil || json.Unmarshal(blob, &saved) != nil || saved["personal_token"] != "" {
			t.Fatal("old credentials survived reconfiguration", readErr)
		}
		call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 422)
		call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{"values": M{"personal_token": "example-pat"}}, 200)
		call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 200)
		return
	}
	t.Fatal("Confluence source is absent")
}

func TestPluginConversationSignatureScopeAndReplay(t *testing.T) {
	s := testServer(t)
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "chat_source", "label": "Test chat", "permissions": []string{"conversations.write"},
	}, 201).(map[string]any)
	secret := str(created, "secret")
	if len(secret) != 64 || created["source_id"] != "plugin_chat_source" {
		t.Fatal(created)
	}
	message := M{"external_id": "message-1", "thread_external_id": "thread-1", "body": "Review the neutral report",
		"subject": "Project discussion", "author": "colleague@example.test", "occurred_at": "2026-10-01T10:00:00Z"}
	body := M{"messages": []M{message}}
	if got := signedPluginCall(t, s, "chat_source", secret, "nonce_000000000001", body, 202); got["created"] != float64(1) {
		t.Fatal(got)
	}
	signedPluginCall(t, s, "chat_source", secret, "nonce_000000000001", body, 409)
	if got := signedPluginCall(t, s, "chat_source", secret, "nonce_000000000002", body, 202); got["unchanged"] != float64(1) {
		t.Fatal(got)
	}
	signedPluginCall(t, s, "chat_source", "wrong-secret", "nonce_000000000003", body, 401)
	signedPluginCall(t, s, "chat_source", secret, "nonce_000000000009", M{"messages": []M{{
		"source_id": "plugin_auth_only", "external_id": "message-2", "thread_external_id": "thread-1",
		"body": "Spoofed source", "occurred_at": "2026-10-01T10:00:00Z",
	}}}, 422)
	threads := call(t, s, "GET", "/api/v1/threads", nil, 200).(map[string]any)["items"].([]any)
	if len(threads) != 1 || threads[0].(map[string]any)["source_id"] != created["source_id"] {
		t.Fatal(threads)
	}
	other := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "auth_only", "label": "Authentication only", "permissions": []string{"auth.interactive"},
	}, 201).(map[string]any)
	signedPluginCall(t, s, "auth_only", str(other, "secret"), "nonce_000000000004", body, 403)
	signedPluginCall(t, s, "chat_source", str(other, "secret"), "nonce_000000000005", body, 401)
	rotated := call(t, s, "POST", "/api/v1/admin/plugins/chat_source/rotate-key", M{}, 200).(map[string]any)
	signedPluginCall(t, s, "chat_source", secret, "nonce_000000000006", body, 401)
	signedPluginCall(t, s, "chat_source", str(rotated, "secret"), "nonce_000000000007", body, 202)
	call(t, s, "POST", "/api/v1/admin/plugins/chat_source/disable", M{}, 200)
	signedPluginCall(t, s, "chat_source", str(rotated, "secret"), "nonce_000000000008", body, 403)
	call(t, s, "POST", "/api/v1/admin/plugins/chat_source/enable", M{}, 200)
	signedPluginCall(t, s, "chat_source", str(rotated, "secret"), "nonce_000000000010", body, 202)
}

func TestPluginOpenAPIIsSeparate(t *testing.T) {
	var main, plugin map[string]any
	if err := json.Unmarshal(contracts.OpenAPI, &main); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(contracts.PluginOpenAPI, &plugin); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/plugins/{plugin}/conversations:batch"
	if main["paths"].(map[string]any)[path] != nil || plugin["paths"].(map[string]any)[path] == nil {
		t.Fatal("plugin paths must live only in the plugin contract")
	}
}

func TestPluginPackageUploadAndDelete(t *testing.T) {
	s := testServer(t)
	packageBytes := testPluginPackage(t, "")
	request := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(packageBytes))
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("X-Plugin-Filename", "sample.secretary-plugin")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, request)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var created M
	if err := json.Unmarshal(w.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created["package_version"] != "1.0.0" || len(str(created, "secret")) != 64 {
		t.Fatal(created)
	}
	if created["enabled"] != false {
		t.Fatal("new packages must require explicit activation", created)
	}
	plugins := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if len(plugins) != 1 || plugins[0].(map[string]any)["secret"] != nil {
		t.Fatal(plugins)
	}
	signedPluginCall(t, s, "sample_chat", str(created, "secret"), "package_nonce_00000", M{"messages": []M{{
		"external_id": "sample-1", "thread_external_id": "sample-thread", "body": "A neutral project update",
		"subject": "Project update", "occurred_at": "2026-10-01T10:00:00Z",
	}}}, 403)
	call(t, s, "POST", "/api/v1/admin/plugins/sample_chat/enable", M{}, 200)
	signedPluginCall(t, s, "sample_chat", str(created, "secret"), "package_nonce_00001", M{"messages": []M{{
		"external_id": "sample-1", "thread_external_id": "sample-thread", "body": "A neutral project update",
		"subject": "Project update", "occurred_at": "2026-10-01T10:00:00Z",
	}}}, 202)
	newPackage := testPluginPackageVersion(t, "", "1.1.0")
	updated := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(newPackage))
	updated.Header.Set("Content-Type", "application/octet-stream")
	updated.Header.Set("X-Plugin-Filename", "sample.secretary-plugin")
	updateResult := httptest.NewRecorder()
	s.ServeHTTP(updateResult, updated)
	if updateResult.Code != 200 {
		t.Fatal("plugin update failed", updateResult.Code, updateResult.Body.String())
	}
	var update M
	if err := json.Unmarshal(updateResult.Body.Bytes(), &update); err != nil {
		t.Fatal(err)
	}
	if update["source_id"] != created["source_id"] || update["enabled"] != true ||
		update["package_version"] != "1.1.0" {
		t.Fatal("compatible update lost source identity or deactivated the plugin", update)
	}
	if got := signedPluginCall(t, s, "sample_chat", str(created, "secret"), "package_nonce_00003", M{"messages": []M{{
		"external_id": "sample-1", "thread_external_id": "sample-thread", "body": "A neutral project update",
		"subject": "Project update", "occurred_at": "2026-10-01T10:00:00Z",
	}}}, 202); got["unchanged"] != float64(1) {
		t.Fatal("plugin update duplicated an imported message", got)
	}
	call(t, s, "DELETE", "/api/v1/admin/plugins/sample_chat", nil, 204)
	plugins = call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if len(plugins) != 0 {
		t.Fatal(plugins)
	}
	if sources := call(t, s, "GET", "/api/v1/admin/sources", nil, 200).([]any); len(sources) != 0 {
		t.Fatal("removed plugin left a visible source", sources)
	}
	signedPluginCall(t, s, "sample_chat", str(created, "secret"), "package_nonce_00002", M{"messages": []any{}}, 404)
	threads := call(t, s, "GET", "/api/v1/threads", nil, 200).(map[string]any)["items"].([]any)
	if len(threads) != 1 {
		t.Fatal("deleting a plugin removed imported conversations", threads)
	}
	reinstalled := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(packageBytes))
	reinstalled.Header.Set("Content-Type", "application/octet-stream")
	reinstalled.Header.Set("X-Plugin-Filename", "sample.secretary-plugin")
	reinstalledResult := httptest.NewRecorder()
	s.ServeHTTP(reinstalledResult, reinstalled)
	if reinstalledResult.Code != 201 {
		t.Fatal("reinstall failed", reinstalledResult.Code, reinstalledResult.Body.String())
	}
	threads = call(t, s, "GET", "/api/v1/threads", nil, 200).(map[string]any)["items"].([]any)
	if len(threads) != 1 {
		t.Fatal("reinstall lost imported conversations", threads)
	}
	if _, _, err := inspectPluginPackage(testPluginPackage(t, "bad-checksum")); err == nil {
		t.Fatal("bad checksum accepted")
	}
	if !nativePluginFile("node_modules/sample/addon.node", []byte("ordinary")) ||
		!nativePluginFile("assets/tool", []byte("\x7fELF")) ||
		!nativePluginFile("assets/tool", []byte("MZ")) {
		t.Fatal("native package content was accepted")
	}
}

func TestSourcePluginUpgradeKeepsCompatibleConnectionsActive(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	uploadSourcePluginPackage(t, s, testSourcePluginPackage(t, "1.0.0", nil), 201)
	created := call(t, s, "POST", "/api/v1/admin/plugins/sample_wiki/sources", M{
		"capability_id": "pages", "label": "Fictional wiki",
	}, 201).(map[string]any)
	id := str(created, "id")
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{
		"values": M{"url": "https://wiki.example.test"},
	}, 200)
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 200)
	updated := uploadSourcePluginPackage(t, s, testSourcePluginPackage(t, "1.1.0", nil), 200)
	if len(updated["reconfigure_ids"].([]any)) != 0 {
		t.Fatal("unchanged settings unexpectedly require reconfiguration", updated)
	}
	var enabled, complete bool
	if err := s.Pool.QueryRow(context.Background(), `SELECT enabled,configuration_completed_at IS NOT NULL
		FROM plugin_installations WHERE id=$1`, id).Scan(&enabled, &complete); err != nil || !enabled || !complete {
		t.Fatal("compatible source was deactivated", enabled, complete, err)
	}
	var active int
	if err := s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM plugin_resource_rules
		WHERE plugin_id=$1 AND active`, id).Scan(&active); err != nil || active != 1 {
		t.Fatal("resource rule stopped during compatible upgrade", active, err)
	}
	changed := testSourcePluginPackage(t, "1.2.0", func(manifest M) {
		capability := manifest["source_capabilities"].([]M)[0]
		capability["settings_fields"] = []M{{"id": "url", "label": "URL", "required": true},
			{"id": "space", "label": "Space", "required": true}}
		capability["configuration_steps"] = []M{{"id": "connection", "label": "Connection", "fields": []string{"url", "space"}}}
	})
	updated = uploadSourcePluginPackage(t, s, changed, 200)
	if ids := updated["reconfigure_ids"].([]any); len(ids) != 1 || ids[0] != id {
		t.Fatal("changed settings did not request wizard", updated)
	}
	if err := s.Pool.QueryRow(context.Background(), `SELECT enabled,configuration_completed_at IS NOT NULL
		FROM plugin_installations WHERE id=$1`, id).Scan(&enabled, &complete); err != nil || enabled || complete {
		t.Fatal("changed source remained active", enabled, complete, err)
	}
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 422)
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{
		"values": M{"space": "SAMPLE"},
	}, 200)
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 200)
}

func TestPluginSupervisorStartsAndStopsPackagedNode(t *testing.T) {
	node := os.Getenv("SECRETARY_PLUGIN_NODE")
	var err error
	if node == "" {
		node, err = exec.LookPath("node")
	}
	if err != nil {
		t.Skip("Node.js is not installed on the test host")
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	if err := os.MkdirAll(filepath.Join(s.Config.DataDir, "plugin-configs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.pluginSettingsPath("runnable_chat"), []byte(`{"ready":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(s)
	defer httpServer.Close()
	s.Config.Listen = strings.TrimPrefix(httpServer.URL, "http://")
	module := []byte(`import { createHash, createHmac, randomBytes } from 'node:crypto';
import { readFile } from 'node:fs/promises';
if (JSON.parse(await readFile(process.env.SECRETARY_PLUGIN_CONFIG_FILE, 'utf8')).ready !== true)
  throw Error('plugin configuration unavailable');
const id = process.env.SECRETARY_PLUGIN_ID;
const path = '/api/v1/plugins/' + id + '/conversations:batch';
const body = JSON.stringify({messages:[{external_id:'sample-1',thread_external_id:'sample-thread',
  body:'A neutral project update',subject:'Project update',occurred_at:'2026-10-01T10:00:00Z'}]});
const timestamp = String(Math.floor(Date.now()/1000));
const nonce = randomBytes(16).toString('hex');
const digest = createHash('sha256').update(body).digest('hex');
const signature = createHmac('sha256',process.env.SECRETARY_PLUGIN_SECRET)
  .update([timestamp,nonce,'POST',path,digest].join('\n')).digest('hex');
const response = await fetch(process.env.SECRETARY_PLUGIN_BASE_URL+path,{method:'POST',body,
  headers:{'X-Plugin-Timestamp':timestamp,'X-Plugin-Nonce':nonce,'X-Plugin-Signature':signature}});
if (response.status !== 202) throw Error('plugin API rejected the message');
setInterval(() => {}, 1000);
`)
	sum := sha256.Sum256(module)
	manifest := M{"id": "runnable_chat", "label": "Runnable chat", "version": "1.0.0", "api_version": "0.1.0",
		"permissions": []string{"conversations.write"}, "runtime": "nodejs", "entrypoint": "dist/index.mjs",
		"sha256": M{"dist/index.mjs": hex.EncodeToString(sum[:])}}
	var body bytes.Buffer
	archive := zip.NewWriter(&body)
	for name, data := range map[string][]byte{"manifest.json": must(json.Marshal(manifest)), "dist/index.mjs": module} {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		writer := must(archive.CreateHeader(header))
		_, _ = writer.Write(data)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(body.Bytes()))
	request.Header.Set("Content-Type", "application/octet-stream")
	request.Header.Set("X-Plugin-Filename", "runnable.secretary-plugin")
	response := httptest.NewRecorder()
	s.ServeHTTP(response, request)
	if response.Code != 201 {
		t.Fatal(response.Code, response.Body.String())
	}
	call(t, s, "POST", "/api/v1/admin/plugins/runnable_chat/enable", M{}, 200)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.supervisePlugins(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var state string
		if err := s.Pool.QueryRow(context.Background(), "SELECT runtime_state FROM plugin_installations WHERE id='runnable_chat'").Scan(&state); err != nil {
			t.Fatal(err)
		}
		if state == "RUNNING" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	var state string
	if err := s.Pool.QueryRow(context.Background(), "SELECT runtime_state FROM plugin_installations WHERE id='runnable_chat'").Scan(&state); err != nil || state != "RUNNING" {
		t.Fatalf("plugin did not start: %s, %v", state, err)
	}
	deadline = time.Now().Add(10 * time.Second)
	var imported int
	for time.Now().Before(deadline) {
		if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM communication_events WHERE source_id='plugin_runnable_chat'").Scan(&imported); err != nil {
			t.Fatal(err)
		}
		if imported == 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if imported != 1 {
		t.Fatal("plugin did not send its message through the signed API")
	}
	call(t, s, "POST", "/api/v1/admin/plugins/runnable_chat/disable", M{}, 200)
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		entries, _ := os.ReadDir(filepath.Join(s.Config.DataDir, "plugins"))
		if len(entries) == 0 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("disabled plugin process was not stopped and cleaned up")
}

func TestPluginExtractionRejectsChangedStoredPackage(t *testing.T) {
	raw := testPluginPackage(t, "")
	digest := sha256.Sum256(raw)
	root := filepath.Join(t.TempDir(), "plugins")
	if _, _, err := extractPluginPackage(root, "sample_chat", "sample_chat", strings.Repeat("0", 64), raw); err == nil {
		t.Fatal("changed stored package was accepted")
	}
	directory, manifest, err := extractPluginPackage(root, "sample_chat", "sample_chat", hex.EncodeToString(digest[:]), raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(directory) })
	if manifest.Entrypoint != "dist/index.mjs" {
		t.Fatal(manifest.Entrypoint)
	}
	if data, err := os.ReadFile(filepath.Join(directory, "dist", "index.mjs")); err != nil || !bytes.Contains(data, []byte("export default")) {
		t.Fatal("verified plugin entrypoint was not extracted", err)
	}
}

func TestPluginPackageCreatesIndependentSourceInstancesAndIcon(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	module := []byte("if (process.env.SECRETARY_PLUGIN_CAPABILITY_ID !== 'wiki' || process.env.SECRETARY_PLUGIN_PACKAGE_ID !== 'multi_wiki') throw Error('wrong capability'); setInterval(() => {}, 1000);\n")
	var icon bytes.Buffer
	bitmap := image.NewRGBA(image.Rect(0, 0, 32, 32))
	bitmap.Set(0, 0, color.RGBA{R: 20, G: 90, B: 150, A: 255})
	if err := png.Encode(&icon, bitmap); err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{"plugin.mjs": module, "icon.png": icon.Bytes()}
	checksums := M{}
	for name, data := range files {
		sum := sha256.Sum256(data)
		checksums[name] = hex.EncodeToString(sum[:])
	}
	manifest := M{"id": "multi_wiki", "label": "Sample wiki", "version": "1.0.0", "api_version": "0.1.0",
		"runtime": "nodejs", "entrypoint": "plugin.mjs", "icon": "icon.png", "sha256": checksums,
		"permissions": []string{pluginResourceRead},
		"source_capabilities": []M{{"id": "wiki", "label": "Wiki connection",
			"permissions":     []string{pluginResourceRead},
			"settings_fields": []M{{"id": "url", "label": "Address"}, {"id": "token", "label": "Token", "secret": true}},
			"resource_rules": []M{{"url_setting": "url", "pattern": `docs/[A-Za-z0-9]+`, "type": "document",
				"operations": []string{"availability", "get"}}}}},
	}
	files["manifest.json"] = must(json.Marshal(manifest))
	var body bytes.Buffer
	archive := zip.NewWriter(&body)
	for name, data := range files {
		header := &zip.FileHeader{Name: name, Method: zip.Deflate}
		header.SetMode(0600)
		if _, err := must(archive.CreateHeader(header)).Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	packageRequest := httptest.NewRequest("POST", "/api/v1/admin/plugins/packages", bytes.NewReader(body.Bytes()))
	packageRequest.Header.Set("Content-Type", "application/octet-stream")
	packageRequest.Header.Set("X-Plugin-Filename", "wiki.secretary-plugin")
	response := httptest.NewRecorder()
	s.ServeHTTP(response, packageRequest)
	if response.Code != 201 {
		t.Fatal(response.Code, response.Body.String())
	}
	iconResponse := httptest.NewRecorder()
	s.ServeHTTP(iconResponse, httptest.NewRequest("GET", "/api/v1/admin/plugin-icons/multi_wiki", nil))
	if iconResponse.Code != 200 || iconResponse.Header().Get("Content-Type") != "image/png" ||
		!bytes.Equal(iconResponse.Body.Bytes(), icon.Bytes()) {
		t.Fatal("plugin icon unavailable")
	}
	first := call(t, s, "POST", "/api/v1/admin/plugins/multi_wiki/sources", M{
		"capability_id": "wiki", "label": "Wiki A",
	}, 201).(map[string]any)
	second := call(t, s, "POST", "/api/v1/admin/plugins/multi_wiki/sources", M{
		"capability_id": "wiki", "label": "Wiki B",
	}, 201).(map[string]any)
	if first["id"] == second["id"] || first["source_id"] == second["source_id"] {
		t.Fatal("source instances not isolated")
	}
	for _, item := range []struct{ id, token, url string }{{first["id"].(string), "token-a", "https://a.example.test"}, {second["id"].(string), "token-b", "https://b.example.test"}} {
		call(t, s, "PUT", "/api/v1/admin/plugins/"+item.id+"/settings", M{"values": M{"url": item.url, "token": item.token}}, 200)
		call(t, s, "POST", "/api/v1/admin/plugins/"+item.id+"/enable", M{}, 200)
	}
	if _, err := s.job(context.Background(), func(q *request) bool {
		refs := extractResourceReferences("https://a.example.test/docs/1 https://b.example.test/docs/2 https://a.example.test.evil.test/docs/3", q.activeResourceRules())
		owners := map[string]string{}
		for _, ref := range refs {
			owners[ref.Reference] = ref.Rule.PluginID
		}
		if len(refs) != 2 || owners["https://a.example.test/docs/1"] != first["id"] ||
			owners["https://b.example.test/docs/2"] != second["id"] {
			t.Fatal("plugin patterns were not scoped to each source URL", refs)
		}
		return false
	}); err != nil {
		t.Fatal(err)
	}
	settingsA, err := os.ReadFile(s.pluginSettingsPath(first["id"].(string)))
	if err != nil || !bytes.Contains(settingsA, []byte("token-a")) || bytes.Contains(settingsA, []byte("token-b")) {
		t.Fatal("first settings leaked", err)
	}
	settingsB, err := os.ReadFile(s.pluginSettingsPath(second["id"].(string)))
	if err != nil || !bytes.Contains(settingsB, []byte("token-b")) || bytes.Contains(settingsB, []byte("token-a")) {
		t.Fatal("second settings leaked", err)
	}
	var keyA, keyB string
	if err := s.Pool.QueryRow(context.Background(), "SELECT secret_encrypted FROM plugin_installations WHERE id=$1", first["id"]).Scan(&keyA); err != nil {
		t.Fatal(err)
	}
	if err := s.Pool.QueryRow(context.Background(), "SELECT secret_encrypted FROM plugin_installations WHERE id=$1", second["id"]).Scan(&keyB); err != nil {
		t.Fatal(err)
	}
	if keyA == keyB {
		t.Fatal("plugin instances share signing identity")
	}
	listed := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if len(listed) != 3 {
		t.Fatal(listed)
	}
	call(t, s, "POST", "/api/v1/admin/plugins/"+first["id"].(string)+"/disable", M{}, 200)
	var active int
	if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM plugin_resource_rules WHERE active AND plugin_id=$1", second["id"]).Scan(&active); err != nil || active != 1 {
		t.Fatal("other source was disabled", err)
	}
	if node, err := exec.LookPath("node"); err == nil {
		t.Setenv("SECRETARY_PLUGIN_NODE", node)
		httpServer := httptest.NewServer(s)
		defer httpServer.Close()
		s.Config.Listen = strings.TrimPrefix(httpServer.URL, "http://")
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { s.supervisePlugins(ctx); close(done) }()
		defer func() { cancel(); <-done }()
		deadline := time.Now().Add(10 * time.Second)
		var running int
		for time.Now().Before(deadline) {
			if err := s.Pool.QueryRow(context.Background(), `SELECT count(*) FROM plugin_installations
				WHERE package_id='multi_wiki' AND runtime_state='RUNNING'`).Scan(&running); err != nil {
				t.Fatal(err)
			}
			if running == 1 {
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if running != 1 {
			t.Fatal("enabled source did not start separately")
		}
	}
	call(t, s, "DELETE", "/api/v1/admin/plugins/"+first["id"].(string), nil, 204)
	if listed := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any); len(listed) != 2 {
		t.Fatal("deleting one source removed another connection", listed)
	}
	if sources := call(t, s, "GET", "/api/v1/admin/sources", nil, 200).([]any); len(sources) != 1 {
		t.Fatal("deleted source is still visible", sources)
	}
	call(t, s, "DELETE", "/api/v1/admin/plugins/multi_wiki", nil, 204)
	if listed := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any); len(listed) != 0 {
		t.Fatal("plugin package left child instances", listed)
	}
	if sources := call(t, s, "GET", "/api/v1/admin/sources", nil, 200).([]any); len(sources) != 0 {
		t.Fatal("plugin package left visible sources", sources)
	}
	for _, id := range []string{first["id"].(string), second["id"].(string)} {
		if _, err := os.Stat(s.pluginSettingsPath(id)); !os.IsNotExist(err) {
			t.Fatal("removed source settings remain", id, err)
		}
	}
}
