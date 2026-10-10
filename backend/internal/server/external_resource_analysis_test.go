package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestLongExternalDocumentAnalyzesEveryPartBeforeMessage(t *testing.T) {
	content := strings.Repeat("Раздел о вымышленном каталоге. ", 500) + "Заключительный пункт о проверке каталога."
	var received strings.Builder
	chunkCalls := 0
	synthesisCalls := 0
	result := analyzeExternalDocumentWith(M{"title": "Вымышленный каталог", "url": "https://wiki.example.test/pages/42", "content": content}, 16384,
		func(_ string, value any, schema, purpose string) M {
			if schema != "" {
				t.Fatalf("unexpected schema %q", schema)
			}
			input := value.(M)
			switch purpose {
			case "external_resource_analysis_chunk":
				chunkCalls++
				chunk := str(input, "content")
				received.WriteString(chunk)
				if strings.Contains(chunk, "Заключительный пункт") {
					return M{"answer": "Заключительный пункт: проверить каталог"}
				}
				return M{"answer": "Требования к вымышленному каталогу"}
			case "external_resource_analysis_synthesis":
				synthesisCalls++
				return M{"answer": strings.Join(input["parts"].([]string), "; ")}
			case "external_resource_analysis_result":
				return M{"answer": str(input, "notes")}
			default:
				t.Fatalf("unexpected purpose %q", purpose)
			}
			return nil
		})
	if received.String() != content || chunkCalls < 2 || synthesisCalls == 0 || !strings.Contains(result, "проверить каталог") {
		t.Fatalf("document analysis lost content: chunks=%d synthesis=%d final_fact=%t", chunkCalls, synthesisCalls, strings.Contains(result, "проверить каталог"))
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
	if err := progress.progress("notes", "0", "running"); err != nil {
		t.Fatal(err)
	}
	if err := progress.save("notes", "0", "первый тезис"); err != nil {
		t.Fatal(err)
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	runs := status["document_analyses"].([]any)
	if len(runs) != 1 || runs[0].(map[string]any)["current_key"] != "0" ||
		runs[0].(map[string]any)["notes_completed"] != float64(1) {
		t.Fatalf("document node is absent from status: %v", runs)
	}
	got, err := q.externalDocumentCheckpoint(event["id"], ref, "первый текст").load("notes", "0")
	if err != nil || got != "первый тезис" {
		t.Fatalf("checkpoint lost across requests: %q, %v", got, err)
	}
	got, err = q.externalDocumentCheckpoint(event["id"], ref, "изменённый текст").load("notes", "0")
	if err != nil || got != "" {
		t.Fatalf("stale document result reused: %q, %v", got, err)
	}
}

func TestExternalDocumentResumesAfterTimeoutAndSplitsSlowPart(t *testing.T) {
	content := strings.Repeat("Нейтральное требование к вымышленной системе. ", 160) + "Финальный пункт: вести журнал."
	checkpoints := map[string]string{}
	checkpoint := documentAnalysisCheckpoint{
		load: func(stage, key string) (string, error) { return checkpoints[stage+":"+key], nil },
		save: func(stage, key, result string) error { checkpoints[stage+":"+key] = result; return nil },
	}
	seen := map[string]int{}
	failOnce := true
	call := func(_ string, value any, _, purpose string) (M, error) {
		input := value.(M)
		if purpose == "external_resource_analysis_chunk" {
			chunk := str(input, "content")
			seen[chunk]++
			if len([]rune(chunk)) > 1000 {
				return nil, &llmFailure{message: "Модель вернула HTTP 504"}
			}
			if failOnce && strings.Contains(chunk, "Финальный пункт") {
				failOnce = false
				return nil, fmt.Errorf("temporary connection failure")
			}
			if strings.Contains(chunk, "Финальный пункт") {
				return M{"answer": "Финальный пункт: вести журнал"}, nil
			}
			return M{"answer": "Нейтральное требование"}, nil
		}
		if purpose == "external_resource_analysis_synthesis" {
			return M{"answer": strings.Join(input["parts"].([]string), "; ")}, nil
		}
		return M{"answer": str(input, "notes")}, nil
	}
	resource := M{"title": "Вымышленная система", "content": content}
	if _, err := analyzeExternalDocumentProgress(resource, call, checkpoint); err == nil {
		t.Fatal("expected temporary failure")
	}
	completed := map[string]int{}
	for chunk, calls := range seen {
		if calls > 0 && len([]rune(chunk)) <= 1000 && !strings.Contains(chunk, "Финальный пункт") {
			completed[chunk] = calls
		}
	}
	result, err := analyzeExternalDocumentProgress(resource, call, checkpoint)
	if err != nil || !strings.Contains(result, "вести журнал") {
		t.Fatalf("resume lost the document tail: %q, %v", result, err)
	}
	for chunk, calls := range completed {
		if seen[chunk] != calls {
			t.Fatal("resumed analysis repeated a completed fragment")
		}
	}
}

func TestExternalDocumentFinalTimeoutRetriesFromSavedTheses(t *testing.T) {
	content := strings.Repeat("Описание вымышленного справочника. ", 130)
	chunks, finals := 0, 0
	result, err := analyzeExternalDocumentProgress(M{"title": "Вымышленный справочник", "content": content},
		func(_ string, value any, _, purpose string) (M, error) {
			input := value.(M)
			switch purpose {
			case "external_resource_analysis_chunk":
				chunks++
				return M{"answer": "Раздел: сохранять журнал"}, nil
			case "external_resource_analysis_synthesis":
				return M{"answer": strings.Join(input["parts"].([]string), "; ")}, nil
			case "external_resource_analysis_result":
				finals++
				if finals == 1 {
					return nil, &llmFailure{message: "Модель вернула HTTP 504"}
				}
				return M{"answer": str(input, "notes")}, nil
			}
			t.Fatalf("unexpected request %s", purpose)
			return nil, nil
		}, documentAnalysisCheckpoint{})
	if err != nil || !strings.Contains(result, "журнал") || chunks != len(externalDocumentChunks(content, externalDocumentChunkCharacters)) || finals != 2 {
		t.Fatalf("final retry did not reuse notes: chunks=%d finals=%d result=%q error=%v", chunks, finals, result, err)
	}
}

func TestExternalDocumentMergeRecursivelySplitsSlowTheses(t *testing.T) {
	content := strings.Repeat("Вымышленное требование к каталогу. ", 220)
	mergeTimeouts, compactTimeouts, compactParts := 0, 0, 0
	result, err := analyzeExternalDocumentProgress(M{"title": "Вымышленный каталог", "content": content},
		func(_ string, value any, _, purpose string) (M, error) {
			input := value.(M)
			switch purpose {
			case "external_resource_analysis_chunk":
				return M{"answer": strings.Repeat("Тезис о вымышленном каталоге. ", 36)}, nil
			case "external_resource_analysis_synthesis":
				parts := strings.Join(input["parts"].([]string), "\n")
				if len([]rune(parts)) > 1600 {
					mergeTimeouts++
					return nil, &llmFailure{message: "Модель вернула HTTP 504"}
				}
				return M{"answer": parts}, nil
			case "external_resource_analysis_compact":
				if len([]rune(str(input, "notes"))) > 500 {
					compactTimeouts++
					return nil, &llmFailure{message: "Модель вернула HTTP 504"}
				}
				compactParts++
				return M{"answer": "Краткий тезис вымышленного каталога"}, nil
			case "external_resource_analysis_result":
				return M{"answer": "Итоговый анализ вымышленного каталога"}, nil
			}
			t.Fatalf("unexpected request %s", purpose)
			return nil, nil
		}, documentAnalysisCheckpoint{})
	if err != nil || result != "Итоговый анализ вымышленного каталога" || mergeTimeouts == 0 || compactTimeouts == 0 || compactParts == 0 {
		t.Fatalf("recursive document merge failed: result=%q error=%v merge=%d compact=%d parts=%d", result, err, mergeTimeouts, compactTimeouts, compactParts)
	}
}

func TestExternalDocumentKeepsEverySectionWhenThesesCannotShrink(t *testing.T) {
	content := strings.Repeat("Требование вымышленного проекта. ", 180)
	seen := map[int]bool{}
	result, err := analyzeExternalDocumentProgress(M{"title": "Вымышленный проект", "content": content},
		func(_ string, value any, _, purpose string) (M, error) {
			input := value.(M)
			switch purpose {
			case "external_resource_analysis_chunk":
				part := int(num(input, "part"))
				return M{"answer": strings.Repeat(fmt.Sprintf("Пункт %d. ", part), 100)}, nil
			case "external_resource_analysis_synthesis":
				return nil, &llmFailure{message: "Модель вернула HTTP 504"}
			case "external_resource_analysis_compact":
				return M{"answer": str(input, "notes")}, nil
			case "external_resource_analysis_result":
				part := int(num(input, "part"))
				seen[part] = true
				return M{"answer": fmt.Sprintf("Разобран пункт %d вымышленного проекта", part)}, nil
			}
			t.Fatalf("unexpected request %s", purpose)
			return nil, nil
		}, documentAnalysisCheckpoint{})
	count := len(externalDocumentChunks(content, externalDocumentChunkCharacters))
	if err != nil || len(seen) != count {
		t.Fatalf("section coverage lost: error=%v covered=%d/%d", err, len(seen), count)
	}
	for i := 1; i <= count; i++ {
		if !strings.Contains(result, fmt.Sprintf("Разобран пункт %d", i)) {
			t.Fatalf("section %d missing from composed analysis", i)
		}
	}
}

func TestExternalDocumentChunksKeepWordsAndAllContent(t *testing.T) {
	content := strings.Repeat("Первое требование к каталогу.\nВторое требование к отчёту.\n", 100)
	chunks := externalDocumentChunks(content, 80)
	if len(chunks) < 2 || strings.Join(chunks, "") != content {
		t.Fatal("document chunks omitted content")
	}
	for _, chunk := range chunks[:len(chunks)-1] {
		if len([]rune(chunk)) > 80 || !strings.HasSuffix(chunk, "\n") && !strings.HasSuffix(chunk, " ") {
			t.Fatal("document was split inside a word", chunk)
		}
	}
}
