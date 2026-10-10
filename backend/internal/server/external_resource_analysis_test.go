package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLongExternalDocumentPreservesFullInputAndOutput(t *testing.T) {
	content := strings.Repeat("Раздел о вымышленном каталоге. ", 500) + "В конце требуется журнал изменений."
	output := strings.Repeat("Вывод по разделу. ", 500) + "Журнал изменений."
	calls := 0
	result := analyzeExternalDocumentWith(M{"title": "Вымышленный каталог", "content": content}, 16384,
		func(_ string, input any, schema, purpose string) M {
			calls++
			if str(input.(M), "content") != content || schema != "" || purpose != "external_resource_analysis_result" {
				t.Fatal("direct analysis altered the source or started intermediate analysis")
			}
			return M{"answer": output}
		})
	if calls != 1 || result != output {
		t.Fatal("document or result was truncated")
	}
}

func TestExternalDocumentCheckpointSurvivesTransactionRollback(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "fictional-source", "label": "Fictional", "source_type": "imap", "enabled": false}, 201)
	event := call(t, s, "POST", "/api/v1/events", M{
		"source_id": "fictional-source", "source_type": "imap", "external_id": "fictional-document",
		"event_type": "email", "body": "Нейтральный документ", "occurred_at": time.Date(2026, 9, 17, 10, 0, 0, 0, time.UTC),
	}, 202).(map[string]any)
	q := &request{Context: context.Background(), server: s}
	ref := "https://wiki.example.test/pages/42"
	q.startExternalDocumentRun(event["id"], ref, "Вымышленный документ", "первый текст")
	progress := q.externalDocumentCheckpoint(event["id"], ref, "первый текст")
	if err := progress.progress("result", "direct-stream-v2", "running"); err != nil {
		t.Fatal(err)
	}
	if err := progress.save("result", "direct-stream-v2", "первый тезис"); err != nil {
		t.Fatal(err)
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	runs := status["document_analyses"].([]any)
	if len(runs) != 1 || runs[0].(map[string]any)["current_key"] != "direct-stream-v2" ||
		runs[0].(map[string]any)["result_completed"] != float64(1) {
		t.Fatalf("document node is absent from status: %v", runs)
	}
	got, err := q.externalDocumentCheckpoint(event["id"], ref, "первый текст").load("result", "direct-stream-v2")
	if err != nil || got != "первый тезис" {
		t.Fatalf("checkpoint lost across requests: %q, %v", got, err)
	}
	got, err = q.externalDocumentCheckpoint(event["id"], ref, "изменённый текст").load("result", "direct-stream-v2")
	if err != nil || got != "" {
		t.Fatalf("stale document result reused: %q, %v", got, err)
	}
}

func TestExternalDocumentStreamResumesAcrossAttempts(t *testing.T) {
	checkExternalDocumentStreamResume(t, strings.Repeat("Нейтральное требование. ", 600)+"Заключение: вести журнал.", "вести журнал")
}

func checkExternalDocumentStreamResume(t *testing.T, content, fact string) {
	t.Helper()
	saved := map[string]string{}
	checkpoint := documentAnalysisCheckpoint{
		load: func(stage, key string) (string, error) { return saved[stage+":"+key], nil },
		save: func(stage, key, value string) error { saved[stage+":"+key] = value; return nil },
	}
	calls := 0
	checkpoint.stream = func(stage, key, prompt string, input M, purpose string) (M, error) {
		return resumeAnalysisStream(prompt, input, "", purpose, saved["draft:"+key],
			func(s string) error { saved["draft:"+key] = s; return nil },
			func(_ string, value any, _ string, progress func(string), _ string) (M, error) {
				calls++
				actual := value.(M)
				if calls > 1 {
					if str(actual, "generated_tail") != "Начало анализа. " {
						t.Fatal("saved draft not reused")
					}
					actual = obj(actual, "original_input")
				}
				if str(actual, "content") != content {
					t.Fatal("original document lost on continuation")
				}
				if calls == 1 {
					progress("Начало анализа. ")
					return nil, &llmFailure{message: "Модель вернула HTTP 504"}
				}
				if calls == 2 {
					return nil, &llmFailure{message: "Модель вернула HTTP 504"}
				}
				progress(fact)
				return M{"answer": fact}, nil
			})
	}
	resource := M{"title": "Вымышленный документ", "content": content}
	if _, err := analyzeExternalDocumentProgress(resource, nil, checkpoint); err == nil {
		t.Fatal("expected interrupted stream")
	}
	result, err := analyzeExternalDocumentProgress(resource, nil, checkpoint)
	if err != nil || result != "Начало анализа. "+fact || calls != 3 {
		t.Fatalf("resume failed: calls=%d error=%v", calls, err)
	}
	cached, err := analyzeExternalDocumentProgress(resource, nil, checkpoint)
	if err != nil || cached != result || calls != 3 {
		t.Fatal("completed result was repeated")
	}
}

func TestDocumentTimeoutDoesNotStartFunnel(t *testing.T) {
	calls := 0
	_, err := analyzeExternalDocumentProgress(M{"content": strings.Repeat("Длинный текст. ", 900)},
		func(_ string, _ any, _, purpose string) (M, error) {
			calls++
			if purpose != "external_resource_analysis_result" {
				t.Fatal("intermediate request")
			}
			return nil, fmt.Errorf("Модель вернула HTTP 504")
		}, documentAnalysisCheckpoint{})
	if err == nil || calls != 1 {
		t.Fatalf("unexpected fallback: calls=%d err=%v", calls, err)
	}
}
