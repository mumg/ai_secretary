package server

import (
	"archive/zip"
	"bytes"
	"context"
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

func installArtifactTestPlugin(t *testing.T, s *Server, name string) M {
	t.Helper()
	if _, err := os.Stat("../../../plugins/" + name + "/dist/plugin.cjs"); err != nil {
		t.Skip("Build the " + name + " plugin before its offline integration test")
	}
	archive := filepath.Join(t.TempDir(), name+".secretary-plugin")
	if output, err := exec.CommandContext(t.Context(), "python3", "../../../plugins/"+name+"/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
		t.Fatal("Package current plugin", name, err, string(output))
	}
	return uploadSourcePluginPackage(t, s, must(os.ReadFile(archive)), 201)
}

func waitArtifactTestRun(t *testing.T, s *Server, run string) M {
	t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); {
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
			t.Fatal("Artifact operation failed", string(failures))
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("Artifact operation timed out")
	return nil
}

func TestPlantUMLPreviewComposesWithAnotherPlugin(t *testing.T) {
	testDiagramPreviewComposition(t, "plantuml", "@startuml\nparticipant Client\nparticipant Service\nClient -> Service : Учебный запрос\nService --> Client : Ответ\n@enduml")
}

func TestMermaidPreviewComposesWithAnotherPlugin(t *testing.T) {
	testDiagramPreviewComposition(t, "mermaid", "flowchart LR\nA[Учебный запрос] --> B[Проверка] --> C[Ответ]")
}

func testDiagramPreviewComposition(t *testing.T, provider, source string) {
	t.Helper()
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	plant := installArtifactTestPlugin(t, s, provider)
	office := installArtifactTestPlugin(t, s, "office")
	endpoint := httptest.NewServer(s)
	t.Cleanup(endpoint.Close)
	s.Config.Listen = strings.TrimPrefix(endpoint.URL, "http://")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { s.supervisePlugins(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	turn := chatContextFixture(t, s, "", "Покажи учебную схему и используй её в итоговом файле.", false)
	saved := contextSave(t, s, turn, M{"title": "Учебная схема", "value": M{"source": source, "width": 800}})
	run := previewRun(t, s, turn, str(plant, "id")+":preview_"+provider, M{"context_id": saved["id"], "context_revision": 1, "width": 1000, "title": "Учебная схема"})
	waitArtifactTestRun(t, s, run)
	preview := previewGet(t, s, str(turn, "session_id"))
	page := workflowRecords(preview["pages"])[0]
	if !validUUID(str(page, "file_id")) || str(page, "download_url") == "" || page["media_type"] != "image/png" {
		t.Fatal("Raster result is not a reusable core-owned artifact", page)
	}
	var png []byte
	policyJob(t, s, func(q *request) {
		file := q.one("SELECT * FROM plugin_files WHERE id=$1", page["file_id"])
		png = q.pluginFileReadBytes(file)
		if !validPreviewPNG(png) || num(q.one("SELECT count(*) n FROM chat_session_files WHERE session_id=$1 AND file_id=$2", turn["session_id"], file["id"]), "n") != 1 {
			t.Fatal("Preview file is not retained by its chat")
		}
		q.exec("UPDATE plugin_files SET created_at=now()-interval '2 hours' WHERE id=$1", file["id"])
		q.cleanupPluginFiles()
		if q.one("SELECT deleted_at FROM plugin_files WHERE id=$1", file["id"])["deleted_at"] != nil {
			t.Fatal("Active chat lost its renderer output during cleanup")
		}
	})
	args := M{"slides": []M{{"id": "diagram", "notes": "", "blocks": []M{{"type": "image", "file_id": page["file_id"], "fit": "contain", "box": []any{.5, .5, 12, 6.5}}}}}}
	draft := waitArtifactTestRun(t, s, previewRun(t, s, turn, str(office, "id")+":create_presentation", args))
	resourceID := draft["resource_id"]
	inspection := previewRun(t, s, turn, str(office, "id")+":inspect_presentation_slide", M{"resource_id": resourceID, "slide_number": 1})
	if result := waitArtifactTestRun(t, s, inspection); !boolean(result, "ok") {
		t.Fatal("Diagram presentation did not pass inspection", result)
	}
	run = previewRun(t, s, turn, str(office, "id")+":save_presentation", M{"resource_id": resourceID, "draft_revision": 1, "filename": "diagram-composition.pptx"})
	file := waitArtifactTestRun(t, s, run)
	var deck []byte
	policyJob(t, s, func(q *request) {
		deck = q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", file["id"]))
	})
	reader := must(zip.NewReader(bytes.NewReader(deck), int64(len(deck))))
	found := false
	for _, item := range reader.File {
		if strings.HasPrefix(item.Name, "ppt/media/") && strings.HasSuffix(item.Name, ".png") {
			stream := must(item.Open())
			data := must(io.ReadAll(stream))
			check(stream.Close())
			found = found || bytes.Equal(data, png)
		}
	}
	if !found {
		t.Fatal("Another plugin did not receive the exact core-owned PNG")
	}
	if root := os.Getenv("GENERIC_ARTIFACT_DIR"); root != "" {
		check(os.MkdirAll(root, 0700))
		check(os.WriteFile(filepath.Join(root, provider+".png"), png, 0600))
		check(os.WriteFile(filepath.Join(root, provider+"-composition.pptx"), deck, 0600))
	}
	call(t, s, "DELETE", "/api/v1/chat/sessions/"+str(turn, "session_id"), nil, 204)
	policyJob(t, s, func(q *request) {
		q.cleanupPluginFiles()
		if q.one("SELECT deleted_at FROM plugin_files WHERE id=$1", page["file_id"])["deleted_at"] == nil {
			t.Fatal("Unreferenced diagram output survived chat deletion and cleanup")
		}
	})
}
