package server

import (
	"bytes"
	"testing"
)

func deliveryTestCatalog() []M {
	return append([]M{artifactPreviewComponent()}, artifactFallbackComponents()...)
}

func TestArtifactDeliveryPrefersTypedRenderPath(t *testing.T) {
	catalog := deliveryTestCatalog()
	for _, conversion := range []struct{ id, input, output, operation string }{{"to-svg", "application/vnd.jgraph.mxfile", "image/svg+xml", "transform"}, {"to-png", "image/svg+xml", "image/png", "render"}} {
		catalog = append(catalog, M{"id": conversion.id, "name": conversion.id, "artifact_io": M{"operation": conversion.operation, "input_kind": "file", "input_media_types": []string{conversion.input}, "output_kind": "file", "output_media_type": conversion.output}})
	}
	path := artifactDeliveryPath("application/vnd.jgraph.mxfile", false, catalog)
	if len(path) != 3 || path[2]["media_type"] != "image/png" || path[1]["input"] != "rendered" {
		t.Fatal("shorter download beat a compatible renderer chain", path)
	}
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

func TestArtifactDeliveryReadableAndDownloadFallbacks(t *testing.T) {
	for _, test := range []struct{ media, output string }{{"text/vnd.mermaid", "text/plain"}, {"text/x-plantuml", "text/plain"}, {"text/plain", "text/plain"}, {"application/vnd.jgraph.mxfile", artifactDownloadMedia}, {"application/pdf", artifactDownloadMedia}} {
		path := artifactDeliveryPath(test.media, false, deliveryTestCatalog())
		if len(path) != 1 || path[0]["media_type"] != test.output {
			t.Fatal("wrong fallback for declared format", test.media, path)
		}
	}
	catalog := append(deliveryTestCatalog(), M{"artifact_io": M{"output_kind": "file", "output_media_type": "application/x-readable-example", "output_readable": true, "output_language": "text"}})
	if path := artifactDeliveryPath("application/x-readable-example", false, catalog); len(path) != 1 || path[0]["media_type"] != "text/plain" {
		t.Fatal("plugin format declaration was ignored", path)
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
	plan := M{"final_media_type": source["media_type"], "steps": []M{{"kind": "tool", "operation": "show"}}}
	adjusted, problem := artifactPlanDelivery(plan, source, deliveryTestCatalog(), image)
	if problem != "" || workflowRecords(adjusted["steps"])[0]["input"] != "rendered" || workflowRecords(adjusted["steps"])[0]["media_type"] != "image/png" {
		t.Fatal("saved PNG was not reused", problem, adjusted)
	}
	image["source_ref"] = M{"id": source["id"], "revision": 1}
	adjusted, problem = artifactPlanDelivery(plan, source, deliveryTestCatalog(), image)
	if problem != "" || workflowRecords(adjusted["steps"])[0]["media_type"] != artifactDownloadMedia {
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

func TestArtifactDeliveryFallbackResumesOnlyUnfinishedPresentation(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Покажи сохранённую диаграмму", false)
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		file := q.saveToolFileMedia(M{}, M{"filename": "sample.drawio"}, []byte("<mxfile/>"), nil, true, "application/vnd.jgraph.mxfile")
		doc := q.artifactPublish(turn, "", 0, "Учебная диаграмма", "application/vnd.jgraph.mxfile", file, nil, nil, nil, nil)
		state := M{"phase": "execute", "cursor": 1, "document": doc, "plan": M{"final_media_type": doc["media_type"], "steps": []M{{"kind": "generate"}, {"kind": "tool", "operation": "render", "media_type": "image/png", "input": "document"}}}}
		if !q.artifactPipelineFallbackDelivery(turn, state) {
			t.Fatal("removed renderer did not trigger compatible fallback")
		}
		steps := workflowRecords(obj(state, "plan")["steps"])
		if len(steps) != 1 || steps[0]["operation"] != "show" || steps[0]["media_type"] != artifactDownloadMedia || obj(state, "document")["file_id"] != file["id"] {
			t.Fatal("fallback regenerated or replaced source", state)
		}
		if q.artifactPipelineFallbackDelivery(turn, state) {
			t.Fatal("same delivery was selected repeatedly")
		}
	})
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
	plan, problem := artifactPlanDelivery(M{"final_media_type": source["media_type"], "steps": []M{{"kind": "tool", "operation": "show"}}}, source, deliveryTestCatalog())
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
	if len(steps) != 3 || !boolean(steps[1], "creates_requested_file") || steps[2]["input"] != "document" {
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
