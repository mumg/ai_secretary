package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func syntheticLargePresentation() M {
	value := previewSpec()
	pages := []M{}
	for i := 0; i < 50; i++ {
		// Distinct sentences: identical repeated text is a generation loop.
		notes := strings.Builder{}
		for j := 0; j < 100; j++ {
			fmt.Fprintf(&notes, "Нейтральный материал %d.%d для презентации. ", i+1, j+1)
		}
		pages = append(pages, M{"id": fmt.Sprintf("unit-%d", i+1), "title": fmt.Sprintf("Учебный раздел %d", i+1), "notes": notes.String(), "blocks": []M{}})
	}
	value["slides"], value["page"] = pages, 2
	return value
}

func TestChatProgramLargeSourceAndUTF8Limit(t *testing.T) {
	data := syntheticLargePresentation()
	code := "const slides=" + string(workflowJSON(data)) + `;const result=await tools.call("synthetic.preview",slides);return {pages:slides.slides.length};`
	if len(code) <= 65536 || len(workflowJSON(data)) <= 65536 {
		t.Fatal("fixture must exceed the former source and argument limits")
	}
	p := syntheticChatProgram()
	p["program"] = code
	for _, name := range []string{"ChatProgramPlan", "ChatProgramFinal"} {
		wire := p
		if name == "ChatProgramFinal" {
			wire = syntheticFinalReplan(p)
		}
		if _, err := parseLLMContent(string(workflowJSON(wire)), name); err != nil {
			t.Fatal("large program rejected by response schema", name, err)
		}
	}
	out, err := chatProgramRun(context.Background(), code, M{}, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
	if err != nil || out["kind"] != "call" {
		t.Fatal("large presentation script did not reach its tool", err)
	}
	calls := workflowRecords(obj(out, "value")["calls"])
	if len(calls) != 1 || hash(calls[0]["arguments"]) != hash(data) {
		t.Fatal("presentation arguments changed or were truncated")
	}
	done, err := chatProgramRun(context.Background(), code, M{}, chatProgramRestartState(out), M{}, "fixed", time.Second)
	if err != nil || done["kind"] != "done" || num(obj(done, "value"), "pages") != 50 {
		t.Fatal("large presentation did not survive replay", err)
	}
	// A short AST with a Cyrillic string separates UTF-8 bytes from characters.
	prefix, suffix := `return "`, `";`
	boundary := prefix + strings.Repeat("я", (chatProgramMaxSourceBytes-len(prefix)-len(suffix))/2) + suffix
	if len(boundary) != chatProgramMaxSourceBytes {
		t.Fatal("fixture must reach the exact byte boundary")
	}
	if _, err := chatProgramCompile(boundary); err != nil {
		t.Fatal("source at the UTF-8 byte boundary was rejected", err)
	}
	if _, err := chatProgramCompile(boundary + " "); err == nil || !strings.Contains(err.Error(), "bytes") {
		t.Fatal("source byte limit was not enforced", err)
	}
}

func TestChatProgramLargePresentationReachesPlugin(t *testing.T) {
	for _, dynamic := range []bool{false, true} {
		t.Run(fmt.Sprintf("dynamic=%t", dynamic), func(t *testing.T) {
			testChatProgramLargePresentationReachesPlugin(t, dynamic)
		})
	}
}

func testChatProgramLargePresentationReachesPlugin(t *testing.T, dynamic bool) {
	t.Helper()
	s, plugin, session, turn := previewFixture(t)
	data := syntheticLargePresentation()
	toolID := str(plugin, "id") + ":preview"
	plans := 0
	chatWorkflowProgramModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if boolean(input, "program_verified") {
			return M{"action": "answer", "answer": "Второй учебный слайд показан.", "completion": M{"status": "achieved", "basis": "Preview rendered"}}
		}
		plans++
		p := syntheticChatProgram()
		p["program"] = "const slides=" + string(workflowJSON(data)) + fmt.Sprintf(`;const preview=await tools.call(%q,slides,{step_id:"preview"});return {model_output:{preview_id:preview.preview_id}};`, toolID)
		p["declarations"] = []M{{"step_id": "preview", "tool_id": toolID, "side_effects": true, "expected_result": "Second slide rendered", "max_calls": 1, "require_review": false}}
		p["assertions"] = []string{"preview.status==='rendered'"}
		if dynamic {
			p["program"] = `await tools.searchFor("preview",{step_id:"search"});` + str(p, "program")
			p["call_budget"] = 2
			p["declarations"] = []M{
				{"step_id": "search", "tool_id": "core.tools.search", "side_effects": false, "expected_result": "Preview contract", "max_calls": 1, "require_review": false},
				{"step_id": "preview", "tool_id": "", "tool_query": toolID, "side_effects": true, "expected_result": "Second slide rendered", "max_calls": 1, "require_review": false},
			}
		}
		return p
	})
	// An arbitrary or forged call must not gain the program's larger allowance.
	policyJob(t, s, func(q *request) {
		for _, authorization := range []string{"", "synthetic-forged"} {
			_, problem := q.chatStartTool(M{"tool_id": toolID, "arguments": data, "program_authorization": authorization}, M{"original": turn}, M{}, M{}, nil, "synthetic", turn, false)
			if !strings.Contains(problem, "Аргументы превышают 64 КиБ") {
				t.Fatal("unapproved call bypassed its argument limit", problem)
			}
		}
		oversized := M{"filename": "synthetic.pptx", "slides": []M{{"notes": strings.Repeat("я", chatProgramMaxArgumentBytes/2)}}}
		_, problem := q.chatStartTool(M{"tool_id": toolID, "arguments": oversized}, M{"original": turn}, M{}, M{}, nil, "synthetic", turn, true)
		if !strings.Contains(problem, "Аргументы превышают 8192 КиБ") {
			t.Fatal("program argument byte limit was not enforced", problem)
		}
	})
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 40)
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	if step["component"] != toolID || hash(step["parameters"]) != hash(data) {
		t.Fatal("large presentation did not reach the renderer intact", step["component"])
	}
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", previewBody(step), 200)
	chatProgramVMs.Lock()
	clear(chatProgramVMs.items)
	chatProgramVMs.Unlock()
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 40)
	row := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || plans != 1 {
		t.Fatal("large presentation required correction or failed after restart", row["status"], row["error"], plans)
	}
	previewGet(t, restarted, session)
	policyJob(t, restarted, func(q *request) {
		if num(q.one(`SELECT count(*) n FROM chat_activity WHERE request_id=$1 AND kind='result' AND details->>'tool_id'=$2`, turn["id"], toolID), "n") != 1 {
			t.Fatal("renderer repeated after restart")
		}
	})
}
