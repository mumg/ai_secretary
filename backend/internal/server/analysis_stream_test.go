package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStreamedAnalysisResumesSavedPartialJSON(t *testing.T) {
	draft := ""
	calls := 0
	call := func(prompt string, input any, schema string, progress func(string), purpose string) (M, error) {
		calls++
		if calls == 1 {
			if schema != "RelevantReferenceSelection" || purpose != "archive_reference_selection" {
				t.Fatal("first call lost its schema or purpose")
			}
			progress(`{"reference_ids":["E1"`)
			return nil, &llmFailure{message: "Модель вернула HTTP 504"}
		}
		if schema != "" || !strings.Contains(prompt, "Продолжи") ||
			!strings.Contains(str(input.(M), "generated_tail"), `{"reference_ids":["E1"`) {
			t.Fatal("continuation omitted the saved context")
		}
		progress(`]}`)
		return M{"answer": `]}`}, nil
	}
	answer, err := resumeAnalysisStream("Выбери ссылки", M{"question": "Вымышленный вопрос"},
		"RelevantReferenceSelection", "archive_reference_selection", draft,
		func(partial string) error { draft = partial; return nil }, call)
	if err != nil || calls != 2 || strings.Join(stringsArray(answer["reference_ids"]), ",") != "E1" {
		t.Fatalf("stream did not resume: calls=%d answer=%v error=%v", calls, answer, err)
	}
	if draft != `{"reference_ids":["E1"]}` {
		t.Fatalf("partial draft was not preserved: %q", draft)
	}
}

func TestStreamedAnalysisCanResumeAfterAnotherRun(t *testing.T) {
	draft := `Часть исходного ответа. `
	answer, err := resumeAnalysisStream("Сделай вывод", M{"text": "Нейтральные данные"}, "", "message_analysis_notes", draft,
		func(partial string) error { draft = partial; return nil },
		func(_ string, input any, schema string, progress func(string), _ string) (M, error) {
			if schema != "" || !strings.Contains(str(input.(M), "generated_tail"), "Часть исходного") {
				t.Fatal("saved draft was not supplied")
			}
			progress("Заключение.")
			return M{"answer": "Заключение."}, nil
		})
	if err != nil || str(answer, "answer") != "Часть исходного ответа. Заключение." {
		t.Fatalf("saved draft was not completed: %v %v", answer, err)
	}
}

func TestStreamedAnalysisContinuesAfterTokenLimit(t *testing.T) {
	var draft string
	calls := 0
	answer, err := resumeAnalysisStream("Сделай вывод", M{"text": "Вымышленный проект"}, "", "message_analysis_notes", draft,
		func(partial string) error { draft = partial; return nil },
		func(_ string, _ any, _ string, progress func(string), _ string) (M, error) {
			calls++
			if calls == 1 {
				progress("Первая часть. ")
				return nil, &llmFailure{message: "Ответ модели обрезан по лимиту токенов", tokenLimit: true}
			}
			progress("Вторая часть.")
			return M{"answer": "Вторая часть."}, nil
		})
	if err != nil || calls != 2 || str(answer, "answer") != "Первая часть. Вторая часть." {
		t.Fatalf("token-limited stream was not continued: calls=%d answer=%v error=%v", calls, answer, err)
	}
}

func TestLLMProgressKeepsPartialOnLimitAndInterruptedStream(t *testing.T) {
	for _, ending := range []string{"length", "interrupted"} {
		t.Run(ending, func(t *testing.T) {
			s := testServer(t)
			calls := 0
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls++
				w.Header().Set("Content-Type", "text/event-stream")
				fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{\"content\":\"Первая часть. \"}}]}\n\n")
				if ending == "length" {
					fmt.Fprint(w, "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"length\"}]}\n\n")
				}
			}))
			defer upstream.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "openai", "base_url": upstream.URL}}}, 200)
			_, jobErr := s.job(context.Background(), func(q *request) bool {
				partial := ""
				_, err := q.llmProgress("Выпиши тезис", M{"text": "Вымышленный текст"}, "", nil,
					func(s string) { partial = s }, "message_analysis_notes")
				var failure *llmFailure
				if !errors.As(err, &failure) || partial != "Первая часть. " ||
					(ending == "length" && !failure.tokenLimit) ||
					(ending == "interrupted" && !modelTimedOut(err)) {
					t.Errorf("partial stream not retained: error=%v partial=%q", err, partial)
				}
				return true
			})
			if jobErr != nil || calls != 1 {
				t.Fatalf("stream request failed or restarted: error=%v calls=%d", jobErr, calls)
			}
		})
	}
}

func TestStreamedJSONContinuationRecoversCompleteOrMalformedRestart(t *testing.T) {
	for _, malformed := range []bool{false, true} {
		t.Run(fmt.Sprint(malformed), func(t *testing.T) {
			draft := `{"reference_ids":["old"`
			calls := 0
			answer, err := resumeAnalysisStream("Выбери ссылки", M{"question": "Вымышленный вопрос"}, "RelevantReferenceSelection", "archive_reference_selection", draft,
				func(s string) error { draft = s; return nil },
				func(_ string, input any, schema string, progress func(string), _ string) (M, error) {
					calls++
					if calls == 1 {
						segment := `{"reference_ids":["E1"]}`
						if malformed {
							segment = `broken]}`
						}
						progress(segment)
						return M{"answer": segment}, nil
					}
					if schema != "RelevantReferenceSelection" || str(input.(M), "question") != "Вымышленный вопрос" {
						t.Fatal("fresh retry lost source or schema")
					}
					return M{"reference_ids": []any{"E1"}}, nil
				})
			expectedCalls := 1
			if malformed {
				expectedCalls = 2
			}
			if err != nil || calls != expectedCalls || strings.Join(stringsArray(answer["reference_ids"]), ",") != "E1" {
				t.Fatalf("JSON recovery failed: calls=%d err=%v", calls, err)
			}
		})
	}
}

func TestStreamedAnalysisStopsTerminalContinuation(t *testing.T) {
	calls := 0
	_, err := resumeAnalysisStream("Analyze", "Synthetic transcript", "", "meeting_summary", "Synthetic saved prefix", func(string) error { return nil }, func(_ string, _ any, _ string, progress func(string), _ string) (M, error) {
		calls++
		progress("Synthetic repetitive tail")
		return nil, &llmFailure{message: "Генерация остановлена: модель зациклилась", terminal: true}
	})
	if calls != 1 || err == nil {
		t.Fatal("terminal continuation restarted", calls, err)
	}
}
