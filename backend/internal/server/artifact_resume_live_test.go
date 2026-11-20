//go:build live_llm

package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Resume an actual saved inspector snapshot. Generation and task planning are
// deliberately absent; only unfinished inspection, repair, assembly and show run.
func TestLiveArtifactPresentationResume(t *testing.T) {
	artifactPresentationResume(t, false)
}

func TestLiveArtifactPresentationRepairsLayoutWithoutUserGuidance(t *testing.T) {
	t.Setenv("LIVE_ARTIFACT_CHECKPOINT", filepath.Join("..", "..", "..", "regression", "live", "fixtures", "artifact-layout-repair.json"))
	artifactPresentationResume(t, true)
}

func TestLiveSemanticPresentationResume(t *testing.T) {
	t.Setenv("LIVE_ARTIFACT_CHECKPOINT", filepath.Join("..", "..", "..", "regression", "live", "fixtures", "semantic-presentation-layout.json"))
	artifactPresentationResume(t, false)
}

func artifactPresentationResume(t *testing.T, mustRepair bool) {
	t.Helper()
	path := os.Getenv("LIVE_ARTIFACT_CHECKPOINT")
	if path == "" {
		t.Skip("set LIVE_ARTIFACT_CHECKPOINT to a captured value snapshot")
	}
	var captured M
	check(json.Unmarshal(must(os.ReadFile(path)), &captured))
	s := artifactApplicationServer(t)
	query := str(captured, "user_request")
	if query == "" {
		query = artifactPresentationQuery
	}
	turn := chatContextFixture(t, s, "", query, false)
	state := M{"phase": "execute", "cursor": 0, "repairs": 0}
	if result := obj(captured, "last_result"); len(result) > 0 {
		state["last_result"] = result
		state["last_result_io"] = M{"input_kind": "value", "output_kind": "inspection"}
	}
	const pptx = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	plan := M{"filename": "architecture-2027.pptx", "title": "Архитектура корпоративной ИТ-платформы 2027", "final_media_type": pptx, "steps": []M{
		{"kind": "tool", "operation": "inspect", "input": "value", "format": "json", "media_type": "application/json", "query": "Проверить геометрию макета презентации PowerPoint"},
		{"kind": "tool", "operation": "create", "input": "value", "format": "json", "media_type": pptx, "query": "Собрать и сохранить редактируемую презентацию PowerPoint PPTX"},
		{"kind": "tool", "operation": "show", "input": "value", "format": "json", "media_type": "image/png", "query": "Показать все слайды презентации в чате PNG"},
	}}
	state["plan"] = plan
	if str(captured, "user_request") != "" {
		plan["title"] = obj(captured, "value")["title"]
		plan["filename"] = obj(captured, "value")["filename"]
	}
	semantic := captured["protocol"] == "semantic-v1"
	if semantic {
		state["protocol"] = "semantic-v1"
		state["phase"] = "plan"
		state["failure"] = captured["failure"]
		delete(plan, "steps")
		if remaining := workflowRecords(captured["remaining_steps"]); len(remaining) > 0 {
			// Replay the unfinished semantic plan captured at a later boundary.
			state["phase"] = "execute"
			plan["steps"] = remaining
			state["semantic_plan"] = M{"goal": captured["goal"], "steps": remaining}
		}
	}
	var artifactID, runID string
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		loaded, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read", "arguments": M{"skill_id": "mts-presentation"}}, state, turn)
		if problem != "" {
			t.Fatal(problem)
		}
		chatRememberSkill(state, loaded)
		if problem = q.chatPrepareRequiredSkillResources(state, turn); problem != "" {
			t.Fatal(problem)
		}
		refs := &chatModelReferences{map[string]string{}, map[string]string{}}
		q.chatRegisterAssetCodes(refs)
		value := must(refs.resolve(obj(captured, "value")))
		id := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value,skill_refs) VALUES($1,$2,$3,$4,$5)", id, turn["session_id"], plan["title"], workflowJSON(value), workflowJSON(state["skills"]))
		working := q.chatContextRecord(id, str(turn, "session_id"), false)
		state["document"] = q.artifactPublish(turn, "", 0, str(plan, "title"), "application/json", nil, working, nil, M{"status": "checkpoint"}, workflowRecords(state["skills"]))
		if len(obj(state, "last_result")) > 0 {
			state["last_result_artifact"] = pick(obj(state, "document"), "id", "revision")
		}
		if accepted := obj(captured, "accepted_inspection"); semantic && len(accepted) > 0 {
			state["last_result"] = accepted["result"]
			state["last_result_io"] = M{"input_kind": "value", "output_kind": "inspection"}
			state["inspection_review_pending"] = true
			state["inspection_approval"] = M{"source_ref": pick(obj(state, "document"), "id", "revision"), "result_hash": hash(obj(state, "last_result")), "decision": accepted["decision"]}
		}
		if semantic && len(obj(state, "failure")) > 0 {
			obj(state, "failure")["source_ref"] = pick(obj(state, "document"), "id", "revision")
		}
		artifactID = str(obj(state, "document"), "id")
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowSeed()
		graph := workflowLinear([]string{"core.trigger", "builtin.chat.answer", "builtin.chat.save", "core.finish"})
		graph.Nodes[0].Parameters = M{"object_type": "chat"}
		env := M{"date": time.Now().Format(time.RFC3339), "sender": nil, "participants": []any{}, "title": "Synthetic saved presentation", "original": turn, "context": M{"artifact_pipeline": state}, "source": M{"kind": "synthetic"}}
		q.validateWorkflow(graph)
		run := q.workflowStart(q.workflowDefinition("builtin.chat"), graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
		runID = str(run, "id")
	})
	for deadline := time.Now().Add(25 * time.Minute); time.Now().Before(deadline); {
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
		events := q.rows("SELECT kind,data FROM chat_artifact_events WHERE request_id=$1 ORDER BY id", turn["id"])
		journeyArtifact(t, "presentation-resume", M{"events": events, "request": q.get("chat_requests", str(turn, "id"))})
		doc := q.artifactRevision(turn, artifactID, 0, false)
		if doc["media_type"] != pptx {
			t.Fatal("resume did not assemble PPTX")
		}
		value := obj(q.artifactLoad(turn, doc), "value")
		if semantic {
			assertSemanticPresentationBrand(t, q, value)
		}
		if mustRepair {
			slides, before := workflowRecords(value["slides"]), workflowRecords(obj(captured, "value")["slides"])
			if len(slides) != len(before) {
				t.Fatal("repair lost source slides")
			}
			for i, slide := range slides {
				if slide["id"] != before[i]["id"] || slide["notes"] != before[i]["notes"] {
					t.Fatal("formatting repair changed meaning or notes", i)
				}
			}
			if num(workflowRecords(slides[0]["blocks"])[0], "font_size") != 48 {
				t.Fatal("repair relaxed the font requirement")
			}
		}
		pages := q.rows("SELECT f.* FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id JOIN plugin_files f ON f.id=p.image_file_id WHERE v.request_id=$1 ORDER BY p.position", turn["id"])
		if expected := len(workflowRecords(obj(captured, "value")["slides"])); len(pages) != expected {
			t.Fatal("resume did not show all pages", len(pages), expected)
		}
		for i, page := range pages {
			check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), "resumed-page-"+string(rune('1'+i))+".png"), q.pluginFileReadBytes(page), 0600))
		}
		file := q.one("SELECT * FROM plugin_files WHERE id=$1", doc["file_id"])
		check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), "resumed.pptx"), q.pluginFileReadBytes(file), 0600))
		repaired, readBack := false, false
		for _, event := range events {
			repaired = repaired || event["kind"] == "plan.revised"
			readBack = readBack || event["kind"] == "tool.completed" && str(obj(event, "data"), "tool_id") == "microsoft_office:read_pptx"
			if event["kind"] == "plan.created" && !mustRepair && !semantic {
				t.Fatal("resume unexpectedly replanned the complete task")
			}
		}
		if semantic && !readBack {
			t.Fatal("semantic recovery skipped reading the assembled PPTX")
		}
		if mustRepair && !repaired {
			t.Fatal("broken layout did not exercise real LLM repair")
		}
	})
}

func TestLiveArtifactContentReviewFindsMissingSubtitle(t *testing.T) {
	path := os.Getenv("LIVE_ARTIFACT_CHECKPOINT")
	if path == "" {
		t.Skip("set LIVE_ARTIFACT_CHECKPOINT")
	}
	var captured M
	check(json.Unmarshal(must(os.ReadFile(path)), &captured))
	s := artifactApplicationServer(t)
	turn := chatContextFixture(t, s, "", artifactPresentationQuery, false)
	state := M{}
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		value := obj(captured, "value")
		id := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", id, turn["session_id"], "Учебный макет", workflowJSON(value))
		state["document"] = q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, q.chatContextRecord(id, str(turn, "session_id"), false), nil, nil, nil)
		if problem := q.artifactPipelineContentProblem(turn, state); problem == "" {
			t.Fatal("missing original subtitle was accepted")
		}
		slides := workflowRecords(value["slides"])
		slides[0]["notes"] = str(slides[0], "notes") + "\nОт монолитных систем к микросервисам и искусственному интеллекту."
		value["slides"] = slides
		q.exec("UPDATE chat_context_items SET value=$2,revision=revision+1 WHERE id=$1", id, workflowJSON(value))
		doc := obj(state, "document")
		state["document"] = q.artifactPublish(turn, str(doc, "id"), int(num(doc, "revision")), "Учебный макет", "application/json", nil, q.chatContextRecord(id, str(turn, "session_id"), false), nil, nil, nil)
		if problem := q.artifactPipelineContentProblem(turn, state); problem != "" {
			t.Fatal("complete source was rejected", problem)
		}
	})
}

func TestLiveArtifactReviewRejectsCommandsAddedToExistingNotes(t *testing.T) {
	path := os.Getenv("LIVE_ARTIFACT_NOTES_CASE")
	if path == "" {
		t.Skip("set LIVE_ARTIFACT_NOTES_CASE")
	}
	var fixture M
	check(json.Unmarshal(must(os.ReadFile(path)), &fixture))
	s := artifactApplicationServer(t)
	turn := chatContextFixture(t, s, "", "Восстанови 48 pt у заголовка титульного слайда и исправь геометрию. Содержание обоих слайдов, их ID и полные заметки сохрани. Не создавай содержание заново. Собери итоговый PPTX и покажи оба слайда.", false)
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		publish := func(value M, id string, revision int) M {
			contextID := newID()
			q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", contextID, turn["session_id"], "Учебный макет", workflowJSON(value))
			return q.artifactPublish(turn, id, revision, "Учебный макет", "application/json", nil, q.chatContextRecord(contextID, str(turn, "session_id"), false), nil, nil, nil)
		}
		before := obj(fixture, "before")
		baseline := publish(before, "", 0)
		contaminated := obj(fixture, "after")
		current := publish(contaminated, str(baseline, "id"), 1)
		state := M{"baseline": pick(baseline, "id", "revision"), "document": current}
		if problem := q.artifactPipelineContentProblem(turn, state); problem == "" {
			t.Fatal("control commands were accepted as presentation notes")
		}
		clean := workflowClone(contaminated)
		slides := workflowRecords(clean["slides"])
		old := workflowRecords(before["slides"])
		for i := range slides {
			slides[i]["notes"] = old[i]["notes"]
		}
		clean["slides"] = slides
		state["document"] = publish(clean, str(baseline, "id"), 2)
		if problem := q.artifactPipelineContentProblem(turn, state); problem != "" {
			t.Fatal("valid formatting-only edit was rejected", problem)
		}
	})
}
