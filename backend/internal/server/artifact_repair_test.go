package server

import (
	"strings"
	"testing"
)

func TestArtifactRepairKeepsFormattingWorkInternal(t *testing.T) {
	for _, scenario := range []string{"blocked", "retry", "patch", "external"} {
		t.Run(scenario, func(t *testing.T) {
			action := scenario
			if scenario == "external" {
				action = "blocked"
			}
			s := testServer(t)
			turn := chatContextFixture(t, s, "", "Подготовь учебную презентацию и покажи её", false)
			chatWorkflowModel(t, s, func(input M) any {
				operations := []M{}
				if action == "patch" {
					operations = append(operations, M{"op": "replace", "path": "/title", "value": "Учебный макет"})
				}
				return M{"action": action, "reason": "Нужно исправить оформление", "operations": operations}
			})
			artifactTestJob(t, s, func(q *request) {
				q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
				id := newID()
				q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", id, turn["session_id"], "Учебный макет", workflowJSON(M{"title": "Учебный макет"}))
				doc := q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, q.chatContextRecord(id, str(turn, "session_id"), false), nil, nil, nil)
				state := M{"phase": "repair", "repairs": 1, "document": doc, "cursor": 0,
					"plan":    M{"steps": []M{{"kind": "tool", "operation": "inspect", "input": "value", "media_type": "application/json"}}},
					"failure": M{"kind": "quality", "message": "Проверка оформления не пройдена", "tool_result": M{"ok": true, "warnings": []M{{"message": "font_size 48 is reduced to 47", "requested_font_size": 48, "suggested_h": 1.8}}}}}
				if scenario == "external" {
					state["failure"] = M{"kind": "external", "message": "Доступ отклонён исполнителем"}
				}
				problem := q.artifactPipelineRepair(turn, state)
				if scenario == "external" {
					if problem == "" || num(state, "repairs") != 9 {
						t.Fatal("confirmed denied access was ignored")
					}
				} else if action == "blocked" {
					if problem != "" || state["phase"] != "plan" || num(state, "repairs") != 1 {
						t.Fatal("formatting refusal escaped internal replanning", problem, state["phase"], state["repairs"])
					}
				} else if problem == "" {
					t.Fatal("unchanged invalid layout was accepted for another validation")
				}
				if action == "patch" && !strings.Contains(problem, "не измен") {
					t.Fatal("no-op patch reached tool discovery instead of being rejected", problem)
				}
				if num(q.artifactRevision(turn, str(doc, "id"), 0, false), "revision") != 1 {
					t.Fatal("no-op repair created another artifact revision")
				}
			})
		})
	}
}

func TestArtifactRepairRetainsOriginalDiagnosticAndAttemptHistory(t *testing.T) {
	state := M{"phase": "execute", "cursor": 0, "document": M{"id": newID(), "context_id": newID(), "revision": 1}, "plan": M{"steps": []M{{"operation": "inspect"}}}}
	diagnostic := M{"warnings": []M{{"requested_font_size": 48, "suggested_h": 1.8}}}
	artifactPipelineRecordFailure(state, M{"kind": "quality", "message": "Оформление не прошло проверку", "tool_result": diagnostic})
	artifactPipelineRecordFailure(state, M{"message": "Повтор проверки без изменения макета запрещён"})
	if len(workflowRecords(state["failures"])) != 2 || !artifactPipelineQualityFailure(state) {
		t.Fatal("repair feedback lost the original failure", state)
	}
	if hash(obj(obj(state, "failure"), "tool_result")) != hash(diagnostic) {
		t.Fatal("next repair cannot see actual inspector guidance")
	}
}

func TestArtifactRepairRechecksChangedValueBeforeAssemblyAndShow(t *testing.T) {
	state := M{"phase": "repair", "cursor": 3, "plan": M{"steps": []M{{"operation": "generate"}, {"operation": "inspect", "input": "value"}, {"operation": "create"}, {"operation": "show"}}}, "completed": []M{{"position": 0}, {"position": 1}, {"position": 2}}}
	artifactPipelineRepairRecheck(state)
	if num(state, "cursor") != 1 || state["phase"] != "execute" {
		t.Fatal("changed layout skipped inspection or assembly", state)
	}
	completed := workflowRecords(state["completed"])
	if boolean(completed[0], "superseded") || !boolean(completed[1], "superseded") || !boolean(completed[2], "superseded") {
		t.Fatal("obsolete validation or assembly can be reused", completed)
	}
}
