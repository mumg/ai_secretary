package server

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRAGReaderSelection(t *testing.T) {
	reader := M{"id": "reader:extract", "digest": "a", "file_reader": M{"extensions": []string{".docx", ".tar.gz"}, "mime_types": []string{pluginFileTypes[".docx"], "application/gzip"}, "max_file_bytes": 100}}
	if ragReaderForFile([]M{reader}, "DOCUMENT.DOCX", 100) == nil || ragReaderForFile([]M{reader}, "document.docx", 101) != nil || ragReaderForFile([]M{reader}, "document.pdf", 10) != nil {
		t.Fatal("extension/size routing failed")
	}
	if !ragReaderExtension(obj(reader, "file_reader"), "archive.TAR.GZ") {
		t.Fatal("compound suffix not matched")
	}
	obj(reader, "file_reader")["mime_types"] = []string{"text/plain"}
	if ragReaderForFile([]M{reader}, "document.docx", 10) != nil {
		t.Fatal("known MIME mismatch accepted")
	}
	key := ragReaderKey(reader)
	reader["digest"] = "b"
	if key == ragReaderKey(reader) {
		t.Fatal("package change did not invalidate extraction")
	}
}

func ragReaderFixture(t *testing.T) (*Server, M, M, string) {
	t.Helper()
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	p := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_reader", "label": "Synthetic reader", "permissions": []string{pluginWorkflowExecute, pluginFilesRead}}, 201).(map[string]any))
	policySQL(t, s, "UPDATE plugin_installations SET package_manifest=$1,package_sha256=$2 WHERE id=$3", workflowJSON(M{"tools": []pluginTool{syntheticReaderTool()}, "file_readers": []pluginFileReader{syntheticReader()}, "source_mode": "on_demand"}), strings.Repeat("a", 64), p["id"])
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_reader/enable", M{}, 200)
	root := t.TempDir()
	check(os.WriteFile(filepath.Join(root, "sample.docx"), []byte("Synthetic original bytes"), 0600))
	folder := M(call(t, s, "POST", "/api/v1/rag/folders", M{"label": "Synthetic documents", "root": root}, 201).(map[string]any))
	return s, p, folder, root
}
func ragReaderInvoke(t *testing.T, s *Server, p M, action string, body M, status int) M {
	t.Helper()
	return signedPluginPathCall(t, s, str(p, "id"), str(p, "secret"), "reader_"+strings.ReplaceAll(newID(), "-", ""), action, body, status)
}
func ragReaderJob(t *testing.T, s *Server) M {
	t.Helper()
	var job M
	ragJob(t, s, func(q *request) {
		job = q.one("SELECT " + ragFileJobColumns + " FROM rag_file_extractions WHERE path='sample.docx'")
	})
	return job
}
func ragReaderClaim(t *testing.T, s *Server, p M) M {
	t.Helper()
	job := ragReaderJob(t, s)
	s.drainWorkflow(context.Background(), str(job, "run_id"))
	step := obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")
	if len(step) == 0 {
		t.Fatal("reader not claimed")
	}
	return step
}
func ragReaderComplete(t *testing.T, s *Server, p, step M, text string) {
	t.Helper()
	output := workflowClone(obj(step, "input"))
	obj(output, "context")["tool_result"] = M{"text": text, "truncated": false}
	ragReaderInvoke(t, s, p, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "output": output}, 200)
	s.drainWorkflow(context.Background(), str(step, "run_id"))
}

func TestRAGReaderLeasedInputPauseAndProjectScope(t *testing.T) {
	s, p, folder, _ := ragReaderFixture(t)
	ctx := context.Background()
	project := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic project"}, 201).(map[string]any))
	call(t, s, "PATCH", "/api/v1/rag/folders/"+str(folder, "id"), M{"project_id": project["id"]}, 200)
	ragJob(t, s, func(q *request) {
		if len(q.ragFileReaders(str(project, "id"))) != 0 {
			t.Fatal("ungranted project delegated")
		}
	})
	call(t, s, "PUT", "/api/v1/admin/plugin-files/synthetic_reader/storage", M{"project_ids": []string{str(project, "id")}}, 200)
	ragJob(t, s, func(q *request) { q.setProcessingPause(true) })
	if s.processRAGFolder(ctx) {
		t.Fatal("paused scanner ran")
	}
	ragJob(t, s, func(q *request) { q.setProcessingPause(false) })
	if !s.processRAGFolder(ctx) {
		t.Fatal("reader not queued")
	}
	job := ragReaderJob(t, s)
	s.drainWorkflow(ctx, str(job, "run_id"))
	ragJob(t, s, func(q *request) { q.setProcessingPause(true) })
	if busy, err := s.pluginHasWork(ctx, str(p, "id"), strings.Repeat("a", 64)); err != nil || busy {
		t.Fatal("paused reader started runtime", busy, err)
	}
	if len(obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")) != 0 {
		t.Fatal("paused reader claimed")
	}
	ragJob(t, s, func(q *request) { q.setProcessingPause(false) })
	step := ragReaderClaim(t, s, p)
	body := M{"step_id": step["id"], "lease_token": step["lease_token"], "file_id": job["id"]}
	input := ragReaderInvoke(t, s, p, "files:read", body, 200)
	if str(input, "data_base64") != base64.StdEncoding.EncodeToString([]byte("Synthetic original bytes")) {
		t.Fatal("input bytes changed")
	}
	// Another lease from the same provider cannot read this workflow's input.
	graph := workflowLinear([]string{"core.trigger", "synthetic_reader:read_file", "core.finish"})
	graph.Nodes[1].Parameters = M{"file_id": newID()}
	otherRun := startStandaloneToolRun(t, s, graph)
	s.drainWorkflow(ctx, otherRun)
	other := obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")
	ragReaderInvoke(t, s, p, "files:read", M{"step_id": other["id"], "lease_token": other["lease_token"], "file_id": job["id"]}, 404)
	call(t, s, "PUT", "/api/v1/admin/plugin-files/synthetic_reader/storage", M{"project_ids": []string{}}, 200)
	ragReaderInvoke(t, s, p, "files:read", body, 404)
	if !s.processRAGFileExtraction(ctx) {
		t.Fatal("revoked reader not finalized")
	}
	ragJob(t, s, func(q *request) {
		row := q.one("SELECT state,payload IS NULL AS released FROM rag_file_extractions WHERE id=$1", job["id"])
		if row["state"] != "FAILED" || !boolean(row, "released") {
			t.Fatal("revoked input retained", row)
		}
	})
}

func TestRAGReaderRetriesAndChangedFiles(t *testing.T) {
	s, p, folder, root := ragReaderFixture(t)
	ctx := context.Background()
	for attempt := 1; attempt <= 3; attempt++ {
		policySQL(t, s, "UPDATE rag_folders SET next_scan_at=now() WHERE id=$1", folder["id"])
		policySQL(t, s, "UPDATE rag_file_extractions SET retry_at=now()")
		if !s.processRAGFolder(ctx) {
			t.Fatal("not scanned")
		}
		step := ragReaderClaim(t, s, p)
		ragReaderInvoke(t, s, p, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "error": "Synthetic reader failure"}, 200)
		if !s.processRAGFileExtraction(ctx) {
			t.Fatal("failed extraction not finalized")
		}
		if num(ragReaderJob(t, s), "attempts") != float64(attempt) {
			t.Fatal("retry count incorrect")
		}
	}
	old := ragReaderJob(t, s)
	policySQL(t, s, "UPDATE rag_folders SET next_scan_at=now() WHERE id=$1", folder["id"])
	policySQL(t, s, "UPDATE rag_file_extractions SET retry_at=now()")
	s.processRAGFolder(ctx)
	if ragReaderJob(t, s)["id"] != old["id"] {
		t.Fatal("retry limit ignored")
	}
	call(t, s, "POST", "/api/v1/rag/folders/"+str(folder, "id")+"/scan", nil, 200)
	s.processRAGFolder(ctx)
	step := ragReaderClaim(t, s, p)
	check(os.WriteFile(filepath.Join(root, "sample.docx"), []byte("Changed synthetic bytes"), 0600))
	ragReaderComplete(t, s, p, step, "Old extracted text")
	if !s.processRAGFileExtraction(ctx) {
		t.Fatal("changed input not finalized")
	}
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM rag_documents WHERE folder_id=$1", folder["id"]), "n") != 0 {
			t.Fatal("stale result indexed")
		}
	})
	s.processRAGFolder(ctx)
	step = ragReaderClaim(t, s, p)
	ragReaderComplete(t, s, p, step, "Fresh extracted text")
	s.processRAGFileExtraction(ctx)
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE folder_id=$1", folder["id"])
		if doc["content"] != "Fresh extracted text" || str(obj(doc, "metadata"), "extraction_tool") != "synthetic_reader:read_file" {
			t.Fatal("extraction not stored", doc)
		}
	})
	check(os.Remove(filepath.Join(root, "sample.docx")))
	s.processRAGFolder(ctx)
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM rag_file_extractions"), "n") != 0 || num(q.one("SELECT count(*) AS n FROM rag_documents WHERE folder_id=$1", folder["id"]), "n") != 0 {
			t.Fatal("deleted input retained")
		}
	})
}

func TestRAGReaderQueueBudgetAndFolderRemoval(t *testing.T) {
	s, _, folder, root := ragReaderFixture(t)
	ctx := context.Background()
	for i := 0; i < 33; i++ {
		check(os.WriteFile(filepath.Join(root, fmt.Sprintf("input-%02d.docx", i)), []byte("Synthetic bytes"), 0600))
	}
	if !s.processRAGFolder(ctx) {
		t.Fatal("scan failed")
	}
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM rag_file_extractions WHERE payload IS NOT NULL"), "n") != 32 {
			t.Fatal("queue limit not enforced")
		}
		if !boolean(q.one("SELECT next_scan_at<now()+interval '30 seconds' AS retry FROM rag_folders WHERE id=$1", folder["id"]), "retry") {
			t.Fatal("deferred files not rescheduled")
		}
	})
	call(t, s, "DELETE", "/api/v1/rag/folders/"+str(folder, "id"), nil, 204)
	for i := 0; i < 32; i++ {
		if !s.processRAGFileExtraction(ctx) {
			t.Fatal("orphan not cancelled", i)
		}
	}
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM rag_file_extractions"), "n") != 0 || num(q.one("SELECT count(*) AS n FROM wf_runs WHERE object_type='rag_file' AND state<>'CANCELLED'"), "n") != 0 {
			t.Fatal("folder deletion left work/input")
		}
	})
}

func TestRAGReaderAdditionalFormatAndBuiltinFallback(t *testing.T) {
	s, p, folder, root := ragReaderFixture(t)
	ctx := context.Background()
	reader := syntheticReader()
	reader.Extensions = []string{".neutral-document"}
	reader.MIMETypes = []string{"application/x-neutral-document"}
	policySQL(t, s, "UPDATE plugin_installations SET package_manifest=$1 WHERE id=$2", workflowJSON(M{"tools": []pluginTool{syntheticReaderTool()}, "file_readers": []pluginFileReader{reader}, "source_mode": "on_demand"}), p["id"])
	check(os.Remove(filepath.Join(root, "sample.docx")))
	check(os.WriteFile(filepath.Join(root, "custom.neutral-document"), []byte("Synthetic binary data"), 0600))
	check(os.WriteFile(filepath.Join(root, "notes.md"), []byte("# Synthetic plain text"), 0600))
	if !s.processRAGFolder(ctx) {
		t.Fatal("scan failed")
	}
	ragJob(t, s, func(q *request) {
		if q.one("SELECT path FROM rag_file_extractions")["path"] != "custom.neutral-document" {
			t.Fatal("additional format not discovered")
		}
		if q.one("SELECT content FROM rag_documents WHERE folder_id=$1", folder["id"])["content"] != "# Synthetic plain text" {
			t.Fatal("builtin fallback lost")
		}
	})
}

func TestRAGReaderUpgradeHidesStaleSearchResults(t *testing.T) {
	s, p, folder, _ := ragReaderFixture(t)
	ctx := context.Background()
	fakeRAGEmbed(t)
	s.processRAGFolder(ctx)
	step := ragReaderClaim(t, s, p)
	ragReaderComplete(t, s, p, step, "Synthetic cobalt document")
	s.processRAGFileExtraction(ctx)
	if !s.processRAG(ctx) {
		t.Fatal("extracted document not indexed")
	}
	ragJob(t, s, func(q *request) {
		if len(workflowRecords(q.ragSearch("cobalt", nil, true, 10)["items"])) == 0 {
			t.Fatal("extracted text not searchable")
		}
	})
	policySQL(t, s, "UPDATE plugin_installations SET package_sha256=$1 WHERE id=$2", strings.Repeat("b", 64), p["id"])
	policySQL(t, s, "UPDATE rag_folders SET next_scan_at=now() WHERE id=$1", folder["id"])
	if !s.processRAGFolder(ctx) {
		t.Fatal("upgraded reader not scanned")
	}
	job := ragReaderJob(t, s)
	if job["digest"] != strings.Repeat("b", 64) || job["state"] != "WAITING" {
		t.Fatal("upgrade did not re-extract", job)
	}
	ragJob(t, s, func(q *request) {
		if len(workflowRecords(q.ragSearch("cobalt", nil, true, 10)["items"])) != 0 {
			t.Fatal("stale extraction leaked into search")
		}
	})
	step = ragReaderClaim(t, s, p)
	ragReaderComplete(t, s, p, step, "Synthetic cobalt document")
	s.processRAGFileExtraction(ctx)
	ragJob(t, s, func(q *request) {
		if len(workflowRecords(q.ragSearch("cobalt", nil, true, 10)["items"])) == 0 {
			t.Fatal("same-text upgrade did not restore search")
		}
	})
}
