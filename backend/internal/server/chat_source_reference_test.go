package server

import (
	"fmt"
	"strings"
	"testing"
)

func TestChatContextSourceIDsAreNotFileOrRunIDs(t *testing.T) {
	s := testServer(t)
	original := chatContextFixture(t, s, "", "Прочитай учебное вложение", false)
	file := uploadChatFixture(t, s, str(original, "session_id"), "synthetic.txt", "Учебные сведения о проекте")
	runID := previewRun(t, s, original, "core.application.capabilities", M{"section": "plugins"})
	saved := contextSave(t, s, original, M{"title": "Учебный объект", "value": M{"text": "Учебный рабочий объект"}})
	for _, tc := range []struct{ id, next string }{
		{str(file, "id"), "file_id"},
		{runID, "core.execution.result"},
		{str(saved, "id"), "core.chat_context.read"},
	} {
		policyJob(t, s, func(q *request) {
			q.workflowSeed()
			definition := q.workflowDefinition("builtin.chat")
			env := workflowEventEnvelope(M{})
			env["original"] = original
			frame, problem := q.chatStartTool(M{"tool_id": "core.chat_context.read_source", "arguments": M{"source_id": tc.id}}, env, M{"id": newID()}, M{"definition_id": definition["id"], "mode": "live", "object_id": original["id"]}, nil, "source_reference_"+tc.id, original, false)
			if frame != nil || !strings.Contains(problem, tc.next) {
				t.Error("wrong identifier starts a source reader instead of reporting its real kind", tc.next, frame, problem)
			}
		})
		_, err := s.job(t.Context(), func(q *request) bool {
			q.chatReadContextSource(original, M{"source_id": tc.id})
			return true
		})
		if err == nil || !strings.Contains(fmt.Sprint(err), tc.next) {
			t.Error("direct core reader gives no actionable identifier diagnostic", tc.next, err)
		}
	}
}

func TestChatContextSourceReferencesRemainScoped(t *testing.T) {
	s := testServer(t)
	own := chatContextFixture(t, s, "", "SOURCE-ONLY-825: учебное условие", true)
	current := chatContextFixture(t, s, str(own, "session_id"), "Прочитай учебное условие", false)
	foreign := chatContextFixture(t, s, "", "Другой учебный разговор", false)
	policyJob(t, s, func(q *request) {
		source := q.one(`SELECT id FROM chat_context_sources WHERE kind='query' AND origin_id=$1`, own["id"])
		args := M{"source_id": source["id"]}
		if problem := q.chatContextSourceReferenceProblem(current, args); problem != "" {
			t.Fatal("valid canonical source was rejected", problem)
		}
		if !strings.Contains(str(q.chatReadContextSource(current, args), "text"), "SOURCE-ONLY-825") {
			t.Fatal("canonical reader lost the actual source")
		}
		problem := q.chatContextSourceReferenceProblem(foreign, args)
		if !strings.Contains(problem, "core.chat_context.search") || strings.Contains(problem, "SOURCE-ONLY-825") || strings.Contains(problem, "Передан") {
			t.Fatal("foreign source leaked instead of returning generic current-chat guidance", problem)
		}
	})
}
