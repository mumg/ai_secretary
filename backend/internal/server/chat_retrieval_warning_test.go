package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStaleSemanticSearchWarningDoesNotEnterChatHistory(t *testing.T) {
	history := fitHistory([]M{
		{"role": "user", "content": "Что изменилось в проекте?"},
		{"role": "assistant", "content": "Найдены материалы.\n\n" + semanticSearchWarning},
	}, 2000)
	if len(history) != 2 || str(history[1], "content") != "Найдены материалы." {
		t.Fatalf("stale search state remained in history: %#v", history)
	}
	if got := stripSemanticSearchWarning("Найдены материалы.\n\n" + semanticSearchWarning); got != "Найдены материалы." {
		t.Fatalf("stale warning remained in a recovered search answer: %q", got)
	}
	if got := stripSemanticSearchWarning("Найдены материалы.\n\n" + partialSemanticSearchWarning); got != "Найдены материалы." {
		t.Fatalf("stale partial search warning remained in history: %q", got)
	}
	if got := stripSemanticSearchWarning("Состояние поиска: hybrid."); got != "Состояние поиска: hybrid." {
		t.Fatalf("valid answer changed: %q", got)
	}
	if got := stripSemanticSearchWarning("Вопрос о фразе «" + semanticSearchWarning + "» остаётся открытым."); !strings.Contains(got, semanticSearchWarning) {
		t.Fatalf("warning quoted inside the answer was removed: %q", got)
	}
}

func TestChatRecoveredFollowupDoesNotClaimAllSearchWasLexical(t *testing.T) {
	s := testServer(t)
	chatChronologyArchive(t, s)
	var requests atomic.Int32
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		vector := make([]float32, ragDimensions)
		vector[0] = 1
		writeJSON(w, 200, M{"data": []M{{"index": 0, "embedding": vector}}})
	}))
	t.Cleanup(remote.Close)
	t.Setenv("RAG_EMBEDDING_URL", remote.URL)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	chatWorkflowModel(t, s, func(input M) any {
		if candidates, ok := input["candidates"]; ok {
			ids := []string{}
			for _, candidate := range workflowRecords(candidates) {
				if strings.Contains(str(candidate, "body")+str(candidate, "semantic_summary"), "NEW-307") {
					ids = append(ids, str(candidate, "reference_id"))
				}
			}
			if len(ids) == 0 {
				return M{"reference_ids": ids, "search_queries": []string{"NEW-307"}}
			}
			return M{"reference_ids": ids, "search_queries": []string{}}
		}
		return "Найден модуль NEW-307 [E1]."
	})
	var result M
	ragJob(t, s, func(q *request) {
		result = q.archiveAnswer(M{"query": "Синтетический запрос без лексических совпадений", "tag_ids": []string{}}, nil)
	})
	if requests.Load() < 2 || result["retrieval_mode"] != "hybrid" || strings.HasSuffix(str(result, "answer"), semanticSearchWarning) {
		t.Fatal("a recovered semantic follow-up was reported as fully unavailable", requests.Load(), result["retrieval_mode"], result["answer"])
	}
}
