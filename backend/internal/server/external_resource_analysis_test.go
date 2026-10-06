package server

import (
	"strings"
	"testing"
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
			default:
				t.Fatalf("unexpected purpose %q", purpose)
			}
			return nil
		})
	if received.String() != content || chunkCalls < 2 || synthesisCalls == 0 || !strings.Contains(result, "проверить каталог") {
		t.Fatalf("document analysis lost content: chunks=%d synthesis=%d final_fact=%t", chunkCalls, synthesisCalls, strings.Contains(result, "проверить каталог"))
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
