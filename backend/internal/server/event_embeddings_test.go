package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// The synthetic encoder maps synonyms to one axis, so only meaning (not a
// shared word) connects the query with the stored message.
func syntheticConceptEmbeddings(t *testing.T, calls *atomic.Int64) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var body M
		check(json.NewDecoder(r.Body).Decode(&body))
		rows := []M{}
		for i, raw := range body["input"].([]any) {
			text := strings.ToLower(raw.(string))
			v := make([]float32, 768)
			switch {
			case strings.Contains(text, "смет") || strings.Contains(text, "финанс") || strings.Contains(text, "бюджет"):
				v[0] = 1
			case strings.Contains(text, "отпуск"):
				v[1] = 1
			default:
				v[2] = 1
			}
			rows = append(rows, M{"index": i, "embedding": v})
		}
		writeJSON(w, 200, M{"data": rows})
	}))
	t.Cleanup(server.Close)
	return server
}

func TestArchiveSearchFindsMessagesByMeaning(t *testing.T) {
	var calls atomic.Int64
	encoder := syntheticConceptEmbeddings(t, &calls)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	t.Setenv("RAG_EMBEDDING_URL", encoder.URL+"/v1/embeddings")
	s := testServer(t)
	queueToolSource(t, s, "synthetic-semantic")
	var budget, vacation string
	policyJob(t, s, func(q *request) {
		insert := func(external, subject, body, index string) string {
			var id string
			if err := q.db.QueryRow(q.Context, `INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state,semantic_summary,semantic_index)
 VALUES(gen_random_uuid(),'synthetic-semantic','imap',$1::text,'email','INCOMING',$2::text,$3::text,'[]','{}',now(),$1::text,'COMPLETED',$4::text,$4::text) RETURNING id::text`, external, subject, body, index).Scan(&id); err != nil {
				t.Fatal(err)
			}
			return id
		}
		budget = insert("synthetic-budget", "Смета пилота", "Смета проекта KITE-731 утверждена на 30 ячеек.", "смета пилота kite-731 утверждена")
		vacation = insert("synthetic-vacation", "График", "График отпусков согласован.", "график отпусков согласован")
		insert("synthetic-unanalysed", "Без анализа", "Смета без анализа.", "")
	})
	for i := 0; i < 5 && s.processEventEmbeddings(context.Background()); i++ {
	}
	policyJob(t, s, func(q *request) {
		if n := num(q.one(`SELECT count(*) AS n FROM communication_event_embeddings WHERE embedding IS NOT NULL`), "n"); n != 2 {
			t.Fatal("analysed messages were not indexed exactly once", n)
		}
		events, _ := q.retrieveArchive(M{"query": "финансирование", "all_projects": true})
		if len(events) == 0 || events[0]["id"] != budget || events[0]["match"] != "semantic" {
			t.Fatal("message was not found by meaning", events)
		}
		for _, event := range events {
			if event["id"] == vacation {
				t.Fatal("unrelated nearest neighbour was returned as a candidate")
			}
		}
		lexical, _ := q.retrieveArchive(M{"query": "KITE-731", "all_projects": true})
		if len(lexical) == 0 || lexical[0]["id"] != budget || !strings.Contains(str(lexical[0], "match"), "lexical") {
			t.Fatal("exact identifier lost lexical priority", lexical)
		}
		// Changed analysis invalidates the stored vector.
		q.exec(`UPDATE communication_events SET semantic_index='отпуск сотрудников' WHERE id=$1`, budget)
	})
	before := calls.Load()
	if !s.processEventEmbeddings(context.Background()) || calls.Load() == before {
		t.Fatal("changed analysis was not re-embedded")
	}
	if s.processEventEmbeddings(context.Background()) {
		t.Fatal("up-to-date vectors were embedded again")
	}
}

func TestArchiveSearchStaysLexicalWithoutEmbedding(t *testing.T) {
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	t.Setenv("RAG_EMBEDDING_URL", "")
	s := testServer(t)
	queueToolSource(t, s, "synthetic-lexical")
	policyJob(t, s, func(q *request) {
		q.exec(`INSERT INTO communication_events(id,source_id,source_type,external_id,event_type,direction,subject,body,participants,raw_headers,occurred_at,content_hash,analysis_state,semantic_index)
 VALUES(gen_random_uuid(),'synthetic-lexical','imap','synthetic-1','email','INCOMING','Смета','Смета KITE-731 утверждена.','[]','{}',now(),'synthetic-1','COMPLETED','смета')`)
	})
	if s.processEventEmbeddings(context.Background()) {
		t.Fatal("indexing ran without an embedding service")
	}
	policyJob(t, s, func(q *request) {
		events, _ := q.retrieveArchive(M{"query": "KITE-731", "all_projects": true})
		if len(events) != 1 || events[0]["match"] != nil {
			t.Fatal("lexical archive search changed without vectors", events)
		}
	})
}
