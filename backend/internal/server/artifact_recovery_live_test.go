//go:build live_llm

package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Explicit opt-in replay of the two failed calls; never restarts a user chat.
func TestLiveArtifactFailureReasoningAB(t *testing.T) {
	path := os.Getenv("ARTIFACT_FAILURE_REPLAYS")
	if path == "" {
		t.Skip("ARTIFACT_FAILURE_REPLAYS is required")
	}
	var captures []M
	check(json.Unmarshal(must(os.ReadFile(path)), &captures))
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	for i, capture := range captures {
		for _, reasoning := range []bool{false, true} {
			t.Run(fmt.Sprintf("call%d/reasoning_%t", i+1, reasoning), func(t *testing.T) {
				exchange := obj(capture, "exchange")
				var input M
				prompt := ""
				for _, message := range workflowRecords(obj(exchange, "request")["messages"]) {
					if message["role"] == "user" {
						check(json.Unmarshal([]byte(str(message, "content")), &input))
					}
					if message["role"] == "system" {
						prompt = str(message, "content")
					}
				}
				artifactTestJob(t, s, func(q *request) {
					start := time.Now()
					result, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: str(exchange, "schema"), Prompt: prompt, Input: input, Reasoning: reasoning})
					report := M{"reasoning": reasoning, "seconds": time.Since(start).Seconds(), "schema": exchange["schema"], "result": result}
					if err != nil {
						report["error"] = err.Error()
					}
					journeyArtifact(t, fmt.Sprintf("reasoning-ab-%d-%t", i+1, reasoning), report)
					t.Logf("call=%d reasoning=%t seconds=%.1f action=%s error=%v", i+1, reasoning, time.Since(start).Seconds(), str(result, "action"), err)
				})
			})
		}
	}
}

func TestLiveArtifactRecoveryTenSlides(t *testing.T) {
	s := artifactApplicationServer(t)
	query := string(must(os.ReadFile("../../../regression/live/fixtures/semantic-presentation-ten-slides.txt")))
	count := 3
	if requested, err := strconv.Atoi(os.Getenv("ARTIFACT_ACCEPTANCE_ATTEMPTS")); err == nil && requested > 0 {
		count = requested
	}
	for attempt := 1; attempt <= count; attempt++ {
		if !t.Run(fmt.Sprint(attempt), func(t *testing.T) {
			row := journeyTurnWithin(t, s, journeySession(t, s), query, 25*time.Minute)
			artifactTestJob(t, s, func(q *request) {
				events := q.rows("SELECT kind,data FROM chat_artifact_events WHERE request_id=$1 ORDER BY id", row["id"])
				docs := q.rows("SELECT a.id,a.current_revision AS revision FROM chat_artifacts a WHERE a.session_id=$1", row["session_id"])
				report := M{"request": row, "events": events}
				if len(docs) > 0 {
					report["source"] = q.artifactLoad(row, q.artifactRevision(row, str(docs[0], "id"), 0, false))
				}
				journeyArtifact(t, fmt.Sprintf("ten-slides-%d", attempt), report)
				files := q.rows("SELECT f.* FROM plugin_files f JOIN chat_artifact_revisions r ON r.file_id=f.id WHERE r.request_id=$1 AND f.filename LIKE '%.pptx' ORDER BY r.revision DESC", row["id"])
				pages := q.rows("SELECT f.* FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id JOIN plugin_files f ON f.id=p.image_file_id WHERE v.request_id=$1 ORDER BY p.position", row["id"])
				if len(files) == 0 || len(pages) != 10 {
					t.Fatalf("presentation not delivered: pptx=%d pages=%d answer=%s", len(files), len(pages), str(row, "answer"))
				}
				value := obj(obj(report, "source"), "value")
				slides := workflowRecords(value["slides"])
				if len(slides) != 10 {
					t.Fatal("lost slides", len(slides))
				}
				assertSemanticPresentationBrand(t, q, value)
				for index, required := range map[int][]string{
					0: {"платформ", "2028", "Kubernetes", "Kafka", "PostgreSQL", "LLM", "RAG"},
					1: {"14", "4", "99,5", "68"},
					2: {"API Gateway", "Keycloak", "Kafka", "PostgreSQL", "Redis", "Kubernetes"},
					3: {"Docker", "Kubernetes", "Helm", "Argo CD", "Prometheus", "Grafana"},
					4: {"OrderCreated", "Payment", "Inventory", "Notification", "12", "8000", "25"},
					5: {"LLM", "RAG", "Embedding", "Vector"},
					6: {"850", "180", "120", "8", "240", "15", "99,5", "99,95", "2000", "12000"},
					7: {"Zero Trust", "Keycloak", "Vault", "RBAC", "Prometheus", "Grafana", "Loki", "OpenTelemetry"},
					8: {"Q1", "Q2", "Q3", "Q4"},
					9: {"99,95", "80", "25", "6", "15"},
				} {
					visible := strings.ToLower(strings.Join(strings.Fields(strings.Join(artifactAssemblySlideTexts(slides[index]), " ")), ""))
					visible = strings.ReplaceAll(visible, ".", ",")
					for _, term := range required {
						if !strings.Contains(visible, strings.ToLower(strings.ReplaceAll(term, " ", ""))) {
							t.Errorf("slide %d lost visible fact %q", index+1, term)
						}
					}
				}
				if !strings.Contains(str(slides[0], "notes"), "От монолитных систем к микросервисам и искусственному интеллекту") {
					t.Error("lost original subtitle")
				}
				roadmap := strings.Join(artifactAssemblySlideTexts(slides[8]), " ")
				for _, quarter := range []string{"Q1", "Q2", "Q3", "Q4"} {
					if !strings.Contains(roadmap, quarter) {
						t.Error("roadmap content lost", quarter)
					}
				}
				if strings.Contains(roadmap, "Zero Trust") {
					t.Error("security content replaced roadmap")
				}
				readback := false
				for _, e := range events {
					if e["kind"] == "tool.completed" && str(obj(e, "data"), "tool_id") == "microsoft_office:read_pptx" {
						readback = true
					}
				}
				if !readback {
					t.Error("assembled PPTX was not read back")
				}
				check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), fmt.Sprintf("ten-slides-%d.pptx", attempt)), q.pluginFileReadBytes(files[0]), 0600))
				for i, page := range pages {
					data := q.pluginFileReadBytes(page)
					if !validPreviewPNG(data) {
						t.Fatal("invalid preview", i)
					}
					check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), fmt.Sprintf("ten-slides-%d-page-%02d.png", attempt, i+1)), data, 0600))
				}
			})
		}) {
			break
		}
	}
}

func TestLiveArtifactRecoveryResume(t *testing.T) {
	artifactPresentationResume(t, false)
}

// Replays one captured correction with current diagnostic scoping, without
// regenerating the presentation or treating a valid patch as final delivery.
func TestLiveArtifactRecoveryCurrentSchemaEdit(t *testing.T) {
	path := os.Getenv("ARTIFACT_CURRENT_REPLAY")
	if path == "" {
		t.Skip("ARTIFACT_CURRENT_REPLAY is required")
	}
	var captured M
	check(json.Unmarshal(must(os.ReadFile(path)), &captured))
	var input M
	prompt := ""
	for _, message := range workflowRecords(captured["messages"]) {
		if message["role"] == "system" {
			prompt = str(message, "content")
		}
		if message["role"] == "user" {
			check(json.Unmarshal([]byte(str(message, "content")), &input))
		}
	}
	before := workflowClone(obj(obj(input, "source"), "value"))
	artifactSemanticCorrectionInput(input)
	if str(input, "repair_focus") == "" {
		t.Fatal("capture has no current schema error")
	}
	if !strings.Contains(str(input, "repair_focus"), "/slides/6/blocks/2/h") || num(workflowRecords(workflowRecords(before["slides"])[6]["blocks"])[2], "h") <= 7.5 {
		t.Fatal("capture does not reproduce the reported oversized table")
	}
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	artifactTestJob(t, s, func(q *request) {
		answer, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ChatSemanticArtifactStep", Input: input, Prompt: prompt + artifactSchemaCorrectionPrompt, Reasoning: false})
		journeyArtifact(t, "current-schema-edit", M{"answer": answer, "focus": input["repair_focus"]})
		if err != nil {
			t.Fatal(err)
		}
		if answer["action"] != "edit_value" {
			t.Fatal("did not correct the saved draft", answer)
		}
		changes, problem := artifactSemanticContentChanges(before, answer["changes"])
		if problem != "" {
			t.Fatal(problem)
		}
		after := chatContextPatchedValue(before, changes)
		if len(artifactContentDelta(before, after)) != 0 {
			t.Fatal("schema correction changed slide meaning")
		}
		// This replay's reported failure is the oversized table on slide 7.
		block := workflowRecords(workflowRecords(after["slides"])[6]["blocks"])[2]
		if num(block, "h") <= 0 || num(block, "h") > 7.5 {
			t.Fatal("repeated superseded required height", block)
		}
	})
}
