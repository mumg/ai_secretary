//go:build live_llm

package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLiveArtifactDeliveryFallbacks(t *testing.T) {
	// Resume at the presentation boundary: the source already exists. A real
	// LLM plans the remaining work, real semantic search selects the tool and the
	// ordinary workflow executes it. Source generation is tested separately.
	for _, scenario := range []struct{ name, plugin, filename, source, media, mode string }{
		{"drawio_download", "", "example.drawio", `<mxfile><diagram id="sample" name="Sample"><mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/><mxCell id="service" value="Service" vertex="1" parent="1"><mxGeometry x="100" y="100" width="160" height="80" as="geometry"/></mxCell></root></mxGraphModel></diagram></mxfile>`, "application/vnd.jgraph.mxfile", "download"},
		{"mermaid_text", "", "example.mmd", "flowchart LR\n Client --> Service\n Service --> Database\n", "text/vnd.mermaid", "text"},
		{"plantuml_text", "", "example.puml", "@startuml\nClient -> Service : Request\nService -> Database : Read\n@enduml\n", "text/x-plantuml", "text"},
		{"mermaid_render", "mermaid", "example.mmd", "flowchart LR\n Client --> Service\n Service --> Database\n", "text/vnd.mermaid", "rendered"},
		{"plantuml_render", "plantuml", "example.puml", "@startuml\nClient -> Service : Request\nService -> Database : Read\n@enduml\n", "text/x-plantuml", "rendered"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			var s *Server
			if scenario.plugin == "" {
				s = liveConnectionServer(t)
			} else {
				s = livePackageServer(t, scenario.plugin)
			}
			liveLLMWireTrace(t, s)
			for attempt := 1; attempt <= 3; attempt++ {
				t.Run(fmt.Sprint(attempt), func(t *testing.T) {
					row := chatContextFixture(t, s, "", "Покажи в чате уже сохранённый файл "+scenario.filename+". Используй существующий артефакт, содержание не изменяй и не создавай заново.", false)
					state := M{"phase": "plan", "cursor": 0, "repairs": 0, "skills_ready": true}
					var source M
					artifactTestJob(t, s, func(q *request) {
						q.workflowRun = M{"object_type": "chat", "object_id": row["id"]}
						file := q.saveToolFileMedia(M{}, M{"filename": scenario.filename}, []byte(scenario.source), nil, true, scenario.media)
						source = q.artifactPublish(row, "", 0, "Synthetic saved source", scenario.media, file, nil, nil, nil, nil)
						state["document"] = source
					})
					for remaining, deadline := 1, time.Now().Add(time.Minute); remaining > 0; {
						if time.Now().After(deadline) {
							t.Fatal("real semantic index did not become ready")
						}
						artifactTestJob(t, s, func(q *request) {
							profile := must(ragCurrentProfile(q.ragContext()))
							_, remaining = q.toolEmbeddingIndex(q.ragContext(), profile, q.artifactPipelineCatalog(), 8)
						})
					}
					var runID string
					artifactTestJob(t, s, func(q *request) {
						q.workflowSeed()
						graph := workflowLinear([]string{"core.trigger", "builtin.chat.answer", "builtin.chat.save", "core.finish"})
						graph.Nodes[0].Parameters = M{"object_type": "chat"}
						env := M{"date": time.Now().Format(time.RFC3339), "title": "Synthetic saved source", "sender": nil, "participants": []any{}, "original": row, "context": M{"artifact_pipeline": state}, "source": M{"kind": "synthetic"}}
						run := q.workflowStart(q.workflowDefinition("builtin.chat"), graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(row, "id"), "", nil)
						runID = str(run, "id")
					})
					for deadline := time.Now().Add(6 * time.Minute); time.Now().Before(deadline); {
						policySQL(t, s, "UPDATE wf_steps SET next_at=now() WHERE state IN ('WAITING_TIME','WAITING_CHILDREN')")
						s.processWorkflowStep(t.Context(), "")
						var done bool
						artifactTestJob(t, s, func(q *request) {
							done = q.wfOne("SELECT state FROM wf_runs WHERE id=$1", runID)["state"] == "COMPLETED"
						})
						if done {
							break
						}
					}
					artifactTestJob(t, s, func(q *request) {
						if status := q.wfOne("SELECT state FROM wf_runs WHERE id=$1", runID)["state"]; status != "COMPLETED" {
							t.Fatal("presentation did not complete", status)
						}
						row = q.get("chat_requests", str(row, "id"))
						events := q.rows("SELECT kind,data FROM chat_artifact_events WHERE request_id=$1 ORDER BY id", row["id"])
						journeyArtifact(t, "delivery-"+scenario.name+"-"+fmt.Sprint(attempt), M{"request": row, "events": events})
						if len(events) == 0 {
							t.Fatal("request did not use typed artifact execution")
						}
						previews := q.rows("SELECT * FROM chat_previews WHERE request_id=$1", row["id"])
						if len(previews) != 1 {
							t.Fatal("missing or repeated presentation", len(previews))
						}
						preview := q.previewPublic(previews[0])
						if preview["status"] != scenario.mode {
							t.Fatal("wrong delivery priority", preview["status"], scenario.mode)
						}
						file := q.one("SELECT * FROM plugin_files WHERE id=$1", obj(preview, "source_file")["id"])
						if file["media_type"] != scenario.media || file["id"] != source["file_id"] {
							t.Fatal("requested format was substituted", file["media_type"])
						}
						if len(q.rows("SELECT revision FROM chat_artifact_revisions WHERE artifact_id=$1", source["id"])) != 1 {
							t.Fatal("showing the file regenerated its source")
						}
						if scenario.mode == "rendered" {
							if len(workflowRecords(preview["pages"])) == 0 {
								t.Fatal("renderer returned no pages")
							}
							for _, page := range workflowRecords(preview["pages"]) {
								if !validPreviewPNG(q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", page["file_id"]))) {
									t.Fatal("renderer did not provide real PNG bytes")
								}
							}
						} else if strings.Contains(str(row, "answer"), "Графический предпросмотр") && scenario.mode == "text" {
							t.Fatal("text preview was described as an unavailable raster")
						}
					})
				})
			}
		})
	}
}

// Exercise the complete path once, including routing, source generation and
// persistence. The independent three-run delivery matrix is above.
func TestLiveArtifactDeliveryCreation(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	row := journeyTurnWithin(t, s, journeySession(t, s), "Создай example.drawio: простая диаграмма draw.io из узлов Client, Service, Database и связей Client → Service → Database. Покажи результат в чате.", 8*time.Minute)
	artifactTestJob(t, s, func(q *request) {
		events := q.rows("SELECT kind,data FROM chat_artifact_events WHERE request_id=$1 ORDER BY id", row["id"])
		journeyArtifact(t, "delivery-creation", M{"request": row, "events": events})
		previews := q.rows("SELECT * FROM chat_previews WHERE request_id=$1", row["id"])
		if len(previews) != 1 {
			t.Fatal("missing or repeated fallback", len(previews))
		}
		preview := q.previewPublic(previews[0])
		if preview["status"] != "download" {
			t.Fatal("missing renderer was misrepresented", preview["status"])
		}
		file := q.one("SELECT * FROM plugin_files WHERE id=$1", obj(preview, "source_file")["id"])
		source := string(q.pluginFileReadBytes(file))
		if file["media_type"] != "application/vnd.jgraph.mxfile" || !strings.Contains(source, "<mxfile") || !strings.Contains(source, "Client") || !strings.Contains(source, "Service") || !strings.Contains(source, "Database") {
			t.Fatal("wrong generated source", file["media_type"])
		}
		if strings.Contains(str(row, "answer"), "показан в чате") {
			t.Fatal("download claimed rendered delivery", row["answer"])
		}
	})
}
