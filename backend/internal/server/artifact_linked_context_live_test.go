//go:build live_llm

package server

import (
	"os"
	"strings"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestLiveArtifactADRUsesLinkedMeetingAndMTSTemplate(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	files := map[string][]byte{}
	for _, path := range []string{"SKILL.md", "assets/adr-template.md", "references/classification.md", "references/metadata.md"} {
		files[path] = must(os.ReadFile("../../../skills/mts-arch-adr/" + path))
	}
	installSkill(t, s, skillArchive(t, files), "", 201)
	task, result := chatLinkedMeetingFixture(t, s)
	policyJob(t, s, func(q *request) {
		q.update("meeting_results", result["id"], M{"decisions": []string{"Использовать Kafka для обмена событиями между учебными сервисами. Синхронные HTTP-вызовы отклонены из-за зависимости доступности сервисов.", "Пилот запускаем на трёх учебных складах."}, "agreements": []string{"Версии технологий, владельцы и сроки внедрения не определены."}})
	})
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{"context_type": "task", "context_id": task["id"]}, 201).(map[string]any))
	previous := chatContextFixture(t, s, str(session, "id"), "Подготовь черновик ADR", false)
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": previous["id"]}
		file := q.saveToolFileMedia(M{}, M{"filename": "adr-draft.md"}, []byte("---\ntitle: null\nstatus: Draft\nsupersedes: null\n---\n# ADR: —\n## Контекст\nОписание проблемы.\n## Решение\nФормулировка принятого выбора."), nil, true, "text/markdown")
		q.artifactPublish(previous, "", 0, "Незаполненный черновик", "text/markdown", file, nil, nil, nil, nil)
		q.update("chat_requests", previous["id"], M{"status": "COMPLETED", "answer": "Сохранён черновик."})
	})
	var turn M
	if os.Getenv("LIVE_ADR_RESUME_AFTER_READ") == "1" {
		turn = liveArtifactADRResumeAfterRead(t, s, str(session, "id"), str(result, "id"))
	} else {
		turn = journeyTurnWithin(t, s, str(session, "id"), "Проанализируй связанные итоги встречи и сформулируй ADR.", 10*time.Minute)
	}
	policyJob(t, s, func(q *request) {
		rows := q.rows("SELECT f.* FROM plugin_files f JOIN chat_artifact_revisions r ON r.file_id=f.id WHERE r.request_id=$1 AND r.media_type='text/markdown' ORDER BY r.created_at DESC", turn["id"])
		if len(rows) == 0 {
			t.Fatal("no newly written ADR; the previous empty template was reused")
		}
		text := string(q.pluginFileReadBytes(rows[0]))
		for _, fact := range []string{"Kafka", "HTTP", "склад"} {
			if !strings.Contains(text, fact) {
				t.Error("ADR lost meeting fact", fact)
			}
		}
		if !strings.Contains(strings.ToLower(text), "трёх") && !strings.Contains(text, "3") {
			t.Error("ADR lost the agreed pilot scope")
		}
		var actual, expected M
		parts := strings.SplitN(text, "---", 3)
		if len(parts) != 3 || strings.TrimSpace(parts[0]) != "" {
			t.Fatal("ADR lacks YAML frontmatter")
		}
		check(yaml.Unmarshal([]byte(parts[1]), &actual))
		check(yaml.Unmarshal([]byte(strings.SplitN(string(files["assets/adr-template.md"]), "---", 3)[1]), &expected))
		if len(actual) != len(expected) {
			t.Error("ADR metadata differs from MTS template", len(actual), len(expected))
		}
		for key := range expected {
			if _, ok := actual[key]; !ok {
				t.Error("missing MTS field", key)
			}
		}
		if num(q.one("SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='skill_preparation' AND details->>'required_by_skill'='mts-arch-adr'", turn["id"]), "n") != 3 {
			t.Error("not all MTS references were read")
		}
		check(os.WriteFile(os.Getenv("LIVE_LLM_ARTIFACT_DIR")+"/adr-result.md", []byte(text), 0600))
	})
}

// Replay the failing planning boundary with the already successful source read.
// Generation, semantic tool selection, content review and delivery remain real.
func liveArtifactADRResumeAfterRead(t *testing.T, s *Server, session, result string) M {
	t.Helper()
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session, "query": "Проанализируй связанные итоги встречи и сформулируй ADR."}, 202).(map[string]any))
	artifactTestJob(t, s, func(q *request) {
		stage := "load request"
		defer func() {
			if p := recover(); p != nil {
				t.Log("ADR resume setup failed at", stage)
				if e, ok := p.(error); ok {
					t.Log("setup error:", e.Error())
				}
				panic(p)
			}
		}()
		original := q.get("chat_requests", turn["id"])
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		state := M{"phase": "plan", "skills_ready": true}
		stage = "load ADR method"
		loaded, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read", "arguments": M{"skill_id": "mts-arch-adr"}}, state, original)
		if problem != "" {
			t.Fatal(problem)
		}
		chatRememberSkill(state, loaded)
		stage = "load required ADR resources"
		if problem := q.chatPrepareRequiredSkillResources(state, original); problem != "" {
			t.Fatal(problem)
		}
		q.chatPrepareContext(M{"calls": []M{contextEntityReadCall("result", result)}}, state, original)
		q.workflowSeed()
		stage = "start resumed workflow"
		graph := workflowLinear([]string{"core.trigger", "builtin.chat.answer", "builtin.chat.save", "core.finish"})
		graph.Nodes[0].Parameters = M{"object_type": "chat"}
		env := M{"date": time.Now().Format(time.RFC3339), "title": "Учебный ADR", "sender": nil, "participants": []any{}, "original": original, "context": M{"artifact_pipeline": state}, "source": M{"kind": "synthetic"}}
		q.update("chat_requests", turn["id"], M{"status": "PROCESSING"})
		q.workflowStart(q.workflowDefinition("builtin.chat"), graph, graph.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
	})
	for deadline := time.Now().Add(9 * time.Minute); time.Now().Before(deadline); {
		policySQL(t, s, "UPDATE wf_steps SET next_at=now() WHERE state IN ('WAITING_TIME','WAITING_CHILDREN')")
		s.processWorkflowStep(t.Context(), "")
		policyJob(t, s, func(q *request) { turn = q.get("chat_requests", turn["id"]) })
		if turn["status"] == "COMPLETED" {
			return turn
		}
		if turn["status"] == "FAILED" || turn["control_state"] == "PAUSED" {
			break
		}
	}
	policyJob(t, s, func(q *request) {
		journeyArtifact(t, "adr-resume-failure", M{"request": turn, "events": q.rows("SELECT kind,data FROM chat_artifact_events WHERE request_id=$1 ORDER BY id", turn["id"])})
	})
	t.Fatal("resumed ADR journey did not finish", turn["status"], turn["error"])
	return nil
}
