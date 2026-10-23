package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
