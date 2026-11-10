package server

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatModelReferencesRoundTripScopeAndStaticLinks(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Синтетическая презентация", false)
	other := chatContextFixture(t, s, "", "Другой учебный чат", false)
	var logo bytes.Buffer
	check(png.Encode(&logo, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-reference-style"), "assets/logo.png": logo.Bytes(), "references/guide.md": []byte("Учебное руководство")}), "", 201)
	file, resource, alias, link := newID(), "", "", ""
	call := AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan"}
	var input M
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		resource = str(q.one(`SELECT id FROM skill_files WHERE skill_id='synthetic-reference-style' AND path='assets/logo.png'`), "id")
		input = M{"file_id": file, "files": []M{{"id": resource, "path": "assets/logo.png"}}, "user_request": file, "value": M{"notes": resource, "text": "ref_123", "blocks": []M{{"file_id": resource}}}, "download_url": "/api/v1/files/" + file, "tools": []M{{"input_schema": toolObject(M{"file_id": M{"type": "string", "format": "uuid", "minLength": 36, "maxLength": 36}}, "file_id")}}}
		refs := q.chatModelReferenceSet(call, input)
		projected := refs.project(input).(M)
		alias = str(projected, "file_id")
		link = str(workflowRecords(projected["files"])[0], "id")
		if !strings.HasPrefix(alias, "ref_") || len(alias) > 12 || link != "/api/v1/skills/synthetic-reference-style/files/assets/logo.png" {
			t.Fatal("IDs were not projected", alias, link)
		}
		if projected["user_request"] != file || obj(projected, "value")["notes"] != resource || projected["download_url"] != input["download_url"] {
			t.Fatal("source text or direct URL changed")
		}
		if obj(obj(workflowRecords(projected["tools"])[0], "input_schema"), "properties")["file_id"] == nil || strings.Contains(string(workflowJSON(projected["tools"])), `"format":"uuid"`) {
			t.Fatal("model catalog still demands UUIDs")
		}
		resolved, err := refs.resolve(projected)
		if err != nil || str(resolved, "file_id") != file {
			t.Fatal("round trip failed", err)
		}
		if str(workflowRecords(obj(resolved, "value")["blocks"])[0], "file_id") != resource {
			t.Fatal("nested resource was not resolved")
		}
		patch, err := refs.resolve(M{"operations": []M{{"op": "replace", "path": "/slides/0/blocks/0/file_id", "value": link}, {"op": "replace", "path": "/slides/0/title", "value": "ref_123"}}})
		if err != nil || workflowRecords(patch["operations"])[0]["value"] != resource || workflowRecords(patch["operations"])[1]["value"] != "ref_123" {
			t.Fatal("patch reference/text resolution failed", err)
		}
		var schema M
		check(json.Unmarshal(refs.schema(generationSchema("ChatStepPlan", M{"pipeline_phase": "execution"})), &schema))
		if strings.Contains(string(workflowJSON(schema)), `"format":"uuid"`) {
			t.Fatal("generation grammar demands UUIDs")
		}
		if str(input, "file_id") != file {
			t.Fatal("canonical input was mutated")
		}
		data := M{"payload": file, "value": resource, "notes": "ref_123"}
		if hash(refs.project(data)) != hash(data) {
			t.Fatal("non-reference data was rewritten")
		}
		decision, err := parseOpenAIResponse(string(workflowJSON(M{"response": M{"action": "prepare_skills", "calls": []M{{"tool_id": "core.skills.read_file", "arguments": M{"file_id": link}}}}})), "ChatStepPlan", refs.resolve)
		if err != nil || obj(workflowRecords(decision["calls"])[0], "arguments")["file_id"] != resource {
			probe, _ := refs.resolve(M{"action": "prepare_skills", "calls": []M{{"tool_id": "core.skills.read_file", "arguments": M{"file_id": link}}}})
			t.Fatal("model response was not resolved before schema validation", err, llmSchemas["ChatStepPlan"].Validate(map[string]any(probe)))
		}
		agent := M{}
		chatRememberSkill(agent, q.skillRead("synthetic-reference-style"))
		if _, problem := q.chatPrepareSkillCall(workflowRecords(decision["calls"])[0], agent, turn); problem != "" {
			t.Fatal("resolved resource cannot be read", problem)
		}
	})
	// A fresh request object simulates a restart/next task; no process cache is used.
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		refs := q.chatModelReferenceSet(call, M{})
		resolved, err := refs.resolve(M{"id": alias, "file_id": link})
		if err != nil || resolved["id"] != file || resolved["file_id"] != resource {
			t.Fatal("references did not survive continuation", err)
		}
		if refs.project(M{"id": file}).(M)["id"] != alias {
			t.Fatal("alias changed")
		}
		q.workflowRun["object_id"] = other["id"]
		foreign := q.chatModelReferenceSet(call, M{})
		for _, value := range []string{alias, link, "ref_unknown"} {
			if _, err := foreign.resolve(M{"file_id": value}); err == nil {
				t.Fatal("unissued reference accepted", value)
			}
		}
	})
	// Direct URLs return the installed bytes, and disabled methods cannot be read.
	got := httptest.NewRecorder()
	s.ServeHTTP(got, httptest.NewRequest("GET", link, nil))
	if got.Code != 200 || !bytes.Equal(got.Body.Bytes(), logo.Bytes()) {
		t.Fatal("direct link did not return resource", got.Code)
	}
	policySQL(t, s, `UPDATE installed_skills SET enabled=false WHERE id='synthetic-reference-style'`)
	callHTTP := httptest.NewRecorder()
	s.ServeHTTP(callHTTP, httptest.NewRequest("GET", link, nil))
	if callHTTP.Code != 404 {
		t.Fatal("disabled resource remains downloadable", callHTTP.Code)
	}
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		if _, err := q.chatModelReferenceSet(call, input).resolve(M{"file_id": link}); err == nil {
			t.Fatal("disabled resource URL accepted")
		}
		q.deleteChatSession(str(q.one(`SELECT session_id FROM chat_requests WHERE id=$1`, turn["id"]), "session_id"))
		if len(q.rows(`SELECT id FROM chat_model_references WHERE canonical_id=$1`, file)) != 0 {
			t.Fatal("reference registry survived chat deletion")
		}
	})
}

func TestChatModelReferencesCrossActualLLMBoundary(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Прочитай учебный макет", false)
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": M{"items": []string{"Проверенный учебный факт"}}})
	seen := false
	chatLegacyRawServers.Store(s, true)
	t.Cleanup(func() { chatLegacyRawServers.Delete(s) })
	chatWorkflowModel(t, s, func(input M) any {
		seen = true
		id := str(obj(input, "reference_probe"), "id")
		if !strings.HasPrefix(id, "ref_") || id == saved["id"] {
			t.Error("actual request did not project object ID", id)
		}
		if input["user_request"] != turn["query"] {
			t.Error("source query changed")
		}
		return M{"action": "prepare_context", "calls": []M{{"tool_id": "core.chat_context.read", "arguments": M{"id": id, "revision": 1}}}}
	})
	policyJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_step", Schema: "ChatStepPlan", Prompt: "Прочитай учебный макет по reference_probe", Input: M{"pipeline_phase": "execution", "user_request": turn["query"], "reference_probe": M{"id": saved["id"]}}})
		if err != nil {
			t.Fatal(err)
		}
		if obj(workflowRecords(result["calls"])[0], "arguments")["id"] != saved["id"] {
			t.Fatal("runtime received a model alias")
		}
		agent := M{}
		q.chatPrepareContext(result, agent, turn)
		reads := workflowRecords(agent["context_preparation"])
		if len(reads) != 1 || str(reads[0], "error") != "" || !strings.Contains(string(workflowJSON(reads[0]["result"])), "Проверенный учебный факт") {
			t.Fatal("resolved reference did not reach the existing reader", reads)
		}
	})
	if !seen {
		t.Fatal("LLM boundary was not exercised")
	}
}
