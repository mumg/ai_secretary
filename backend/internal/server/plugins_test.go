package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/contracts"
)

func testPluginPackage(t *testing.T, digest string) []byte {
	t.Helper()
	module := []byte("export default async function run() { return 'ready'; }\n")
	dependency := []byte("export const marker = 'sample';\n")
	if digest == "" {
		sum := sha256.Sum256(module)
		digest = hex.EncodeToString(sum[:])
	}
	dependencySum := sha256.Sum256(dependency)
	manifest := M{"id": "sample_chat", "label": "Sample chat", "version": "1.0.0", "api_version": "0.1.0",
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
		M{"status": "BUSY", "message": "Loading sample data"}, 200)
	var status string
	if err := s.Pool.QueryRow(context.Background(), "SELECT status FROM component_statuses WHERE id='plugin-task_source'").Scan(&status); err != nil || status != "BUSY" {
		t.Fatal("plugin status was not recorded", status, err)
	}
	signedPluginPathCall(t, s, "task_source", secret, "task_nonce_00000004", "conversations:batch", M{"messages": []any{}}, 403)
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
		manifest.AdoptSourceID != "mts-tabs-new-services-sales" ||
		len(manifest.AuthFlows) != 1 || manifest.AuthFlows[0].Capture.Kind != "local_storage_token" ||
		len(manifest.Permissions) != 2 || manifest.Permissions[0] != pluginTaskWrite ||
		manifest.Permissions[1] != "auth.interactive" {
		t.Fatal("built Tabs plugin package is invalid", err)
	}
	for _, field := range manifest.SettingsFields {
		if (field.ID == "cookie" || field.ID == "authorization") && !field.Hidden {
			t.Fatal("Tabs authorization must be hidden from the desktop form")
		}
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
	if len(items) != 1 || len(items[0].(map[string]any)["auth_flows"].([]any)) != 1 ||
		items[0].(map[string]any)["auth_configured"] != false {
		t.Fatal("registered authentication flow is missing", items)
	}
	call(t, s, "PUT", "/api/v1/admin/plugins/tabs_new_services/settings", M{
		"values": M{"cluster": "Sample cluster", "authorization": "Bearer fictional-test-token"},
	}, 200)
	items = call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if items[0].(map[string]any)["auth_configured"] != true ||
		strings.Contains(string(must(json.Marshal(items))), "fictional-test-token") {
		t.Fatal("auth state is missing or credentials leaked", items)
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
	call(t, s, "DELETE", "/api/v1/admin/plugins/sample_chat", nil, 204)
	plugins = call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if len(plugins) != 0 {
		t.Fatal(plugins)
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
	if _, _, err := extractPluginPackage(root, "sample_chat", strings.Repeat("0", 64), raw); err == nil {
		t.Fatal("changed stored package was accepted")
	}
	directory, manifest, err := extractPluginPackage(root, "sample_chat", hex.EncodeToString(digest[:]), raw)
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
