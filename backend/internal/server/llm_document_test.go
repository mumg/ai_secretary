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
			calls, asked := 0, map[string]int{}
			_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"body": "Исходный факт.\n" + strings.Repeat("Нейтральные сведения. ", 200)}}, func(stage, prompt string, input any, schema string) (M, error) {
				calls++
				asked[stage]++
				if mode == "irreducible" {
					return nil, documentFailure("server too small")
				}
				switch stage {
				case "facts", "facts-again":
					quote := "Исходный факт."
					if mode == "fabricated_quote" {
						quote = "Нет в документе"
					}
					return M{"facts": []M{{"text": "Факт", "quotes": []string{quote}, "uncertain": false}}}, nil
				case "reconcile", "reconcile-again":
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
			// A rule-breaking answer is asked for once more, and no further.
			for stage, count := range asked {
				if strings.HasSuffix(stage, "-again") && count > 1 {
					t.Fatal("an invalid answer was asked for more than once more", stage, count)
				}
			}
		})
	}
	_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"id": "metadata-only"}}, func(string, string, any, string) (M, error) { t.Fatal("metadata was split"); return nil, nil })
	if !documentOverflowError(err) {
		t.Fatal(err)
	}
}

// A member that is not an ID of the batch refers to no fact. With every fact
// of the batch still covered, it is left out and the groups are used.
func TestDocumentOverflowLeavesOutUnknownMembers(t *testing.T) {
	body, paragraphs := documentConversation(3)
	_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"body": body}}, func(stage, prompt string, input any, schema string) (M, error) {
		switch stage {
		case "facts":
			return documentLineFacts(t, input, paragraphs, 30), nil
		case "reconcile":
			// One group of the facts, and a group of messages of the metadata.
			return M{"groups": []M{
				{"text": "Этапы и ответственные.", "members": []string{"F1", "F2", "F3", "msg-000"}},
				{"text": "Переписка из трёх сообщений.", "members": []string{"msg-001", "msg-002"}},
			}}, nil
		case "verify":
			m := documentTestObject(t, input)
			if facts := workflowRecords(m["facts"]); len(facts) != 3 || str(m, "proposed") != "Этапы и ответственные." {
				t.Fatal("a group without facts reached the check, or a fact was lost", string(workflowJSON(m["facts"])))
			}
			return M{"supported": true, "text": "Этапы подтверждены."}, nil
		case "final":
			return documentFinalAnswer(input), nil
		}
		return nil, errors.New("unexpected stage " + stage)
	}, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
}

// A model that slips once is asked for once more: the answer that keeps the
// rules is taken, and nothing of the first one remains. A generation that
// looped on repeating text is such a slip too.
func TestDocumentOverflowAsksOnceMoreForASlip(t *testing.T) {
	for _, stage := range []string{"facts", "reconcile", "digest-loop", "verify-unparsed"} {
		t.Run(stage, func(t *testing.T) {
			body, paragraphs := documentConversation(3)
			slips := 0
			_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"body": body}}, func(name, prompt string, input any, schema string) (M, error) {
				switch name {
				case "facts", "facts-again":
					if name == "facts" && stage == "facts" {
						slips++
						return M{"facts": []M{{"text": "Факт", "quotes": []string{"Цитаты нет в документе"}, "uncertain": false}}}, nil
					}
					return documentLineFacts(t, input, paragraphs, 30), nil
				case "reconcile", "reconcile-again":
					if name == "reconcile" && stage == "reconcile" {
						slips++
						return M{"groups": []M{{"text": "Факт", "members": []string{"F1", "invented"}}}}, nil
					}
					return documentTestGroup(t, input), nil
				case "digest", "digest-again":
					// The findings never fit the synthesis: it reads condensations.
					if name == "digest" && stage == "digest-loop" {
						slips++
						return nil, &llmFailure{message: "Генерация остановлена: модель зациклилась на повторении текста", repetition: true}
					}
					return M{"text": "Сжатие части."}, nil
				case "final":
					if stage == "digest-loop" && !boolean(workflowRecords(documentTestObject(t, input)["findings"])[0], "digested") {
						t.Fatal("the synthesis did not read the condensations")
					}
					return documentFinalAnswer(input), nil
				case "verify", "verify-again":
					if facts := workflowRecords(documentTestObject(t, input)["facts"]); len(facts) != len(paragraphs) {
						t.Fatal("notes of the slipped answer remained", len(facts))
					}
					if name == "verify" && stage == "verify-unparsed" {
						slips++
						return nil, &llmFailure{message: "Ответ модели не является JSON", unparsed: true}
					}
					return M{"supported": true, "text": strings.Repeat("Этап подтверждён исходной репликой. ", 60)}, nil
				}
				return nil, errors.New("unexpected stage " + name)
			}, map[string]int{"digest-loop": 2048}[stage])
			if err != nil || slips != 1 {
				t.Fatal("a single slip was not asked for once more", err, slips)
			}
		})
	}
}

func TestDocumentOverflowHierarchicalNotes(t *testing.T) {
	body := strings.Repeat("Нейтральные сведения для проверки объединения.\n", 500)
	reductions, verifications := 0, 0
	// The server of this test refuses on its own terms: its window is not what
	// divides the joint check here.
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
			// The originals of every merged note are read together, each part
			// of the source once instead of once per quotation.
			covered := 0
			for _, excerpt := range workflowRecords(m["excerpts"]) {
				covered += len([]rune(str(excerpt, "text")))
			}
			if covered < len([]rune(body))*9/10 {
				t.Fatal("hierarchical merge lost evidence", covered)
			}
			return M{"supported": false, "text": "Решение не подтверждено."}, nil
		case "final":
			return M{"answer": "Нет подтверждённого решения."}, nil
		}
		return nil, errors.New("unexpected stage")
	}, 1<<20)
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
				writeJSON(w, 504, M{"error": "synthetic gateway timeout"})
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
		_, e := q.configuredLLM(AnalysisRequest{Prompt: "Проверь документ", Input: M{"body": body, "current_datetime": "2026-01-01T10:00:00Z"}, Language: "ru", Retry: AnalysisRetry{Kind: RetryEvent, ID: id}}, cfg)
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
		answer, e := q.configuredLLM(AnalysisRequest{Prompt: "Проверь документ", Input: M{"body": body, "current_datetime": "2026-01-01T10:05:00Z"}, Language: "ru", Retry: AnalysisRetry{Kind: RetryEvent, ID: id}}, cfg)
		if e != nil || str(answer, "answer") != "Завершено" {
			t.Error(answer, e)
		}
		return true
	})
	if err != nil || facts != firstFacts || facts < 2 {
		t.Fatal("completed fragments did not resume", err, firstFacts, facts)
	}
	_, err = s.job(context.Background(), func(q *request) bool {
		_, e := q.configuredLLM(AnalysisRequest{Prompt: "Проверь документ", Input: M{"body": body + "\nНовые сведения.", "current_datetime": "2026-01-01T10:05:00Z"}, Language: "ru", Retry: AnalysisRetry{Kind: RetryEvent, ID: id}}, cfg)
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
		_, e := q.configuredLLM(AnalysisRequest{Prompt: "Проверь поручения", Input: M{"body": "Проверка согласована.", "existing_delegations": []M{{"id": allowed}}}, Schema: "MeetingDelegationAnalysis"}, q.llmConfig())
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

// documentConversation is a document of distinct lines.
func documentConversation(lines int) (string, []string) {
	paragraphs := make([]string, 0, lines)
	for i := 0; i < lines; i++ {
		paragraphs = append(paragraphs, fmt.Sprintf("Реплика %02d. Участник %d сообщает: этап %d начинается %d числа, ответственный — участник %d. %s",
			i+1, i%3+1, i+1, 1+i%27, (i+2)%3+1, strings.Repeat("Подробности учебного этапа без решений. ", 12)))
	}
	return strings.Join(paragraphs, "\n"), paragraphs
}

// documentLineFacts returns one fact for each beginning of a paragraph the
// fragment contains, quoting it.
func documentLineFacts(t *testing.T, input any, paragraphs []string, quoteRunes int) M {
	t.Helper()
	facts := []M{}
	fragment := str(obj(documentTestObject(t, input), "fragment"), "text")
	for i, paragraph := range paragraphs {
		if quote := string([]rune(paragraph)[:quoteRunes]); strings.Contains(fragment, quote) {
			facts = append(facts, M{"text": fmt.Sprintf("Факт %d.", i+1), "quotes": []string{quote}, "uncertain": false})
		}
	}
	return M{"facts": facts}
}

// documentFinalAnswer is the answer of the final stage of the pipeline tests.
func documentFinalAnswer(input any) M {
	return M{"answer": "Сводка."}
}

// Overlapping and adjacent quotations of one source are read once in a joint
// check, not once per quotation.
func TestDocumentOverflowMergesQuotationRanges(t *testing.T) {
	body, paragraphs := documentConversation(4)
	source := []rune(body)
	verifyCalls := 0
	_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"body": body}}, func(stage, prompt string, input any, schema string) (M, error) {
		switch stage {
		case "facts":
			return documentLineFacts(t, input, paragraphs, 30), nil
		case "reconcile":
			return documentTestGroup(t, input), nil
		case "verify":
			verifyCalls++
			excerpts := workflowRecords(documentTestObject(t, input)["excerpts"])
			total, previousEnd := 0, -1
			for _, excerpt := range excerpts {
				start, end := int(num(excerpt, "start")), int(num(excerpt, "end"))
				if start < previousEnd || str(excerpt, "text") != string(source[start:end]) {
					t.Fatal("a part of the source is read twice, or an excerpt is not the original", start, end, previousEnd)
				}
				previousEnd, total = end, total+end-start
			}
			if total > len(source)+2*160*len(excerpts) {
				t.Fatal("quotations were repeated instead of merged", total, len(source))
			}
			return M{"supported": true, "text": "Этапы подтверждены."}, nil
		case "final":
			return documentFinalAnswer(input), nil
		}
		return nil, errors.New("unexpected stage " + stage)
	}, 1<<20)
	if err != nil || verifyCalls != 1 {
		t.Fatal(err, verifyCalls)
	}
}

// A joint check the server refuses is made again in smaller parts, and a check
// the estimate already knows too large is divided without a refusal. Every
// fact is checked exactly once, against its own original.
func TestDocumentOverflowDividesJointCheck(t *testing.T) {
	for _, mode := range []string{"refused", "estimated"} {
		t.Run(mode, func(t *testing.T) {
			body, paragraphs := documentConversation(8)
			// The facts quote the beginnings of their lines. The server of the
			// refused mode keeps about four facts with their originals in its
			// window; the estimated mode keeps any check and is divided by the
			// estimate alone.
			window, excerptLimit := 1<<20, 1500
			if mode == "estimated" {
				window, excerptLimit = 1024, 1<<30
			}
			verifyCalls, refusals, produced := 0, 0, 0
			seen := map[string]int{}
			_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"body": body}}, func(stage, prompt string, input any, schema string) (M, error) {
				switch stage {
				case "facts":
					facts := documentLineFacts(t, input, paragraphs, 120)
					produced += len(workflowRecords(facts["facts"]))
					return facts, nil
				case "reconcile":
					return documentTestGroup(t, input), nil
				case "verify":
					m := documentTestObject(t, input)
					if len(workflowJSON(m["excerpts"])) > excerptLimit {
						refusals++
						return nil, documentFailure("synthetic overflow")
					}
					verifyCalls++
					for _, fact := range workflowRecords(m["facts"]) {
						seen[str(fact, "id")]++
					}
					return M{"supported": true, "text": "Часть сведений подтверждена."}, nil
				case "digest":
					// The checked parts quote their lines: the synthesis reads
					// their condensations.
					return M{"text": "Сжатие части."}, nil
				case "final":
					return documentFinalAnswer(input), nil
				}
				return nil, errors.New("unexpected stage " + stage)
			}, window)
			if err != nil || verifyCalls < 2 {
				t.Fatal("the joint check was not divided", err, verifyCalls)
			}
			if (mode == "estimated") != (refusals == 0) {
				t.Fatal("division by refusal and division by estimate were confused", refusals)
			}
			if len(seen) != produced {
				t.Fatal("facts of the document were lost", len(seen), produced)
			}
			for id, count := range seen {
				if count != 1 {
					t.Fatal("a fact was checked twice or skipped", id, count)
				}
			}
		})
	}
}

// documentTwoGroups reconciles the notes into two groups, the earlier and the
// later half.
func documentTwoGroups(t *testing.T, input any) M {
	t.Helper()
	ids := []string{}
	for _, item := range workflowRecords(documentTestObject(t, input)["notes"]) {
		ids = append(ids, str(item, "id"))
	}
	half := len(ids) / 2
	return M{"groups": []M{
		{"text": "Первая половина сведений требует проверки.", "members": ids[:max(half, 1)]},
		{"text": "Вторая половина сведений требует проверки.", "members": ids[max(half, 1):]},
	}}
}

// Checked findings that do not fit the final synthesis are condensed part by
// part, and the synthesis reads the condensations. Condensations that do not
// fit fail instead of being cut.
func TestDocumentOverflowCondensesFindingsForFinal(t *testing.T) {
	body, paragraphs := documentConversation(8)
	// The server takes a synthesis of the condensations, but neither the two
	// checked findings nor both condensations in one part.
	const finalLimit, partLimit = 700, 500
	digests, finalDigested := 0, false
	_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"body": body}}, func(stage, prompt string, input any, schema string) (M, error) {
		switch stage {
		case "facts":
			return documentLineFacts(t, input, paragraphs, 30), nil
		case "reconcile":
			return documentTwoGroups(t, input), nil
		case "verify":
			return M{"supported": true, "text": "Этап подтверждён исходной репликой."}, nil
		case "digest":
			findings := workflowRecords(documentTestObject(t, input)["findings"])
			if len(workflowJSON(findings)) > partLimit {
				return nil, documentFailure("synthetic overflow")
			}
			for _, finding := range findings {
				for _, ref := range workflowRecords(finding["evidence"]) {
					if _, quoted := ref["quote"]; quoted {
						t.Fatal("a condensation was given the text of quotations")
					}
				}
			}
			digests++
			return M{"text": "Сжатие части: этапы и ответственные подтверждены."}, nil
		case "final":
			findings := workflowRecords(documentTestObject(t, input)["findings"])
			if len(workflowJSON(findings)) > finalLimit {
				return nil, documentFailure("synthetic overflow")
			}
			finalDigested = len(findings) > 0
			for _, finding := range findings {
				finalDigested = finalDigested && boolean(finding, "digested") && boolean(finding, "supported")
			}
			return documentFinalAnswer(input), nil
		}
		return nil, errors.New("unexpected stage " + stage)
	}, 1<<20)
	if err != nil || digests < 2 || !finalDigested {
		t.Fatal("the findings were not condensed for the final synthesis", err, digests, finalDigested)
	}

	// A synthesis that takes nothing: one finding is condensed once, then the
	// pipeline fails explicitly instead of condensing condensations.
	digests = 0
	_, err = analyzeOverflowDocument(AnalysisRequest{Input: M{"body": paragraphs[0]}}, func(stage, prompt string, input any, schema string) (M, error) {
		switch stage {
		case "facts":
			return documentLineFacts(t, input, paragraphs[:1], 30), nil
		case "reconcile":
			return documentTestGroup(t, input), nil
		case "verify":
			return M{"supported": true, "text": "Этап подтверждён."}, nil
		case "digest":
			digests++
			return M{"text": "Сжатие единственного вывода."}, nil
		case "final":
			return nil, documentFailure("synthetic overflow")
		}
		return nil, errors.New("unexpected stage " + stage)
	}, 1<<20)
	if err == nil || !strings.Contains(err.Error(), "не помещаются") || digests != 1 {
		t.Fatal("a final synthesis that takes nothing did not fail after one condensation", err, digests)
	}
}

// The estimate divides a stage ahead of a refusal only while the metadata
// leaves it room to judge. With metadata that fill the estimate, a part is
// sent and divided only when the server refuses it, as before the estimate.
func TestDocumentOverflowLetsTheServerDecideUnderHeavyMetadata(t *testing.T) {
	body, paragraphs := documentConversation(8)
	// Metadata that are not a document and are never divided.
	metadata := strings.Repeat("Запись справочника учебного проекта без решений. ", 900)
	if llmTokenSize(metadata) <= documentStageLimit(0)/2 {
		t.Fatal("the fixture must fill the estimate with metadata", llmTokenSize(metadata))
	}
	refusals, calls := 0, 0
	_, err := analyzeOverflowDocument(AnalysisRequest{Input: M{"body": body, "directory": metadata}}, func(stage, prompt string, input any, schema string) (M, error) {
		switch stage {
		case "facts":
			calls++
			fragment := str(obj(documentTestObject(t, input), "fragment"), "text")
			if len([]rune(fragment)) > 2200 {
				refusals++
				return nil, documentFailure("synthetic overflow")
			}
			return documentLineFacts(t, input, paragraphs, 30), nil
		case "reconcile":
			return documentTestGroup(t, input), nil
		case "verify":
			return M{"supported": true, "text": "Этап подтверждён."}, nil
		case "final":
			return documentFinalAnswer(input), nil
		}
		return nil, errors.New("unexpected stage " + stage)
	})
	if err != nil || refusals == 0 || calls > 8 {
		t.Fatal("the estimate divided the document instead of the server", err, refusals, calls)
	}
}

// One stage keeps within three fourths of the window the server is known to
// keep; without a known window it keeps to the default context.
func TestDocumentStageBudget(t *testing.T) {
	if documentStageLimit(196608) != 147456 || documentStageLimit(0) != documentStageLimit(documentDefaultWindow) || documentStageLimit(8192) != 6144 {
		t.Fatal("stage limit does not follow the window", documentStageLimit(196608))
	}
	s := &Server{}
	q := &request{server: s}
	if q.documentWindow(M{"provider": "openai_compatible", "base_url": "https://synthetic.invalid/v1", "model": "synthetic", "server_context_length": 32768}) != 32768 {
		t.Fatal("the number set for the connection was not used")
	}
	cfg := M{"provider": "openai_compatible", "base_url": "https://synthetic.invalid/v1", "model": "synthetic"}
	s.llmChatBudgets.Store(llmBudgetKey(cfg), M{"budget": 196608, "source": "server_metadata", "known": true})
	if q.documentWindow(cfg) != 196608 {
		t.Fatal("the window read from the server was not used")
	}
	s.llmChatBudgets.Store(llmBudgetKey(cfg), M{"budget": 4096, "source": "provider_refusal", "known": false})
	if q.documentWindow(cfg) != 0 {
		t.Fatal("a halved guess was taken for a window")
	}
	if (&request{server: &Server{}}).documentWindow(M{"provider": "llama_cpp", "context_length": 32768}) != 32768 {
		t.Fatal("the configured context of a built-in model was not used")
	}
}
