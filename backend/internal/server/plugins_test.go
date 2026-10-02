package server

import (
	"archive/zip"
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"strconv"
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
	t.Helper()
	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/plugins/" + id + "/conversations:batch"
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
	plugins := call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any)["items"].([]any)
	if len(plugins) != 1 || plugins[0].(map[string]any)["secret"] != nil {
		t.Fatal(plugins)
	}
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
