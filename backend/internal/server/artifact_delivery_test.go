package server

import (
	"bytes"
	"testing"
)

func deliveryTestCatalog() []M {
	return append([]M{artifactPreviewComponent()}, artifactFallbackComponents()...)
}

func TestArtifactDeliveryKeepsCompatiblePrimaryRenderAndSemanticQueries(t *testing.T) {
	media := "application/vnd.jgraph.mxfile"
	catalog := deliveryTestCatalog()
	catalog = append(catalog, M{"id": "renderer", "artifact_io": M{"operation": "render", "input_kind": "file", "input_media_types": []string{media}, "output_kind": "file", "output_media_type": "image/png"}}, M{"id": "direct-preview", "artifact_io": M{"operation": "show", "input_kind": "file", "input_media_types": []string{media}, "output_kind": "preview", "output_media_type": "image/png"}})
	source := M{"id": newID(), "file_id": newID(), "media_type": media}
	plan := M{"final_media_type": media, "steps": []M{
		{"kind": "tool", "operation": "render", "input": "document", "media_type": "image/png", "query": "Сохранить PNG заданной диаграммы"},
		{"kind": "tool", "operation": "show", "input": "rendered", "media_type": "image/png", "query": "Показать сохранённое изображение"},
	}}
	adjusted, problem := artifactPlanDelivery(plan, source, catalog)
	steps := workflowRecords(adjusted["steps"])
	if problem != "" || len(steps) != 2 || steps[0]["query"] != "Сохранить PNG заданной диаграммы" || steps[1]["input"] != "rendered" {
		t.Fatal("fallback replaced a working primary path", problem, adjusted)
	}
}

func TestArtifactDeliveryLeavesChoiceToPlanner(t *testing.T) {
	for _, media := range []string{"text/plain", "application/pdf"} {
		source := M{"media_type": media}
		plan := M{"final_media_type": media, "steps": []M{{"kind": "tool", "operation": "render", "media_type": "image/png"}}}
		before := hash(plan)
		if _, problem := artifactPlanDelivery(plan, source, deliveryTestCatalog()); problem == "" || hash(plan) != before {
			t.Fatal("unavailable renderer must return a diagnostic without substituting delivery", plan)
		}
	}
}

func TestArtifactDeliveryCannotSubstituteWorkingJSONForRequestedFile(t *testing.T) {
	plan := M{"final_media_type": "application/vnd.openxmlformats-officedocument.presentationml.presentation", "steps": []M{{"kind": "generate", "format": "json", "media_type": "application/json"}, {"kind": "tool", "operation": "show"}}}
	if _, problem := artifactPlanDelivery(plan, nil, deliveryTestCatalog()); problem == "" {
		t.Fatal("working JSON was offered as a requested presentation")
	}
}

func TestArtifactDeliveryRejectsDownloadAsFinalFileType(t *testing.T) {
	source := M{"id": newID(), "media_type": "application/vnd.jgraph.mxfile", "file_id": newID()}
	if _, problem := artifactPlanDelivery(M{"final_media_type": artifactDownloadMedia, "steps": []M{{"kind": "tool", "operation": "show", "media_type": artifactDownloadMedia}}}, source, deliveryTestCatalog()); problem == "" {
		t.Fatal("delivery MIME substituted for editable file")
	}
}

func TestArtifactDeliveryReusesCurrentRenderedArtifact(t *testing.T) {
	source := M{"id": newID(), "revision": 2, "media_type": "application/vnd.jgraph.mxfile"}
	image := M{"id": newID(), "file_id": newID(), "media_type": "image/png", "source_ref": pick(source, "id", "revision")}
	plan := M{"final_media_type": source["media_type"], "steps": []M{{"kind": "tool", "operation": "show", "input": "rendered", "media_type": "image/png"}}}
	adjusted, problem := artifactPlanDelivery(plan, source, deliveryTestCatalog(), image)
	if problem != "" || workflowRecords(adjusted["steps"])[0]["input"] != "rendered" || workflowRecords(adjusted["steps"])[0]["media_type"] != "image/png" {
		t.Fatal("saved PNG was not reused", problem, adjusted)
	}
	image["source_ref"] = M{"id": source["id"], "revision": 1}
	_, problem = artifactPlanDelivery(plan, source, deliveryTestCatalog(), image)
	if problem == "" {
		t.Fatal("stale PNG was reused", problem, adjusted)
	}
}

func TestCoreFallbackPresentationStoresScopedSource(t *testing.T) {
	for _, mode := range []string{"text", "download"} {
		t.Run(mode, func(t *testing.T) {
			s := testServer(t)
			turn := chatContextFixture(t, s, "", "Покажи учебный файл", false)
			other := chatContextFixture(t, s, "", "Другой учебный чат", false)
			data := []byte("flowchart LR\n A[<Учебный текст>] --> B[Результат]\n")
			var file M
			artifactTestJob(t, s, func(q *request) {
				q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
				file = q.saveToolFileMedia(M{}, M{"filename": "sample.mmd"}, data, nil, true, "text/vnd.mermaid")
				q.artifactPublish(turn, "", 0, "Учебный исходник", "text/vnd.mermaid", file, nil, nil, nil, nil)
			})
			tool := "core.files.download_link"
			if mode == "text" {
				tool = "core.files.text_preview"
			}
			run := previewRun(t, s, turn, tool, M{"file_id": file["id"]})
			var result M
			artifactTestJob(t, s, func(q *request) {
				r := q.one("SELECT state,output FROM wf_runs WHERE id=$1", run)
				if r["state"] != "COMPLETED" {
					t.Fatal("fallback execution failed", q.rows("SELECT error FROM wf_steps WHERE run_id=$1", run))
				}
				result = obj(obj(r, "output"), "context")
				result = obj(result, "tool_result")
				if result["format"] != mode || result["status"] != mode || len(workflowRecords(result["pages"])) != 0 || obj(result, "source_file")["id"] != file["id"] {
					t.Fatal("fallback claimed a raster or changed the source", result)
				}
			})
			checks := 0
			chatWorkflowModel(t, s, nil, nil, nil, nil, func(input M) any {
				checks++
				cards := workflowRecords(input["delivered_previews"])
				if len(cards) != 1 || cards[0]["status"] != mode || cards[0]["media_type"] == "image/png" {
					t.Error("completion check mislabeled fallback as raster", cards)
				}
				return M{"complete": true, "answer": "Файл предоставлен.", "basis": "Сохранена карточка результата.", "remaining": ""}
			})
			artifactTestJob(t, s, func(q *request) {
				q.chatDeliveryDecision(turn, M{}, M{"understanding": M{"goal": turn["query"]}}, nil)
				if checks != 1 {
					t.Fatal("missing delivery check", checks)
				}
			})
			restarted := New(s.Pool, s.Config, s.Version)
			list := M(call(t, restarted, "GET", "/api/v1/chat/sessions/"+str(turn, "session_id")+"/previews", nil, 200).(map[string]any))
			if items := workflowRecords(list["items"]); len(items) != 1 || items[0]["format"] != mode {
				t.Fatal("fallback disappeared from history", list)
			}
			if mode == "text" {
				text := M(call(t, restarted, "GET", str(result, "text_url"), nil, 200).(map[string]any))
				if text["text"] != string(data) {
					t.Fatal("text preview lost source bytes")
				}
				call(t, restarted, "GET", "/api/v1/chat/sessions/"+str(other, "session_id")+"/previews/"+str(result, "preview_id")+"/text", nil, 404)
			}
		})
	}
}

func TestCoreFallbackPresentationRejectsInvalidTextAndForeignFiles(t *testing.T) {
	for _, tc := range []struct {
		name, media string
		data        []byte
		foreign     bool
	}{
		{"opaque_xml", "application/vnd.jgraph.mxfile", []byte("<mxfile/>"), false},
		{"invalid_utf8", "text/plain", []byte{0xff, 0xfe}, false},
		{"null_byte", "text/plain", []byte{'a', 0, 'b'}, false},
		{"oversize", "text/plain", bytes.Repeat([]byte("x"), (2<<20)+1), false},
		{"foreign_file", "text/plain", []byte("Synthetic source"), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := testServer(t)
			owner := chatContextFixture(t, s, "", "Сохрани учебный исходник", false)
			caller := owner
			if tc.foreign {
				caller = chatContextFixture(t, s, "", "Другой учебный чат", false)
			}
			var file M
			artifactTestJob(t, s, func(q *request) {
				q.workflowRun = M{"object_type": "chat", "object_id": owner["id"]}
				file = q.saveToolFileMedia(M{}, M{"filename": "sample.txt"}, tc.data, nil, true, tc.media)
			})
			run := previewRun(t, s, caller, "core.files.text_preview", M{"file_id": file["id"]})
			artifactTestJob(t, s, func(q *request) {
				if q.one("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "FAILED" {
					t.Fatal("invalid or foreign source was accepted")
				}
				if len(q.rows("SELECT id FROM chat_previews WHERE session_id=$1", caller["session_id"])) != 0 {
					t.Fatal("failed presentation left a card")
				}
			})
		})
	}
}

func TestArtifactDeliveryKeepsPinnedReadabilityWithoutProducer(t *testing.T) {
	source := M{"id": newID(), "revision": 1, "file_id": newID(), "media_type": "application/x-readable-example", "validation": M{"format": M{"media_type": "application/x-readable-example", "readable": true, "language": "text"}}}
	plan, problem := artifactPlanDelivery(M{"final_media_type": source["media_type"], "steps": []M{{"kind": "tool", "operation": "show", "input": "document", "media_type": "text/plain"}}}, source, deliveryTestCatalog())
	if problem != "" || workflowRecords(plan["steps"])[0]["media_type"] != "text/plain" {
		t.Fatal("removed producer erased pinned declaration", problem, plan)
	}
}

func TestArtifactDeliveryPreservesRequestedRenderOutput(t *testing.T) {
	plan := M{"final_media_type": "image/png", "steps": []M{
		{"kind": "generate", "format": "text", "media_type": "text/vnd.mermaid"},
		{"kind": "tool", "operation": "render", "input": "document", "format": "text", "media_type": "image/png"},
		{"kind": "tool", "operation": "show", "input": "rendered", "format": "text", "media_type": "image/png"},
	}}
	adjusted, problem := artifactPlanDelivery(plan, nil, deliveryTestCatalog())
	if problem != "" {
		t.Fatal(problem)
	}
	steps := workflowRecords(adjusted["steps"])
	if len(steps) != 3 || !boolean(steps[1], "creates_requested_file") || steps[2]["input"] != "rendered" {
		t.Fatal("requested PNG was treated only as a derivative", adjusted)
	}
	if problem = artifactPipelineFlowProblem(adjusted, nil); problem != "" {
		t.Fatal(problem)
	}
}

func TestArtifactTypedTextContractIsOptionalAndValidated(t *testing.T) {
	input := toolObject(M{"source": M{"type": "string"}}, "source")
	io := &artifactIO{Operation: "show", InputKind: "text", InputMediaTypes: []string{"text/vnd.mermaid"}, InputParameter: "source", OutputKind: "preview", OutputMediaType: "image/png"}
	if !validArtifactIO(nil, input, false, "") || !validArtifactIO(io, input, false, "pages") {
		t.Fatal("compatible optional contract rejected")
	}
	io.OutputReadable = true
	if validArtifactIO(io, input, false, "pages") {
		t.Fatal("preview incorrectly declared readable file")
	}
	io.OutputReadable = false
	io.OutputMediaType = "text/plain"
	if validArtifactIO(io, input, false, "pages") {
		t.Fatal("raster transport declared a different output type")
	}
	io.OutputMediaType = "image/*"
	if validArtifactIO(io, input, false, "pages") {
		t.Fatal("wildcard output accepted")
	}
	io.OutputMediaType = "image/png"
	io.InputParameter = "missing"
	if validArtifactIO(io, input, false, "pages") {
		t.Fatal("unbound input accepted")
	}
}
