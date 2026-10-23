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

func TestNonDefaultConnectionAppliesPromptCorrections(t *testing.T) {
	s := testServer(t)
	var systems []string
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body M
		json.NewDecoder(r.Body).Decode(&body)
		systems = append(systems, str(body["messages"].([]any)[0].(map[string]any), "content"))
		writeJSON(w, 200, M{"choices": []M{{"message": M{"content": "Synthetic answer"}}}})
	}))
	defer upstream.Close()
	connection := routingConnection(t, s, "Routed", "openai_compatible", upstream.URL, "routed-model", "", M{})
	routingSteps(t, s, "archive_answer", M{}, M{"connection_id": connection["id"], "settings": M{}})
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm_prompt_corrections": M{"archive_answer": "Synthetic permanent rule"}}}, 200)
	ctx := context.Background()
	for _, row := range []struct{ model, text string }{{"routed-model", "Synthetic matching rule"}, {"other-model", "Synthetic foreign rule"}} {
		if _, err := s.Pool.Exec(ctx, `INSERT INTO llm_temporary_corrections(correction_id,scope,request_type,rule_text,model,template_revision,personal_correction_hash,status)
			VALUES($1,'individual','archive_answer',$2,$3,$4,$5,'active')`, store.UUID(), row.text, row.model, llmPromptTemplateRevision, correctionHash("Synthetic permanent rule")); err != nil {
			t.Fatal(err)
		}
	}
	signature := func() string {
		var value string
		s.job(ctx, func(q *request) bool { value = q.llmRoutingSignature("archive_answer"); return false })
		return value
	}
	before := signature()
	if _, err := runRoutedLLM(t, s, "archive_answer"); err != nil {
		t.Fatal(err)
	}
	system := systems[len(systems)-1]
	if !strings.Contains(system, "Synthetic permanent rule") || !strings.Contains(system, "Synthetic matching rule") || strings.Contains(system, "Synthetic foreign rule") {
		t.Fatalf("connection corrections were not applied: %s", system)
	}
	var active int
	if err := s.Pool.QueryRow(ctx, "SELECT count(*) FROM llm_temporary_corrections WHERE status='active'").Scan(&active); err != nil || active != 2 {
		t.Fatalf("a routed request changed correction statuses: %d %v", active, err)
	}
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm_prompt_corrections": M{"archive_answer": "Synthetic changed rule"}}}, 200)
	if signature() == before {
		t.Fatal("changed correction kept the routing signature of saved checkpoints")
	}
	if _, err := runRoutedLLM(t, s, "archive_answer"); err != nil {
		t.Fatal(err)
	}
	if system := systems[len(systems)-1]; !strings.Contains(system, "Synthetic changed rule") || strings.Contains(system, "Synthetic matching rule") {
		t.Fatalf("temporary correction approved for other personal instructions was applied: %s", system)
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
