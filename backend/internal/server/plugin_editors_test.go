package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func editorTestZIP(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	for name, data := range files {
		h := &zip.FileHeader{Name: name, Method: zip.Deflate}
		h.SetMode(0600)
		w, err := z.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
func editorTestPackage(t *testing.T) []byte {
	t.Helper()
	raw := syntheticToolsPackage(t, "1.0.0", false)
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	files := map[string][]byte{}
	for _, f := range z.File {
		r, _ := f.Open()
		files[f.Name], err = io.ReadAll(r)
		r.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	assets := editorTestZIP(t, map[string][]byte{"editor.html": []byte("<p>Synthetic editor</p>"), "engine.js": []byte("window.SecretaryEditor={};")})
	files["dist/editor.zip"] = assets
	var m M
	if err = json.Unmarshal(files["manifest.json"], &m); err != nil {
		t.Fatal(err)
	}
	m["file_transport"] = "binary"
	m["permissions"] = []string{pluginWorkflowExecute}
	sum := sha256.Sum256(assets)
	obj(m, "sha256")["dist/editor.zip"] = hex.EncodeToString(sum[:])
	m["editors"] = []pluginEditor{{ID: "sample", Name: "Synthetic editor", Extensions: []string{".example"}, MediaType: "application/x-example", Assets: "dist/editor.zip", Entrypoint: "editor.html", Operations: []string{"validate", "preview"}}}
	files["manifest.json"], _ = json.Marshal(m)
	return editorTestZIP(t, files)
}
func TestEditorPackageIsFormatNeutralAndRejectsUnsafeResources(t *testing.T) {
	raw := editorTestPackage(t)
	m, digest, err := inspectPluginPackage(raw)
	if err != nil {
		t.Fatal(err)
	}
	data, err := packageEditorResources(raw, digest, m.Editors[0], "editor.html")
	if err != nil || !bytes.Contains(data, []byte("Synthetic")) {
		t.Fatal(err)
	}
	if _, err = packageEditorResources(raw, digest, m.Editors[0], "../manifest.json"); err == nil {
		t.Fatal("Traversal accepted")
	}
	for _, name := range []string{"../outside.js", "/absolute.js", "a/../escape.js", "a\\escape.js", "native.exe"} {
		if _, err = editorArchive(editorTestZIP(t, map[string][]byte{name: []byte("MZ\x00\x00")})); err == nil {
			t.Fatalf("Unsafe asset %s accepted", name)
		}
	}
	for _, ext := range []string{".exe", ".pptx", "../file"} {
		bad := rewritePluginManifest(t, raw, func(m M) { e := workflowRecords(m["editors"]); e[0]["extensions"] = []string{ext}; m["editors"] = e })
		if _, _, err = inspectPluginPackage(bad); err == nil {
			t.Fatalf("Unsafe extension %s accepted", ext)
		}
	}
}
func TestEditorRevisionsConflictCopyPreviewAndDisable(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node required")
	}
	t.Setenv("SECRETARY_EDITOR_RUNTIME", node)
	entry := filepath.Join(t.TempDir(), "worker.cjs")
	t.Setenv("SECRETARY_EDITOR_RUNTIME_ENTRY", entry)
	script := `let raw='';process.stdin.on('data',b=>raw+=b);process.stdin.on('end',()=>{const j=JSON.parse(raw);const result=j.operation==='preview'?{pages:[{key:'p',position:0,title:'Synthetic page',media_type:'image/png',data_base64:` + string(workflowJSON(base64.StdEncoding.EncodeToString(previewPNG("synthetic")))) + `}]}:{data_base64:j.arguments.data_base64};console.log('SECRETARY_EDITOR_RESULT:'+JSON.stringify({result}));});`
	if err = os.WriteFile(entry, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	p := uploadSourcePluginPackage(t, s, editorTestPackage(t), 201)
	turn := chatContextFixture(t, s, "", "Подготовь учебную схему", false)
	session := str(turn, "session_id")
	var original, artifact M
	policyJob(t, s, func(q *request) {
		plugin := q.pluginFileOwner(str(p, "id"))
		original = q.saveToolFile(plugin, M{"filename": "sample.example", "destination": "temporary"}, []byte("before"), nil, true)
		q.exec("INSERT INTO chat_session_files(session_id,file_id) VALUES($1,$2)", session, original["id"])
		artifact = q.artifactPublish(turn, "", 0, "Учебная схема", str(original, "media_type"), original, nil, nil, nil, nil)
		q.updateChatRequest(turn["id"], M{"status": "COMPLETED", "answer": "Схема сохранена."})
	})
	id := str(original, "id")
	formats := M(call(t, s, "GET", "/api/v1/files/formats", nil, 200).(map[string]any))
	if obj(formats, "extensions")[".example"] != "application/x-example" {
		t.Fatal(formats)
	}
	view := M(call(t, s, "GET", "/api/v1/files/"+id+"/editor", nil, 200).(map[string]any))
	body := M{"revision": 1, "package_digest": view["package_digest"], "data_base64": base64.StdEncoding.EncodeToString([]byte("after"))}
	saved := M(call(t, s, "POST", "/api/v1/files/"+id+"/editor", body, 200).(map[string]any))
	if num(obj(saved, "editor"), "revision") != 2 {
		t.Fatal(saved)
	}
	call(t, s, "POST", "/api/v1/files/"+id+"/editor", body, 409)
	next := chatContextFixture(t, s, session, "Покажи актуальную схему", false)
	other := chatContextFixture(t, s, "", "Покажи мою схему", false)
	policyJob(t, s, func(q *request) {
		snapshot := obj(q.one("SELECT versions FROM chat_artifact_snapshots WHERE request_id=$1", turn["id"]), "versions")
		files := workflowRecords(snapshot["files"])
		if len(files) != 1 || files[0]["file_id"] != original["id"] || num(files[0], "revision") != 1 {
			t.Fatal("Completion snapshot changed after editor save", snapshot)
		}
		artifactID := str(artifact, "id")
		if first, current := q.artifactRevision(next, artifactID, 1, false), q.artifactRevision(next, artifactID, 0, false); first["file_id"] != original["id"] || current["file_id"] != saved["id"] || num(current, "revision") != 2 {
			t.Fatal("Artifact revisions did not preserve both source files", first, current)
		}
		q.workflowRun = M{"object_type": "chat", "object_id": next["id"], "mode": "live"}
		packed, prompt, err := q.chatLLMInput(AnalysisRequest{Purpose: "chat_intent", Input: M{"user_request": next["query"]}}, M{}, 1024)
		if err != nil {
			t.Fatal(err)
		}
		changes := obj(obj(M{"input": packed}, "input"), "editor_changes")
		items := workflowRecords(changes["items"])
		if changes["snapshot_request_id"] != turn["id"] || len(items) != 1 || items[0]["previous_file_id"] != original["id"] || items[0]["current_file_id"] != saved["id"] || num(items[0], "user_saved_revision") != 2 || !strings.Contains(prompt, "editor_changes.items") {
			t.Fatal("Model did not receive the editor change", changes)
		}
		if q.chatEditorChanges(other) != nil {
			t.Fatal("Editor change leaked to another session")
		}
		q.chatRecordEditorContext(next["id"], obj(M{"input": packed}, "input"))
		q.updateChatRequest(next["id"], M{"status": "COMPLETED", "answer": "Актуальная схема найдена."})
	})
	later := chatContextFixture(t, s, session, "Опиши схему", false)
	policyJob(t, s, func(q *request) {
		if changes := q.chatEditorChanges(later); changes != nil {
			t.Fatal("An already captured edit was announced again", changes)
		}
	})
	current := M(call(t, s, "GET", "/api/v1/files/"+id+"/editor", nil, 200).(map[string]any))
	if str(obj(current, "file"), "id") != str(saved, "id") {
		t.Fatal("Old link did not resolve latest source")
	}
	call(t, s, "POST", "/api/v1/files/"+id+"/editor-preview", M{}, 409)
	previewRow := M{"id": newID(), "session_id": newID(), "context_ref": M{"file_id": id, "revision": 1}}
	policyJob(t, s, func(q *request) {
		page := q.previewPublic(previewRow)
		if !boolean(page, "preview_pending") || num(page, "display_revision") != 2 || len(workflowRecords(page["pages"])) != 0 {
			t.Fatal("old preview must not be displayed as current", page)
		}
		if str(obj(page, "source_file"), "id") != str(saved, "id") {
			t.Fatal("source link is stale", page)
		}
	})
	preview := M(call(t, s, "POST", "/api/v1/files/"+str(saved, "id")+"/editor-preview", M{}, 200).(map[string]any))
	if len(workflowRecords(preview["pages"])) != 1 {
		t.Fatal(preview)
	}
	policyJob(t, s, func(q *request) {
		page := q.previewPublic(previewRow)
		pages := workflowRecords(page["pages"])
		if boolean(page, "preview_pending") || len(pages) != 1 || str(pages[0], "image_url") != str(workflowRecords(preview["pages"])[0], "download_url") {
			t.Fatal("chat preview did not follow editor render", page)
		}
		if num(obj(page, "context_ref"), "revision") != 1 || num(page, "display_revision") != 2 {
			t.Fatal("historical source and display revision were mixed", page)
		}
	})
	body["save_copy"] = true
	copy := M(call(t, s, "POST", "/api/v1/files/"+id+"/editor", body, 200).(map[string]any))
	if obj(copy, "editor")["document_id"] == obj(saved, "editor")["document_id"] {
		t.Fatal("Copy changed original document")
	}
	url := str(view, "entry_url")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox allow-scripts") || strings.Contains(w.Header().Get("Content-Security-Policy"), "allow-same-origin") {
		t.Fatal("Editor isolation missing", w.Code, w.Header())
	}
	policySQL(t, s, "UPDATE plugin_installations SET enabled=false WHERE id=$1", p["id"])
	call(t, s, "GET", "/api/v1/files/"+id+"/editor", nil, 404)
	w = httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", url, nil))
	if w.Code != 404 {
		t.Fatal("Disabled resources remain accessible")
	}
	call(t, s, "GET", "/api/v1/files/"+id, nil, 200)
}

// The same host check accepts any externally built editor package. The test
// knows only declared editor/tool capabilities; its fixture is supplied by CI.
func TestEditorBuiltPackage(t *testing.T) {
	name := os.Getenv("TEST_EDITOR_PACKAGE")
	if name == "" {
		t.Skip("TEST_EDITOR_PACKAGE is optional")
	}
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	manifest, _, err := inspectPluginPackage(raw)
	if err != nil {
		t.Fatal("Built package rejected", err)
	}
	if len(manifest.Editors) == 0 {
		t.Fatal("No editor declared")
	}
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	plugin := uploadSourcePluginPackage(t, s, raw, 201)
	var args M
	if err = json.Unmarshal([]byte(os.Getenv("TEST_EDITOR_CREATE_ARGUMENTS")), &args); err != nil {
		t.Fatal(err)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	endpoint := httptest.NewServer(s)
	t.Cleanup(endpoint.Close)
	s.Config.Listen = strings.TrimPrefix(endpoint.URL, "http://")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.supervisePlugins(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	turn := chatContextFixture(t, s, "", "Create a synthetic editable artifact", false)
	run := previewRun(t, s, turn, str(plugin, "id")+":"+os.Getenv("TEST_EDITOR_CREATE_TOOL"), args)
	file := waitEditorTestRun(t, s, run)
	if !validUUID(str(file, "id")) || obj(file, "editor") == nil {
		t.Fatal("Missing editable artifact", file)
	}
	if value := os.Getenv("TEST_EDITOR_STEPS"); value != "" {
		var steps []M
		if err = json.Unmarshal([]byte(value), &steps); err != nil {
			t.Fatal(err)
		}
		for _, step := range steps {
			parameters := obj(step, "arguments")
			if parameters == nil {
				parameters = M{}
			}
			parameters["file_id"] = file["id"]
			result := waitEditorTestRun(t, s, previewRun(t, s, turn, str(plugin, "id")+":"+str(step, "tool"), parameters))
			if result["editor"] != nil {
				file = result
			}
			if result["preview_id"] != nil && str(obj(result, "source_file"), "id") != str(file, "id") {
				t.Fatal("Preview lost editable source reference", result)
			}
		}
	}
	view := M(call(t, s, "GET", "/api/v1/files/"+str(file, "id")+"/editor", nil, 200).(map[string]any))
	if str(view, "data_base64") == "" {
		t.Fatal("Missing source")
	}
	preview := M(call(t, s, "POST", "/api/v1/files/"+str(file, "id")+"/editor-preview", M{}, 200).(map[string]any))
	pages := workflowRecords(preview["pages"])
	if len(pages) == 0 {
		t.Fatal("No rendered pages")
	}
	office := installArtifactTestPlugin(t, s, "office")
	deck := waitEditorTestRun(t, s, previewRun(t, s, turn, str(office, "id")+":create_presentation", M{"filename": "editor-composition.pptx", "slides": []M{{"id": "sample", "blocks": []M{{"type": "image", "file_id": pages[0]["id"], "fit": "contain", "x": 0.5, "y": 0.5, "w": 12, "h": 6.5}}}}}))
	policyJob(t, s, func(q *request) {
		png := q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", pages[0]["id"]))
		bytesPPTX := q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", deck["id"]))
		archive, err := zip.NewReader(bytes.NewReader(bytesPPTX), int64(len(bytesPPTX)))
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, f := range archive.File {
			if strings.HasPrefix(f.Name, "ppt/media/") {
				r, _ := f.Open()
				b, _ := io.ReadAll(r)
				r.Close()
				found = found || bytes.Equal(b, png)
			}
		}
		if !found {
			t.Fatal("PNG not embedded in presentation")
		}
	})
}

func waitEditorTestRun(t *testing.T, s *Server, run string) M {
	t.Helper()
	for deadline := time.Now().Add(2 * time.Minute); time.Now().Before(deadline); {
		s.drainWorkflow(t.Context(), run)
		var state string
		var raw []byte
		check(s.Pool.QueryRow(t.Context(), "SELECT state,output FROM wf_runs WHERE id=$1", run).Scan(&state, &raw))
		if state == "COMPLETED" {
			var envelope M
			check(json.Unmarshal(raw, &envelope))
			return obj(obj(envelope, "context"), "tool_result")
		}
		if state == "FAILED" {
			var failures []byte
			check(s.Pool.QueryRow(t.Context(), "SELECT jsonb_agg(error) FROM wf_steps WHERE run_id=$1", run).Scan(&failures))
			t.Fatal("Editor workflow failed", string(failures))
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("Editor workflow timed out")
	return nil
}

func TestEditorRuntimeCancellationCleansOwnedWorkspace(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node required")
	}
	t.Setenv("SECRETARY_EDITOR_RUNTIME", node)
	marker := filepath.Join(t.TempDir(), "workspace.json")
	entry := filepath.Join(t.TempDir(), "waiting.cjs")
	t.Setenv("SECRETARY_EDITOR_RUNTIME_ENTRY", entry)
	script := `const fs=require('node:fs');let raw='';process.stdin.on('data',b=>raw+=b);process.stdin.on('end',()=>{const j=JSON.parse(raw);fs.mkdirSync(j.profile_directory);fs.writeFileSync(` + string(workflowJSON(marker)) + `,JSON.stringify(j));setInterval(()=>{},1000);});`
	if err = os.WriteFile(entry, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	raw := editorTestPackage(t)
	manifest, digest, err := inspectPluginPackage(raw)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, e := executePluginEditor(ctx, raw, digest, manifest.Editors[0], "validate", M{}); done <- e }()
	var job M
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		data, e := os.ReadFile(marker)
		if e == nil && json.Unmarshal(data, &job) == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if job == nil {
		cancel()
		t.Fatal("Worker did not start")
	}
	cancel()
	select {
	case err = <-done:
		if err == nil {
			t.Fatal("Cancelled job reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Cancelled renderer did not terminate")
	}
	if _, err = os.Stat(filepath.Dir(str(job, "root"))); !os.IsNotExist(err) {
		t.Fatal("Editor workspace/profile survived cancellation", err)
	}
}
