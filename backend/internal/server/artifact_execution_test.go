package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgconn"
	"testing"
	"time"
)

func artifactTestJob(t *testing.T, s *Server, fn func(*request)) {
	t.Helper()
	diagnostic := ""
	_, err := s.job(context.Background(), func(q *request) bool {
		defer func() {
			if p := recover(); p != nil {
				if e, ok := p.(*pgconn.PgError); ok {
					diagnostic = fmt.Sprintf("SQL %s: %s (table=%s column=%s position=%d)", e.Code, e.Message, e.TableName, e.ColumnName, e.Position)
				}
				panic(p)
			}
		}()
		fn(q)
		return true
	})
	if err != nil {
		if diagnostic != "" {
			t.Fatal(diagnostic)
		}
		var database *pgconn.PgError
		if errors.As(err, &database) {
			t.Fatalf("SQL %s: %s (table=%s column=%s position=%d)", database.Code, database.Message, database.TableName, database.ColumnName, database.Position)
		}
		t.Fatal(err)
	}
}

func TestArtifactRevisionHistoryAndSessionIsolation(t *testing.T) {
	s := testServer(t)
	first := chatContextFixture(t, s, "", "Создай учебный файл", false)
	other := chatContextFixture(t, s, "", "Другой независимый чат", false)
	var initial, updated M
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": first["id"]}
		file := q.saveToolFileMedia(M{}, M{"filename": "source.txt"}, []byte("first"), nil, true, "text/plain")
		initial = q.artifactPublish(first, "", 0, "Учебный документ", "text/plain", file, nil, nil, M{"status": "valid"}, nil)
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": first["id"]}
		file := q.saveToolFileMedia(M{}, M{"filename": "source.txt"}, []byte("second"), nil, true, "text/plain")
		updated = q.artifactPublish(first, str(initial, "id"), 1, "Учебный документ", "text/plain", file, nil, nil, M{"status": "valid"}, nil)
		if updated["id"] != initial["id"] || num(updated, "revision") != 2 {
			t.Fatal("lost logical identity", updated)
		}
		if q.artifactLoad(first, initial)["content"] != "first" || q.artifactLoad(first, updated)["content"] != "second" {
			t.Fatal("old revision overwritten")
		}
	})
	artifactTestJob(t, s, func(q *request) {
		defer func() {
			p := recover()
			e, ok := p.(apiError)
			if !ok || e.Status != 404 {
				t.Fatal("foreign artifact was not rejected", p)
			}
		}()
		q.artifactRevision(other, str(initial, "id"), 1, false)
	})
	artifactTestJob(t, s, func(q *request) {
		defer func() {
			p := recover()
			e, ok := p.(apiError)
			if !ok || e.Status != 409 {
				t.Fatal("stale update was not rejected", p)
			}
		}()
		q.artifactPublish(first, str(initial, "id"), 1, "Учебный документ", "text/plain", nil, nil, nil, nil, nil)
	})
}

func TestCoreFilePreviewShowsSavedBytes(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Покажи сохранённое изображение", false)
	data := previewPNG("neutral")
	var file M
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		file = q.saveToolFileMedia(M{}, M{"filename": "image.png"}, data, nil, true, "image/png")
	})
	run := previewRun(t, s, turn, "core.files.preview", M{"file_id": file["id"], "title": "Учебное изображение"})
	var result M
	artifactTestJob(t, s, func(q *request) {
		r := q.wfOne("SELECT state,output FROM wf_runs WHERE id=$1", run)
		if r["state"] != "COMPLETED" {
			t.Fatal("preview failed", q.wfRows("SELECT state,error FROM wf_steps WHERE run_id=$1", run))
		}
		result = obj(obj(r, "output"), "context")
		result = obj(result, "tool_result")
		if result["status"] != "rendered" {
			t.Fatal("not rendered", result)
		}
		page := q.one("SELECT f.* FROM chat_preview_pages p JOIN plugin_files f ON f.id=p.image_file_id WHERE p.preview_id=$1", result["preview_id"])
		if !bytes.Equal(q.pluginFileReadBytes(page), data) {
			t.Fatal("preview changed saved bytes")
		}
	})
}

func TestArtifactWorkingSnapshotSurvivesNormalization(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Подготовь учебный макет", false)
	var before, after M
	artifactTestJob(t, s, func(q *request) {
		id := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", id, turn["session_id"], "Учебный макет", workflowJSON(M{"text": "before", "h": 0.5}))
		working := q.chatContextRecord(id, str(turn, "session_id"), false)
		before = q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, working, nil, nil, nil)
		q.exec("UPDATE chat_context_items SET value=$2,revision=2 WHERE id=$1", id, workflowJSON(M{"text": "before", "h": 0.7}))
		working = q.chatContextRecord(id, str(turn, "session_id"), false)
		after = q.artifactPublish(turn, str(before, "id"), 1, "Учебный макет", "application/json", nil, working, nil, nil, nil)
		if num(obj(q.artifactLoad(turn, before), "value"), "h") != 0.5 || num(obj(q.artifactLoad(turn, after), "value"), "h") != 0.7 {
			t.Fatal("normalization overwrote a saved revision")
		}
	})
}

func TestArtifactPlanRequiresEditableFileBeforeCompletion(t *testing.T) {
	const pptx = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	plan := M{"final_media_type": pptx, "steps": []M{
		{"kind": "generate", "format": "json", "media_type": "application/json"},
		{"kind": "tool", "operation": "inspect", "input": "value", "media_type": "application/json"},
		{"kind": "tool", "operation": "show", "input": "value", "media_type": "image/png"},
	}}
	if artifactPipelineFlowProblem(plan, nil) == "" {
		t.Fatal("preview-only plan accepted as an editable presentation")
	}
	steps := workflowRecords(plan["steps"])
	plan["steps"] = []M{steps[0], steps[1], {"kind": "tool", "operation": "create", "input": "value", "media_type": pptx}, steps[2]}
	if problem := artifactPipelineFlowProblem(plan, nil); problem != "" {
		t.Fatal(problem)
	}
}

func TestArtifactFileToolBindingsRejectUnboundEditArguments(t *testing.T) {
	tool := M{"artifact_io": M{"input_kind": "file", "input_parameter": "file_id"}, "input_schema": M{"required": []string{"file_id"}}}
	if !artifactFileToolBindable(tool) {
		t.Fatal("host-bound file input rejected")
	}
	obj(tool, "input_schema")["required"] = []string{"file_id", "operations"}
	if artifactFileToolBindable(tool) {
		t.Fatal("tool needing model-authored operations advertised as host-bindable")
	}
}

func TestArtifactSearchDoesNotWaitForUnrelatedCatalog(t *testing.T) {
	calls := fakeRAGEmbed(t)
	s := testServer(t)
	artifactTestJob(t, s, func(q *request) {
		items := q.artifactPipelineCatalog()
		if len(items) == 0 || len(items) >= len(q.toolCatalog()) {
			t.Fatal("fixture does not separate artifact tools from other tools")
		}
		profile := must(ragCurrentProfile(q.ragContext()))
		_, missing := q.toolEmbeddingIndex(q.ragContext(), profile, items, 100)
		if missing != 0 {
			t.Fatal("artifact index incomplete")
		}
		result := q.searchCatalogWithin("Показать сохранённое изображение", 12, items, 4*time.Second, 2*time.Second)
		if result["mode"] != "hybrid" || calls.Load() != int64(len(items)+1) {
			t.Fatal("scoped semantic search waited for unrelated vectors", result["mode"], calls.Load())
		}
	})
}

func TestArtifactPlanRejectsUnsupportedEditAndInputMimeAsOutput(t *testing.T) {
	catalog := []M{{"artifact_io": M{"operation": "inspect", "input_kind": "file", "output_media_type": "application/json"}}}
	for _, step := range []M{{"kind": "tool", "operation": "inspect", "input": "document", "media_type": "application/xml"}, {"kind": "tool", "operation": "edit", "input": "document", "media_type": "application/xml"}} {
		if artifactPipelineCapabilityProblem(M{"steps": []M{step}}, catalog) == "" {
			t.Fatal("unexecutable plan accepted", step)
		}
	}
	if problem := artifactPipelineCapabilityProblem(M{"steps": []M{{"kind": "generate", "operation": "generate", "input": "document", "media_type": "application/xml"}, {"kind": "tool", "operation": "inspect", "input": "document", "media_type": "application/json"}}}, catalog); problem != "" {
		t.Fatal(problem)
	}
}
