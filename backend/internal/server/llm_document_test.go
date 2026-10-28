package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func documentTestObject(t *testing.T, v any) M {
	t.Helper()
	var m M
	if e := json.Unmarshal(must(json.Marshal(v)), &m); e != nil {
		t.Fatal(e)
	}
	return m
}
func documentTestGroup(t *testing.T, input any) M {
	t.Helper()
	m := documentTestObject(t, input)
	ids := []string{}
	for _, item := range m["notes"].([]any) {
		ids = append(ids, str(M(item.(map[string]any)), "id"))
	}
	return M{"groups": []M{{"text": "Предложение и последующее решение требуют совместной проверки.", "members": ids}}}
}

func TestDocumentOverflowCrossBoundaryDecision(t *testing.T) {
	proposal := "Участник А: предлагаю запустить проект Кедр."
	decision := "Участник Б: прежнее предложение отклонено, проект Кедр отменяем."
	body := proposal + "\n" + strings.Repeat("Обсуждение технических деталей без решений.\n", 300) + decision
	input := M{"body": body, "record_id": json.Number("9007199254740993")}
	covered := make([]bool, len([]rune(body)))
	verified, final := false, false
	result, err := analyzeOverflowDocument(AnalysisRequest{Prompt: "Определи принятые решения", Input: input}, func(stage, prompt string, input any, schema string) (M, error) {
		m := documentTestObject(t, input)
		switch stage {
		case "facts":
			text := str(obj(m, "fragment"), "text")
			if len([]rune(text)) > 1800 {
				return nil, documentFailure("synthetic server overflow")
			}
			start := int(num(m, "start"))
			for i := range []rune(text) {
				covered[start+i] = true
			}
			facts := []M{}
			for _, quote := range []string{proposal, decision} {
				if strings.Contains(text, quote) {
					facts = append(facts, M{"text": quote, "quotes": []string{quote}, "uncertain": false})
				}
			}
			return M{"facts": facts}, nil
		case "reconcile":
			return documentTestGroup(t, input), nil
		case "verify":
			raw := string(workflowJSON(m["excerpts"]))
			if !strings.Contains(raw, proposal) || !strings.Contains(raw, decision) {
				t.Fatal("distant originals were not reread together", raw)
			}
			verified = true
			return M{"supported": true, "text": "Проект Кедр отменён; первоначальное предложение не принято."}, nil
		case "final":
			final = true
			if !verified || !strings.Contains(string(workflowJSON(input)), "отменён") {
				t.Fatal("final bypassed verification")
			}
			if !strings.Contains(string(workflowJSON(input)), "9007199254740993") {
				t.Fatal("large identifier was corrupted")
			}
			return M{"answer": "Проект Кедр отменён."}, nil
		default:
			t.Fatal(stage)
		}
		return nil, nil
	})
	if err != nil || str(result, "answer") != "Проект Кедр отменён." || !final {
		t.Fatal(result, err)
	}
	for i, ok := range covered {
		if !ok {
			t.Fatalf("source rune %d was not scanned", i)
		}
	}
	if str(input, "body") != body {
		t.Fatal("original input mutated")
	}
}

func TestDocumentOverflowEvidenceAndCoverageGuards(t *testing.T) {
	for _, mode := range []string{"fabricated_quote", "missing_member", "unknown_member", "irreducible"} {
		t.Run(mode, func(t *testing.T) {
			calls := 0
			_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"body": "Исходный факт.\n" + strings.Repeat("Нейтральные сведения. ", 200)}}, func(stage, prompt string, input any, schema string) (M, error) {
				calls++
				if mode == "irreducible" {
					return nil, documentFailure("server too small")
				}
				switch stage {
				case "facts":
					quote := "Исходный факт."
					if mode == "fabricated_quote" {
						quote = "Нет в документе"
					}
					return M{"facts": []M{{"text": "Факт", "quotes": []string{quote}, "uncertain": false}}}, nil
				case "reconcile":
					if mode == "unknown_member" {
						return M{"groups": []M{{"text": "Факт", "members": []string{"invented"}}}}, nil
					}
					return M{"groups": []M{}}, nil
				default:
					t.Fatal("invalid evidence reached final", stage)
				}
				return nil, nil
			})
			if err == nil || calls > documentCallLimit {
				t.Fatal("invalid/partial result accepted or unbounded", err, calls)
			}
		})
	}
	_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"id": "metadata-only"}}, func(string, string, any, string) (M, error) { t.Fatal("metadata was split"); return nil, nil })
	if !documentOverflowError(err) {
		t.Fatal(err)
	}
}

func TestDocumentOverflowHierarchicalNotes(t *testing.T) {
	body := strings.Repeat("Нейтральные сведения для проверки объединения.\n", 500)
	reductions, verifications := 0, 0
	_, err := analyzeOverflowDocument(AnalysisRequest{Input: body}, func(stage, prompt string, input any, schema string) (M, error) {
		m := documentTestObject(t, input)
		switch stage {
		case "facts":
			text := str(obj(m, "fragment"), "text")
			if len([]rune(text)) > 1200 {
				return nil, documentFailure("overflow")
			}
			return M{"facts": []M{{"text": strings.Repeat("Сведения. ", 80), "quotes": []string{"Нейтральные сведения"}, "uncertain": true}}}, nil
		case "reconcile":
			if len(m["notes"].([]any)) > 4 {
				return nil, documentFailure("overflow")
			}
			reductions++
			return documentTestGroup(t, input), nil
		case "verify":
			verifications++
			if len(m["excerpts"].([]any)) < 10 {
				t.Fatal("hierarchical merge lost evidence")
			}
			return M{"supported": false, "text": "Решение не подтверждено."}, nil
		case "final":
			return M{"answer": "Нет подтверждённого решения."}, nil
		}
		return nil, errors.New("unexpected stage")
	})
	if err != nil || reductions < 2 || verifications != 1 {
		t.Fatal(err, reductions, verifications)
	}
}

func TestDocumentOverflowProviderAndCheckpoint(t *testing.T) {
	s := testServer(t)
	body := "Начало.\n"
	for i := 0; i < 500; i++ {
		body += fmt.Sprintf("Пункт %04d. Нейтральное обсуждение.\n", i)
	}
	body += "Итог: проект отменён."
	facts, failed := 0, false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		if obj(payload, "options")["num_ctx"] != nil || payload["truncate"] != false || payload["shift"] != false {
			t.Error("allocation changed or truncation allowed")
		}
		messages := payload["messages"].([]any)
		prompt := str(M(messages[0].(map[string]any)), "content")
		raw := str(M(messages[len(messages)-1].(map[string]any)), "content")
		var input M
		_ = json.Unmarshal([]byte(raw), &input)
		var value M
		switch {
		case strings.HasPrefix(prompt, documentFactsPrompt):
			facts++
			fragment := []rune(str(obj(input, "fragment"), "text"))
			quote := string(fragment[:min(64, len(fragment))])
			value = M{"facts": []M{{"text": "Сведения фрагмента", "quotes": []string{quote}, "uncertain": true}}}
		case strings.HasPrefix(prompt, documentGroupsPrompt):
			if !failed {
				failed = true
				writeJSON(w, 503, M{"error": "synthetic unavailable"})
				return
			}
			value = documentTestGroup(t, input)
		case strings.HasPrefix(prompt, documentVerifyPrompt):
			value = M{"supported": false, "text": "Нет подтверждённого решения."}
		case strings.HasPrefix(prompt, documentFinalPrompt):
			value = M{"answer": "Завершено"}
		default:
			writeJSON(w, 400, M{"error": "maximum context length exceeded"})
			return
		}
		content := string(workflowJSON(value))
		if strings.HasPrefix(prompt, documentFinalPrompt) {
			content = "Завершено"
		}
		writeJSON(w, 200, M{"message": M{"content": content}, "done": true})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL}}}, 200)
	id := analysisScopeID("synthetic", body)
	cfg := M{}
	_, err := s.job(context.Background(), func(q *request) bool {
		cfg = q.llmConfig()
		cfg["explicit_cascade"] = true
		_, e := q.configuredLLM(AnalysisRequest{Prompt: "Проверь документ", Input: M{"body": body, "current_datetime": "2026-01-01T10:00:00Z"}, Language: "ru", Retry: AnalysisRetry{Kind: RetryEvent, ID: id}}, cfg, false)
		if e == nil {
			t.Error("synthetic failure must interrupt")
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	firstFacts := facts
	_, err = s.job(context.Background(), func(q *request) bool {
		answer, e := q.configuredLLM(AnalysisRequest{Prompt: "Проверь документ", Input: M{"body": body, "current_datetime": "2026-01-01T10:05:00Z"}, Language: "ru", Retry: AnalysisRetry{Kind: RetryEvent, ID: id}}, cfg, false)
		if e != nil || str(answer, "answer") != "Завершено" {
			t.Error(answer, e)
		}
		return true
	})
	if err != nil || facts != firstFacts || facts < 2 {
		t.Fatal("completed fragments did not resume", err, firstFacts, facts)
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		_, e := q.configuredLLM(AnalysisRequest{Prompt: "Проверь документ", Input: M{"body": body + "\nНовые сведения.", "current_datetime": "2026-01-01T10:05:00Z"}, Language: "ru", Retry: AnalysisRetry{Kind: RetryEvent, ID: id}}, cfg, false)
		if e != nil {
			t.Error(e)
		}
		return true
	})
	if err != nil || facts == firstFacts {
		t.Fatal("changed source reused stale checkpoints", err, facts)
	}

}

func TestDocumentOverflowOverlapAtBoundary(t *testing.T) {
	quote := "Участник В: согласовано выполнить проверку после обновления."
	body := strings.Repeat("я", 880) + "\n" + quote + "\n" + strings.Repeat("ю", 900)
	found := false
	_, err := analyzeOverflowDocument(AnalysisRequest{Input: body}, func(stage, prompt string, input any, schema string) (M, error) {
		m := documentTestObject(t, input)
		switch stage {
		case "facts":
			text := str(obj(m, "fragment"), "text")
			if len([]rune(text)) > 1150 {
				return nil, documentFailure("overflow")
			}
			facts := []M{}
			if strings.Contains(text, quote) {
				found = true
				facts = append(facts, M{"text": "Условное согласование", "quotes": []string{quote}, "uncertain": false})
			}
			return M{"facts": facts}, nil
		case "reconcile":
			return documentTestGroup(t, input), nil
		case "verify":
			if !strings.Contains(string(workflowJSON(input)), quote) {
				t.Fatal("boundary evidence missing")
			}
			return M{"supported": true, "text": "Проверка согласована после обновления."}, nil
		case "final":
			return M{"answer": "Проверка после обновления."}, nil
		}
		return nil, errors.New("unexpected stage")
	})
	if err != nil || !found {
		t.Fatal("overlap lost a statement at a split boundary", err)
	}
}

func TestDocumentOverflowPreservesDomainReferences(t *testing.T) {
	s := testServer(t)
	const allowed = "00000000-0000-4000-8000-000000000001"
	final := false
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		check(json.NewDecoder(r.Body).Decode(&payload))
		messages := payload["messages"].([]any)
		prompt := str(M(messages[0].(map[string]any)), "content")
		var input M
		check(json.Unmarshal([]byte(str(M(messages[len(messages)-1].(map[string]any)), "content")), &input))
		result := M{}
		switch {
		case strings.HasPrefix(prompt, documentFactsPrompt):
			result = M{"facts": []M{{"text": "Проверка согласована", "quotes": []string{"Проверка согласована."}, "uncertain": false}}}
		case strings.HasPrefix(prompt, documentGroupsPrompt):
			result = documentTestGroup(t, input)
		case strings.HasPrefix(prompt, documentVerifyPrompt):
			result = M{"supported": true, "text": "Проверка согласована."}
		case strings.HasPrefix(prompt, documentFinalPrompt):
			final = true
			schema := string(workflowJSON(payload["format"]))
			if !strings.Contains(schema, allowed) {
				t.Error("synthesis lost domain reference constraints", schema)
			}
			if !strings.Contains(string(workflowJSON(input)), "Проверка согласована.") {
				t.Error("final synthesis has no verbatim source evidence")
			}
			result = M{"items": []M{}}
		default:
			writeJSON(w, 400, M{"error": "context length exceeded"})
			return
		}
		writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(result))}, "done": true})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL}}}, 200)
	_, err := s.job(context.Background(), func(q *request) bool {
		_, e := q.configuredLLM(AnalysisRequest{Prompt: "Проверь поручения", Input: M{"body": "Проверка согласована.", "existing_delegations": []M{{"id": allowed}}}, Schema: "MeetingDelegationAnalysis"}, q.llmConfig(), false)
		if e != nil {
			t.Error(e)
		}
		return true
	})
	if err != nil || !final {
		t.Fatal("domain synthesis failed", err)
	}
}

func TestDocumentSourcesIncludesAttachmentsAndPreservesMetadata(t *testing.T) {
	input := M{"body": "Текст документа.", "attachments_text": []string{"Первое вложение.", "Второе вложение."}, "prompt": "Инструкции не разделять.", "record_id": json.Number("9007199254740993")}
	original := string(workflowJSON(input))
	metadata, sources, err := documentSources(input)
	if err != nil || len(sources) != 3 {
		t.Fatal("attachment documents were not separated", sources, err)
	}
	encoded := string(workflowJSON(metadata))
	for _, source := range sources {
		if strings.Contains(encoded, source.Text) {
			t.Fatal("source remained in shared metadata", source.Path)
		}
	}
	if !strings.Contains(encoded, "9007199254740993") || !strings.Contains(encoded, "Инструкции не разделять.") {
		t.Fatal("metadata changed", encoded)
	}
	if string(workflowJSON(input)) != original {
		t.Fatal("source input mutated")
	}
}

func TestDocumentFactsAtCapacityAreSplit(t *testing.T) {
	scans := 0
	_, err := analyzeOverflowDocument(AnalysisRequest{Input: strings.Repeat("я", 2000)}, func(stage, prompt string, input any, schema string) (M, error) {
		m := documentTestObject(t, input)
		switch stage {
		case "facts":
			scans++
			text := str(obj(m, "fragment"), "text")
			if len([]rune(text)) > 1000 {
				facts := make([]M, 64)
				for i := range facts {
					facts[i] = M{"text": "Saturated list must be discarded", "quotes": []string{"я"}, "uncertain": true}
				}
				return M{"facts": facts}, nil
			}
			return M{"facts": []M{{"text": "Проверенный фрагмент", "quotes": []string{text}, "uncertain": true}}}, nil
		case "reconcile":
			if strings.Contains(string(workflowJSON(input)), "Saturated list must be discarded") {
				t.Fatal("saturated extraction was accepted")
			}
			return documentTestGroup(t, input), nil
		case "verify":
			return M{"supported": false, "text": "Подтверждённых решений нет."}, nil
		case "final":
			return M{"answer": "Подтверждённых решений нет."}, nil
		}
		return nil, errors.New("unexpected stage")
	})
	if err != nil || scans < 3 {
		t.Fatal("fact-list capacity silently lost content", scans, err)
	}
}
