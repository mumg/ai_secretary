package server

import (
	"context"
	"encoding/base64"
	"testing"
)

func TestSourceDocumentUsesBinaryConverter(t *testing.T) {
	s, p := binaryToolFixture(t)
	source := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_documents", "label": "Synthetic documents", "permissions": []string{pluginTaskWrite, pluginDocumentExtract}}, 201).(map[string]any))
	invoke := func(body M, status int) M {
		return signedPluginPathCall(t, s, "synthetic_documents", str(source, "secret"), newID(), "documents:extract", body, status)
	}
	data := base64.StdEncoding.EncodeToString([]byte("Synthetic source bytes"))
	queued := invoke(M{"filename": "sample.DOCX", "data_base64": data}, 202)
	if queued["pending"] != true {
		t.Fatal(queued)
	}
	again := invoke(M{"filename": "sample.DOCX", "data_base64": data}, 202)
	if again["request_id"] != queued["request_id"] {
		t.Fatal("Duplicate conversion", again)
	}
	var run string
	ragJob(t, s, func(q *request) {
		run = str(q.one("SELECT run_id FROM source_file_extractions WHERE id=$1", queued["request_id"]), "run_id")
	})
	s.drainWorkflow(context.Background(), run)
	step := obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")
	if step["input"] != nil || str(obj(obj(step, "binary_inputs"), str(queued, "request_id")), "data_base64") != data {
		t.Fatal("Wrong binary input", step)
	}
	foreign := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "other_documents", "label": "Other documents", "permissions": []string{pluginTaskWrite, pluginDocumentExtract}}, 201).(map[string]any))
	signedPluginPathCall(t, s, "other_documents", str(foreign, "secret"), newID(), "documents:extract", M{"request_id": queued["request_id"]}, 404)
	ragReaderInvoke(t, s, p, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{"text": "Converted source text", "truncated": false}}, 200)
	s.drainWorkflow(context.Background(), run)
	result := invoke(M{"request_id": queued["request_id"]}, 200)
	if result["text"] != "Converted source text" || result["truncated"] != false {
		t.Fatal(result)
	}
	ragJob(t, s, func(q *request) {
		job := q.one("SELECT source_id,payload IS NULL AS released FROM source_file_extractions WHERE id=$1", queued["request_id"])
		if job["source_id"] == nil || !boolean(job, "released") {
			t.Fatal(job)
		}
	})
}

func TestSourceDocumentExpiresAndCancelsConversion(t *testing.T) {
	s, p := binaryToolFixture(t)
	source := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_documents", "label": "Synthetic documents", "permissions": []string{pluginTaskWrite, pluginDocumentExtract}}, 201).(map[string]any))
	queued := signedPluginPathCall(t, s, "synthetic_documents", str(source, "secret"), newID(), "documents:extract", M{"filename": "sample.docx", "data_base64": base64.StdEncoding.EncodeToString([]byte("Source bytes"))}, 202)
	policySQL(t, s, "UPDATE source_file_extractions SET deadline=now()-interval '1 second' WHERE id=$1", queued["request_id"])
	ragJob(t, s, func(q *request) {
		if !q.expireSourceFileExtraction() {
			t.Fatal("Expired conversion not handled")
		}
		job := q.one("SELECT state,payload IS NULL AS released,run_id FROM source_file_extractions WHERE id=$1", queued["request_id"])
		if job["state"] != "FAILED" || !boolean(job, "released") {
			t.Fatal(job)
		}
		if q.one("SELECT state FROM wf_runs WHERE id=$1", job["run_id"])["state"] != "CANCELLED" {
			t.Fatal("Run not cancelled")
		}
	})
	if len(obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")) != 0 {
		t.Fatal("Expired input claimed")
	}
}
