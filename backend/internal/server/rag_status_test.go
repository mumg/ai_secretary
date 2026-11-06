package server

import (
	"context"
	"testing"
)

func TestRAGQueueStatusCountsDocumentsAndCurrentRunningVersion(t *testing.T) {
	s := testServer(t)
	folder := M(call(t, s, "POST", "/api/v1/rag/folders", M{"label": "Synthetic disabled folder", "root": t.TempDir()}, 201).(map[string]any))
	call(t, s, "PATCH", "/api/v1/rag/folders/"+str(folder, "id"), M{"enabled": false}, 200)
	ragJob(t, s, func(q *request) {
		makeDoc := func(name, state string) M {
			doc := q.ragPutDocument("file", name, "", "", name, "Synthetic documentation "+name, M{})
			q.exec("UPDATE rag_documents SET state=$2 WHERE id=$1", doc["id"], state)
			return doc
		}
		pending := makeDoc("waiting.md", "PENDING")
		running := makeDoc("running.md", "PENDING")
		makeDoc("ready.md", "READY")
		retrying := makeDoc("retry.md", "FAILED")
		q.exec("UPDATE rag_documents SET retry_at=now()+interval '1 minute' WHERE id=$1", retrying["id"])
		makeDoc("failed.md", "FAILED")
		stale := makeDoc("stale.md", "PENDING")
		q.exec(`UPDATE rag_documents SET metadata='{"stale":true}' WHERE id=$1`, stale["id"])
		q.ragPutDocument("file", "disabled.md", str(folder, "source_id"), str(folder, "id"), "disabled.md", "Disabled source", M{})
		for i, doc := range []M{running, pending} {
			original := workflowClone(doc)
			if i == 1 {
				original["version"] = "old-version"
			}
			run := q.workflowStartBackground("document.index_requested", "document_index", str(doc, "id"), original)
			q.exec("UPDATE wf_steps SET state='RUNNING',lease_until=now()+interval '1 minute' WHERE run_id=$1", run)
		}
		metrics := q.ragQueueStatus()
		for key, want := range map[string]float64{"rag_total": 6, "rag_pending": 1, "rag_processing": 1, "rag_ready": 1, "rag_failed": 2, "rag_retry_waiting": 1, "rag_stale": 1, "rag_files_pending": 0} {
			if num(metrics, key) != want {
				t.Fatalf("%s=%v, want %v", key, metrics[key], want)
			}
		}
		if status := q.processingStatus(); status["status"] != "BUSY" || num(obj(status, "metrics"), "rag_processing") != 1 {
			t.Fatal("indexing absent from processing status", status)
		}
		q.setProcessingPause(true)
		if status := q.processingStatus(); num(obj(status, "metrics"), "rag_pending") != 1 || num(obj(status, "metrics"), "paused") != 1 {
			t.Fatal("pause hides indexing backlog", status)
		}
	})
}

func TestRAGQueueStatusSeparatesFileExtraction(t *testing.T) {
	s, _, _, _ := ragReaderFixture(t)
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("folder not scanned")
	}
	ragJob(t, s, func(q *request) {
		metrics := q.ragQueueStatus()
		if num(metrics, "rag_files_pending") != 1 || num(metrics, "rag_total") != 0 {
			t.Fatal("reader job counted as indexed document", metrics)
		}
		q.exec("UPDATE wf_steps SET state='RUNNING',lease_until=now()+interval '1 minute' WHERE run_id IN (SELECT run_id FROM rag_file_extractions)")
		metrics = q.ragQueueStatus()
		if num(metrics, "rag_files_processing") != 1 || num(metrics, "rag_files_pending") != 0 {
			t.Fatal("active file counted twice", metrics)
		}
	})
}
