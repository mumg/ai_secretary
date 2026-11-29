package server

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func fileTestPlugin(t *testing.T, s *Server, id string) (M, M) {
	t.Helper()
	tool := pluginTool{ID: "save", Name: "Synthetic file", Instructions: "Save a synthetic file", Version: 1, InputSchema: toolObject(M{}), OutputSchema: toolObject(M{}), SideEffects: true, Idempotent: true}
	p := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": id, "label": "Synthetic file provider", "permissions": []string{pluginWorkflowExecute, pluginFilesRead, pluginFilesWrite}}, 201).(map[string]any))
	policySQL(t, s, "UPDATE plugin_installations SET package_manifest=$1,package_sha256=$2 WHERE id=$3", workflowJSON(M{"tools": []pluginTool{tool}, "source_mode": "on_demand"}), strings.Repeat("a", 64), id)
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/enable", M{}, 200)
	g := workflowLinear([]string{"core.trigger", id + ":save", "core.finish"})
	run := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), run)
	step := obj(signedPluginPathCall(t, s, id, str(p, "secret"), "file_claim_"+strings.ReplaceAll(newID(), "-", ""), "workflow:component-claim", M{}, 200), "step")
	return p, step
}
func TestPluginFilesScopesLeasesAndIdempotency(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	p, step := fileTestPlugin(t, s, "synthetic_files")
	invoke := func(action string, body M, status int) M {
		t.Helper()
		b := workflowClone(body)
		b["step_id"], b["lease_token"] = step["id"], step["lease_token"]
		return signedPluginPathCall(t, s, str(p, "id"), str(p, "secret"), "file_nonce_"+strings.ReplaceAll(newID(), "-", ""), "files:"+action, b, status)
	}
	encoded := base64.StdEncoding.EncodeToString([]byte("Synthetic file bytes"))
	for _, filename := range []string{"../escape.docx", "sub/file.docx", "C:\\escape.docx", "CON.docx", "CON .docx", "control\t.docx", "bad.exe"} {
		invoke("write", M{"filename": filename, "data_base64": encoded}, 422)
	}
	project := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic project"}, 201).(map[string]any))
	body := M{"filename": "document.docx", "data_base64": encoded, "destination": "project", "project_id": project["id"]}
	invoke("write", body, 403)
	call(t, s, "PUT", "/api/v1/admin/plugin-files/synthetic_files/storage", M{"project_ids": []string{str(project, "id")}, "default_project_id": project["id"]}, 200)
	saved := invoke("write", body, 200)
	if saved["storage_kind"] != "project" || saved["project_id"] != project["id"] || saved["download_url"] == nil {
		t.Fatal(saved)
	}
	again := invoke("write", body, 200)
	if again["id"] != saved["id"] {
		t.Fatal("retry duplicated output")
	}
	if got := invoke("read", M{"file_id": saved["id"]}, 200); got["data_base64"] != encoded {
		t.Fatal("read changed bytes")
	}
	recorder := httptest.NewRecorder()
	s.ServeHTTP(recorder, httptest.NewRequest("GET", str(saved, "download_url"), nil))
	if recorder.Code != 200 || recorder.Body.String() != "Synthetic file bytes" || !strings.HasPrefix(recorder.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatal("download failed", recorder.Code, recorder.Body.String())
	}
	other, otherStep := fileTestPlugin(t, s, "synthetic_other")
	signedPluginPathCall(t, s, str(other, "id"), str(other, "secret"), "file_foreign_nonce_001", "files:read", M{"step_id": step["id"], "lease_token": step["lease_token"], "file_id": saved["id"]}, 409)
	signedPluginPathCall(t, s, str(other, "id"), str(other, "secret"), "file_foreign_nonce_002", "files:read", M{"step_id": otherStep["id"], "lease_token": otherStep["lease_token"], "file_id": saved["id"]}, 404)
	call(t, s, "PUT", "/api/v1/admin/plugin-files/synthetic_files/storage", M{"project_ids": []string{}}, 200)
	invoke("read", M{"file_id": saved["id"]}, 404)
	if len(workflowRecords(invoke("list", M{}, 200)["items"])) != 0 {
		t.Fatal("revoked project remained visible")
	}
	call(t, s, "PUT", "/api/v1/admin/plugin-files/synthetic_files/storage", M{"project_ids": []string{str(project, "id")}}, 200)
	call(t, s, "DELETE", "/api/v1/admin/plugin-files/synthetic_files/"+str(saved, "id"), nil, 200)
	invoke("write", body, 409)
	recorder = httptest.NewRecorder()
	s.ServeHTTP(recorder, httptest.NewRequest("GET", str(saved, "download_url"), nil))
	if recorder.Code != 404 {
		t.Fatal("deleted file remained downloadable")
	}
	upload := httptest.NewRequest("POST", "/api/v1/admin/plugin-files/synthetic_files?filename=uploaded.docx", strings.NewReader("Uploaded synthetic bytes"))
	upload.Header.Set("Content-Type", "application/octet-stream")
	recorder = httptest.NewRecorder()
	s.ServeHTTP(recorder, upload)
	if recorder.Code != 200 {
		t.Fatal("binary upload failed", recorder.Code, recorder.Body.String())
	}
	var uploaded M
	check(json.Unmarshal(recorder.Body.Bytes(), &uploaded))
	if uploaded["storage_kind"] != "temporary" {
		t.Fatal("temporary default ignored", uploaded)
	}
	policySQL(t, s, "UPDATE wf_steps SET lease_until=now()-interval '1 second' WHERE id=$1", step["id"])
	invoke("write", body, 409)
}

func TestOfficeBundledRuntimeThroughToolCatalog(t *testing.T) {
	if _, err := os.Stat("../../../plugins/office/dist/plugin.cjs"); os.IsNotExist(err) {
		t.Skip("Build the Office plugin before running its offline integration test")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	archive := filepath.Join(t.TempDir(), "office.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/office/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
		t.Fatal(err, string(output))
	}
	installed := uploadSourcePluginPackage(t, s, must(os.ReadFile(archive)), 201)
	for _, action := range []string{"list", "read", "write"} {
		ragReaderInvoke(t, s, installed, "files:"+action, M{}, 403)
	}
	icon := httptest.NewRecorder()
	s.ServeHTTP(icon, httptest.NewRequest("GET", "/api/v1/admin/plugin-icons/office", nil))
	if icon.Code != 200 || icon.Header().Get("Content-Type") != "image/png" {
		t.Fatal("Office icon unavailable", icon.Code)
	}
	id := "office"
	plugins := M(call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any))
	for _, p := range workflowRecords(plugins["items"]) {
		if p["id"] == id && (p["source_id"] != nil || p["kind"] != "tools" || !boolean(p, "enabled")) {
			t.Fatal("Tool plugin requires a source", p)
		}
	}
	catalog := M(call(t, s, "GET", "/api/v1/tools", nil, 200).(map[string]any))
	readers := 0
	available := map[string]M{}
	for _, tool := range workflowRecords(catalog["items"]) {
		if strings.HasPrefix(str(tool, "id"), id+":") {
			available[str(tool, "id")] = tool
			if reader := obj(tool, "file_reader"); len(reader) > 0 {
				readers++
				if reader["tool_id"] != id+":extract_text" || len(stringsArray(reader["extensions"])) != 3 || num(reader, "max_file_bytes") != 16<<20 {
					t.Fatal("Office file reader mismatch", reader)
				}
				for _, ext := range []string{".docx", ".xlsx", ".pptx"} {
					if !slices.Contains(stringsArray(reader["extensions"]), ext) || !slices.Contains(stringsArray(reader["mime_types"]), pluginFileTypes[ext]) {
						t.Fatal(reader)
					}
				}
			}
		}
	}
	if readers != 1 {
		t.Fatalf("Office file readers missing: %d", readers)
	}
	for _, name := range []string{"list_styles", "inspect_file", "read_document", "read_sheet", "read_presentation", "create_document", "create_sheet", "create_presentation", "extract_text", "extract_image", "preview_presentation"} {
		if available[id+":"+name] == nil {
			t.Fatalf("Office tool missing from LLM catalog: %s", name)
		}
	}
	preview := available[id+":preview_presentation"]
	if preview["preview_format"] != "pages" || preview["preview_export_tool"] != "save_presentation" {
		t.Fatal("Rendering capability missing from LLM catalog", preview)
	}
	httpServer := httptest.NewServer(s)
	defer httpServer.Close()
	s.Config.Listen = strings.TrimPrefix(httpServer.URL, "http://")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.supervisePlugins(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	turn := chatContextFixture(t, s, "", "Создай и прочитай учебные документы.", false)
	runTool := func(tool string, args M) M {
		t.Helper()
		g := workflowLinear([]string{"core.trigger", id + ":" + tool, "core.finish"})
		g.Nodes[1].Parameters = args
		for i := range g.Nodes {
			if tool := available[g.Nodes[i].Type]; tool != nil {
				g.Nodes[i].TypeVersion = int(num(tool, "version"))
			}
		}
		var run string
		policyJob(t, s, func(q *request) {
			q.workflowSeed()
			q.validateWorkflow(g)
			env := M{"date": time.Now().Format(time.RFC3339), "source": M{"kind": "synthetic"}, "sender": nil, "participants": []any{}, "title": "Synthetic Office request", "original": turn, "context": M{}}
			started := q.workflowStart(q.workflowDefinition("builtin.chat"), g, g.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
			run = str(started, "id")
		})
		s.drainWorkflow(ctx, run)
		deadline := time.Now().Add(25 * time.Second)
		for time.Now().Before(deadline) {
			s.drainWorkflow(ctx, run)
			var state string
			var output []byte
			check(s.Pool.QueryRow(ctx, "SELECT state,output FROM wf_runs WHERE id=$1", run).Scan(&state, &output))
			if state == "COMPLETED" {
				var envelope M
				check(json.Unmarshal(output, &envelope))
				return obj(obj(envelope, "context"), "tool_result")
			}
			if state == "FAILED" {
				var failures []byte
				check(s.Pool.QueryRow(ctx, "SELECT jsonb_agg(error) FROM wf_steps WHERE run_id=$1", run).Scan(&failures))
				t.Fatalf("Office tool %s failed: %s", tool, failures)
			}
			time.Sleep(100 * time.Millisecond)
		}
		var errors []byte
		check(s.Pool.QueryRow(ctx, "SELECT jsonb_agg(jsonb_build_object('state',state,'error',error)) FROM wf_steps WHERE run_id=$1", run).Scan(&errors))
		t.Fatalf("Office tool %s timed out: %s", tool, errors)
		return nil
	}
	ragRoot := t.TempDir()
	for _, sample := range []struct {
		tool   string
		format string
		args   M
	}{
		{"document", "docx", M{"filename": "synthetic.docx", "blocks": []M{{"type": "heading", "text": "Synthetic heading"}, {"type": "paragraph", "text": "Synthetic body"}}}},
		{"sheet", "xlsx", M{"filename": "synthetic.xlsx", "sheets": []M{{"name": "Sheet", "rows": []any{[]any{"Name", "Value"}, []any{"Alpha", 7}}}}}},
		{"presentation", "pptx", M{"slides": []M{{"title": "Synthetic title", "notes": "", "blocks": []M{{"type": "text", "text": "Synthetic body", "box": []any{1, 2, 5, 1}}}}}}},
	} {
		saved := runTool("create_"+sample.tool, sample.args)
		if sample.format == "pptx" {
			resource, revision := saved["resource_id"], saved["draft_revision"]
			if checked := runTool("inspect_presentation_slide", M{"resource_id": resource, "slide_number": 1}); !boolean(checked, "ok") {
				t.Fatal("PPTX draft did not pass inspection", checked)
			}
			saved = runTool("save_presentation", M{"resource_id": resource, "draft_revision": revision, "filename": "synthetic.pptx"})
			firstSave := saved
			slide := runTool("get_presentation_slide", M{"resource_id": resource, "slide_number": 1})
			updated := obj(slide, "slide")
			workflowRecords(updated["blocks"])[0]["text"] = "Synthetic corrected content"
			replacement := runTool("put_presentation_slide", M{"resource_id": resource, "slide_number": 1, "slide_revision": slide["slide_revision"], "slide": updated})
			checked := runTool("inspect_presentation_slide", M{"resource_id": resource, "slide_number": 1})
			if !boolean(checked, "ok") || num(replacement, "draft_revision") != num(checked, "draft_revision") || num(replacement, "draft_revision") <= num(firstSave, "draft_revision") {
				t.Fatal("Updated slide never reached an inspected revision", checked, replacement)
			}
			saved = runTool("save_presentation", M{"resource_id": resource, "draft_revision": checked["draft_revision"], "filename": "synthetic.pptx"})
			shown := runTool("preview_presentation", M{"resource_id": resource, "draft_revision": saved["draft_revision"]})
			if str(firstSave, "id") == str(saved, "id") || num(saved, "draft_revision") != num(shown, "draft_revision") || len(workflowRecords(shown["pages"])) != 1 {
				t.Fatal("Fresh export and preview did not use the same revised draft", saved, shown)
			}
		}
		if saved["storage_kind"] != "temporary" || str(saved, "download_url") == "" {
			t.Fatal("Office output not saved", saved)
		}
		read := runTool("read_"+sample.tool, M{"file_id": saved["id"]})
		if read["format"] != sample.format {
			t.Fatal("Office output not readable", read)
		}
		extracted := runTool("extract_text", M{"file_id": saved["id"]})
		if str(extracted, "text") == "" || boolean(extracted, "truncated") {
			t.Fatal("text extraction failed", extracted)
		}
		download := httptest.NewRecorder()
		s.ServeHTTP(download, httptest.NewRequest("GET", str(saved, "download_url"), nil))
		if download.Code != 200 {
			t.Fatal("cannot download RAG fixture")
		}
		check(os.WriteFile(filepath.Join(ragRoot, "synthetic."+sample.format), download.Body.Bytes(), 0600))
	}
	project := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic Office project"}, 201).(map[string]any))
	folder := M(call(t, s, "POST", "/api/v1/rag/folders", M{"label": "Synthetic Office folder", "root": ragRoot, "project_id": project["id"]}, 201).(map[string]any))
	call(t, s, "PUT", "/api/v1/admin/plugin-files/"+id+"/storage", M{"project_ids": []string{str(project, "id")}}, 409)
	if !s.processRAGFolder(ctx) {
		t.Fatal("RAG scan did not queue Office readers")
	}
	var jobs []M
	ragJob(t, s, func(q *request) {
		jobs = q.rows("SELECT * FROM rag_file_extractions WHERE folder_id=$1", folder["id"])
		if len(jobs) != 3 {
			t.Fatalf("expected three queued readers, got %d", len(jobs))
		}
	})
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		for _, job := range jobs {
			s.drainWorkflow(ctx, str(job, "run_id"))
		}
		for s.processRAGFileExtraction(ctx) {
		}
		var count int
		check(s.Pool.QueryRow(ctx, "SELECT count(*) FROM rag_documents WHERE folder_id=$1", folder["id"]).Scan(&count))
		if count == 3 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	ragJob(t, s, func(q *request) {
		docs := q.rows("SELECT * FROM rag_documents WHERE folder_id=$1", folder["id"])
		if len(docs) != 3 {
			t.Fatalf("RAG did not consume Office results: jobs=%v", q.rows("SELECT path,state,error FROM rag_file_extractions WHERE folder_id=$1", folder["id"]))
		}
		for _, doc := range docs {
			if obj(doc, "metadata")["extraction_tool"] != id+":extract_text" || str(doc, "content") == "" {
				t.Fatal("missing extraction provenance", doc)
			}
		}
		if num(q.one("SELECT count(*) AS n FROM rag_file_extractions WHERE payload IS NOT NULL"), "n") != 0 {
			t.Fatal("transient inputs retained")
		}
	})
	if !s.processRAGFolder(ctx) {
		t.Fatal("completion did not schedule reconciliation")
	}
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM wf_runs WHERE object_type='rag_file'"), "n") != 3 {
			t.Fatal("unchanged files were re-extracted")
		}
	})

	// The draft captures the bytes granted from the skill. Saving later uses
	// that private snapshot, so the model never has to repeat the asset IDs.
	png := must(base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+jQ1sAAAAASUVORK5CYII="))
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-office-style"), "assets/icon.png": png}), "", 201)
	var iconID string
	ragJob(t, s, func(q *request) {
		iconID = str(q.one("SELECT id FROM skill_files WHERE skill_id='synthetic-office-style' AND path='assets/icon.png'"), "id")
	})
	styledDraft := runTool("create_presentation", M{"slides": []M{{"title": "Synthetic style", "notes": "", "blocks": []M{{"type": "image", "file_id": iconID, "box": []any{1, 2, 1, 1}}}}}})
	resource := styledDraft["resource_id"]
	if checked := runTool("inspect_presentation_slide", M{"resource_id": resource, "slide_number": 1}); !boolean(checked, "ok") {
		t.Fatal("Styled draft failed inspection", checked)
	}
	styled := runTool("save_presentation", M{"resource_id": resource, "draft_revision": styledDraft["draft_revision"], "filename": "synthetic-styled.pptx"})
	styledRead := runTool("read_presentation", M{"file_id": styled["id"]})
	if len(workflowRecords(styledRead["images"])) != 1 {
		t.Fatal("Skill image did not reach Office presentation", styledRead)
	}

	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/disable", M{}, 200)
	for _, tool := range workflowRecords(M(call(t, s, "GET", "/api/v1/tools", nil, 200).(map[string]any))["items"]) {
		if strings.HasPrefix(str(tool, "id"), id+":") {
			t.Fatal("disabled Office tools still published")
		}
	}
}

func TestPluginFilesRollbackRemovesUncommittedOutput(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	p, _ := fileTestPlugin(t, s, "synthetic_rollback")
	s.route("POST /test-file-rollback", true, func(q *request) any {
		q.pluginFileSave(p, M{"filename": "rollback.docx"}, []byte("Synthetic bytes"), nil)
		fail(422, "Synthetic transaction rollback")
		return nil
	})
	call(t, s, "POST", "/test-file-rollback", M{}, 422)
	var count int
	check(s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM plugin_files").Scan(&count))
	if count != 0 {
		t.Fatal("rolled-back metadata survived")
	}
	check(filepath.WalkDir(filepath.Join(s.Config.DataDir, "plugin-files"), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !entry.IsDir() {
			t.Fatal("rolled-back file survived", entry.Name())
		}
		return nil
	}))
}

func TestPluginConnectorReadsOnlyExplicitForeignInput(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	owner, step := fileTestPlugin(t, s, "context_file_owner")
	encoded := base64.StdEncoding.EncodeToString([]byte("Synthetic shared document"))
	saved := signedPluginPathCall(t, s, str(owner, "id"), str(owner, "secret"), "explicit_file_save_nonce", "files:write", M{"step_id": step["id"], "lease_token": step["lease_token"], "filename": "sample.docx", "data_base64": encoded}, 200)
	reader, lease := fileTestPlugin(t, s, "context_file_reader")
	read := M{"step_id": lease["id"], "lease_token": lease["lease_token"], "file_id": saved["id"]}
	signedPluginPathCall(t, s, str(reader, "id"), str(reader, "secret"), "explicit_file_deny_nonce", "files:read", read, 404)
	policySQL(t, s, `UPDATE wf_steps SET operation=jsonb_set(operation::jsonb,'{parameters}', $2::jsonb) WHERE id=$1`, lease["id"], workflowJSON(M{"file_id": saved["id"]}))
	got := signedPluginPathCall(t, s, str(reader, "id"), str(reader, "secret"), "explicit_file_allow_nonce", "files:read", read, 200)
	if got["data_base64"] != encoded {
		t.Fatal("explicit input bytes changed", got)
	}
	policySQL(t, s, "UPDATE wf_steps SET lease_until=now()-interval '1 second' WHERE id=$1", lease["id"])
	signedPluginPathCall(t, s, str(reader, "id"), str(reader, "secret"), "explicit_file_stale_nonce", "files:read", read, 409)
}

func TestTemporaryFileDestinationIgnoresProjectHint(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		file := q.saveToolFile(M{}, M{"filename": "synthetic.md", "destination": "temporary", "project_id": newID()}, []byte("# Synthetic"), nil, true)
		if str(file, "storage_kind") != "temporary" || str(file, "project_id") != "" {
			t.Fatal("temporary output inherited a project", file)
		}
		row := q.one("SELECT storage_kind,project_id FROM plugin_files WHERE id=$1", file["id"])
		if str(row, "storage_kind") != "temporary" || row["project_id"] != nil {
			t.Fatal("project hint persisted", row)
		}
	})
}
