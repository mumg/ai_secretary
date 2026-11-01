package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mumg/ai_secretary/backend/internal/store"
)

func TestLLMUserContentKeepsSourceCharacters(t *testing.T) {
	content, err := llmUserContent(M{"body": `<p>Synthetic A & B</p>`})
	if err != nil || content != `{"body":"<p>Synthetic A & B</p>"}` {
		t.Fatalf("model input was escaped: %q %v", content, err)
	}
}

func TestFitRecordsUsesModelTokens(t *testing.T) {
	records := []M{}
	for range 20 {
		records = append(records, M{"reference_id": "E1", "body": strings.Repeat("синтетический текст ", 200)})
	}
	budget := 4000
	packed := fitRecords(records, budget)
	if len(packed) != len(records) {
		t.Fatalf("records were dropped instead of shortened: %d", len(packed))
	}
	if size := llmTokenSize(packed); size > budget {
		t.Fatalf("records exceed token budget: %d > %d", size, budget)
	}
	// A byte budget would have kept less than a quarter of this text.
	if size := llmTokenSize(packed); size < budget/2 {
		t.Fatalf("records use too little of the token budget: %d", size)
	}
}

func TestRoutedModelsIgnorePersonalRulesAndKeepSystemicSupportFixes(t *testing.T) {
	s := testServer(t)
	var prompts []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		prompts = append(prompts, str(M(body["messages"].([]any)[0].(map[string]any)), "content"))
		writeJSON(w, 200, M{"choices": []M{{"message": M{"content": "Synthetic answer"}}}})
	}))
	defer upstream.Close()
	connection := routingConnection(t, s, "Selected", "openai_compatible", upstream.URL, "routed-model", "", M{})
	routingModel(t, s, "archive_answer", M{}, M{"connection_id": connection["id"]})
	ctx := context.Background()
	issue := store.UUID()
	checkExec := func(sql string, args ...any) {
		t.Helper()
		if _, err := s.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Simulate obsolete configuration restored from a file or older database.
	checkExec(`INSERT INTO system_settings(id,payload) VALUES(1,'{"llm_prompt_corrections":{"archive_answer":"Obsolete permanent rule"}}') ON CONFLICT(id) DO UPDATE SET payload=system_settings.payload::jsonb||excluded.payload::jsonb`)
	checkExec(`UPDATE llm_connections SET settings='{"prompt_correction":"Obsolete connection rule"}' WHERE id=$1`, connection["id"])
	checkExec(`INSERT INTO llm_system_issues(issue_id,title) VALUES($1,'Synthetic systemic fix')`, issue)
	checkExec(`INSERT INTO llm_temporary_corrections(correction_id,scope,issue_id,request_type,rule_text,model,template_revision,status) VALUES($1,'systemic',$2,'archive_answer','Approved systemic rule','routed-model',$3,'active')`, store.UUID(), issue, llmPromptTemplateRevision)
	checkExec(`INSERT INTO llm_temporary_corrections(correction_id,scope,request_type,rule_text,model,template_revision,status) VALUES($1,'individual','archive_answer','Obsolete individual rule','routed-model',$2,'active')`, store.UUID(), llmPromptTemplateRevision)
	if _, err := runRoutedLLM(t, s, "archive_answer"); err != nil {
		t.Fatal(err)
	}
	prompt := prompts[len(prompts)-1]
	if !strings.Contains(prompt, "Approved systemic rule") || strings.Contains(prompt, "Obsolete") {
		t.Fatal("personal text reached model or systemic fix lost", prompt)
	}
	response := M(call(t, s, "GET", "/api/v1/admin/settings", nil, 200).(map[string]any))
	if obj(response, "settings")["llm_prompt_corrections"] != nil {
		t.Fatal("obsolete personal settings exposed")
	}
}

func TestTaskFormalizationReceivesDeadlineFacts(t *testing.T) {
	s := testServer(t)
	var input M
	upstream := testModelServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		json.Unmarshal([]byte(str(body["messages"].([]any)[1].(map[string]any), "content")), &input)
		writeJSON(w, 200, M{"message": M{"content": `{"title":"Synthetic task","description":"","priority":"NORMAL","due_expression":null,"due_at":null}`}})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": upstream.URL}}}, 200)
	call(t, s, "POST", "/api/v1/tasks/from-text", M{"text": "Synthetic note: prepare a draft by Monday"}, 201)
	nearby, _ := input["nearby_dates"].([]any)
	if len(nearby) != 15 || input["workday_end"] == nil {
		t.Fatalf("formalization prompt facts are missing from input: %v", input)
	}
}

func TestFitRecordsHonoursObservedTokenRatio(t *testing.T) {
	records := []M{{"reference_id": "E1", "body": strings.Repeat("synthetic text ", 400)}}
	heavy := func(v any) int { content, _ := llmUserContent(v); return len(content) }
	packed := fitRecords(records, 1000, heavy)
	if len(packed) != 1 || heavy(packed) > 1000 {
		t.Fatalf("custom token measure was ignored: %d", heavy(packed))
	}
}

func TestCompactLLMInputDropsOnlyEmptyFields(t *testing.T) {
	input := M{"body": "Synthetic body", "summary": " ", "resources": []M{}, "gaps": []any{}, "author": nil,
		"flag": false, "count": 0, "existing": []M{}, "nested": M{"keep": []any{}}}
	got := compactLLMInput(input, "existing")
	for _, key := range []string{"body", "flag", "count", "existing", "nested"} {
		if _, ok := got[key]; !ok {
			t.Fatalf("%s was dropped: %v", key, got)
		}
	}
	for _, key := range []string{"summary", "resources", "gaps", "author"} {
		if _, ok := got[key]; ok {
			t.Fatalf("empty %s was kept: %v", key, got)
		}
	}
	if len(input) != 9 {
		t.Fatal("compaction changed the stored analysis input")
	}
}

func TestAnalysisWorkdayKeepsDeadlineFacts(t *testing.T) {
	now := time.Date(2026, 10, 23, 12, 0, 0, 0, time.UTC)
	calendar := M{"country": "RU", "workday_start": "10:00", "workday_end": "17:00", "daily_plan_time": "08:00", "auto_update": true,
		"weekend_due_policy": "previous_workday", "working_dates": []any{"2025-01-11", "2026-11-01"}, "non_working_dates": []any{"2027-05-01"}}
	got := analysisWorkday(calendar, now)
	if got["workday_end"] != "17:00" || got["country"] != "RU" || got["weekend_due_policy"] != "previous_workday" {
		t.Fatalf("deadline facts lost: %v", got)
	}
	if got["daily_plan_time"] != nil || got["auto_update"] != nil || got["non_working_dates"] != nil {
		t.Fatalf("irrelevant calendar fields kept: %v", got)
	}
	if dates, _ := got["working_dates"].([]string); len(dates) != 1 || dates[0] != "2026-11-01" {
		t.Fatalf("near exceptions not kept: %v", got["working_dates"])
	}
}
