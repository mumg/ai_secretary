package server

import (
	"encoding/base64"
	"strings"
)

func (q *request) sourceFileExtract(source M, filename string, data []byte, reader M) M {
	key, digest := ragReaderKey(reader), ragDigest(string(data))
	rows := q.rows("SELECT * FROM source_file_extractions WHERE source_plugin_id=$1 AND filename=$2 AND file_hash=$3 AND reader_key=$4 FOR UPDATE", source["id"], filename, digest, key)
	if len(rows) > 0 {
		return q.sourceFileResult(source, str(rows[0], "id"))
	}
	if !boolean(q.one("SELECT pg_try_advisory_xact_lock(hashtext('rag-file-input-budget')) AS locked"), "locked") {
		fail(503, "Document conversion queue is busy")
	}
	usage := q.one("SELECT count(*) AS count,coalesce(sum(octet_length(payload)),0) AS bytes FROM (SELECT payload FROM rag_file_extractions WHERE payload IS NOT NULL UNION ALL SELECT payload FROM source_file_extractions WHERE payload IS NOT NULL) inputs")
	if num(usage, "count") >= 32 || num(usage, "bytes")+float64(len(data)) > 128<<20 {
		fail(503, "Document conversion queue is full")
	}
	id := newID()
	q.exec(`INSERT INTO source_file_extractions(id,source_plugin_id,source_id,plugin_id,tool_id,digest,reader_key,filename,media_type,file_hash,payload)
 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, id, source["id"], source["source_id"], reader["plugin_id"], reader["id"], reader["digest"], key, filename, ragFileMIME(filename), digest, data)
	run := q.ragStartReaderRun(id, filename, digest, str(source, "source_id"), "rag_source_file", reader)
	q.exec("UPDATE source_file_extractions SET run_id=$2 WHERE id=$1", id, run["id"])
	q.status = 202
	return M{"pending": true, "request_id": id}
}
func (q *request) sourceFileResult(source M, id string) M {
	if !validUUID(id) {
		fail(422, "Invalid extraction request")
	}
	job := q.one("SELECT * FROM source_file_extractions WHERE id=$1 AND source_plugin_id=$2 FOR UPDATE", id, source["id"])
	if job["state"] == "COMPLETED" {
		return obj(job, "result")
	}
	if job["state"] == "FAILED" {
		fail(502, "Document conversion failed")
	}
	runs := q.wfRows("SELECT state,output FROM wf_runs WHERE id=$1", job["run_id"])
	if len(runs) > 0 && runs[0]["state"] == "COMPLETED" {
		result := obj(obj(obj(runs[0], "output"), "context"), "tool_result")
		text := str(result, "text")
		truncated, valid := result["truncated"].(bool)
		if valid && strings.TrimSpace(text) != "" && len([]rune(text)) <= 200000 {
			result = M{"text": text, "truncated": truncated}
			q.exec("UPDATE source_file_extractions SET state='COMPLETED',payload=NULL,result=$2 WHERE id=$1", id, workflowJSON(result))
			return result
		}
	}
	if len(runs) == 0 || runs[0]["state"] == "FAILED" || runs[0]["state"] == "CANCELLED" || runs[0]["state"] == "REJECTED" || runs[0]["state"] == "COMPLETED" {
		q.exec("UPDATE source_file_extractions SET state='FAILED',payload=NULL,error='Document conversion failed' WHERE id=$1", id)
		q.status = 502
		return M{"detail": "Document conversion failed"}
	}
	q.status = 202
	return M{"pending": true, "request_id": id}
}
func (q *request) pluginSourceFileInput(plugin, step M, id string) M {
	if !validUUID(id) {
		return nil
	}
	rows := q.rows(`SELECT j.id,j.filename,j.media_type,j.file_hash,encode(j.payload,'base64') AS data_base64 FROM source_file_extractions j
 JOIN plugin_installations owner ON owner.id=j.source_plugin_id JOIN communication_sources s ON s.id=j.source_id
 WHERE j.id=$1 AND j.run_id=$2 AND j.plugin_id=$3 AND j.digest=$4 AND j.tool_id=$5 AND j.state='WAITING' AND j.payload IS NOT NULL
 AND owner.enabled AND s.enabled AND NOT s.configuration_deleted AND j.deadline>now()`, id, step["run_id"], plugin["id"], plugin["package_sha256"], obj(step, "operation")["component"])
	if len(rows) == 0 {
		return nil
	}
	row := rows[0]
	data, err := base64.StdEncoding.DecodeString(str(row, "data_base64"))
	if err != nil || len(data) > maxPluginFileBytes || ragDigest(string(data)) != row["file_hash"] {
		fail(409, "Invalid extraction input")
	}
	return M{"file": M{"id": id, "filename": row["filename"], "media_type": row["media_type"], "size_bytes": len(data), "sha256": row["file_hash"]}, "data_base64": base64.StdEncoding.EncodeToString(data)}
}
func (q *request) expireSourceFileExtraction() bool {
	orphans := q.wfRows(`SELECT * FROM wf_runs r WHERE r.object_type='rag_source_file' AND r.state NOT IN ('COMPLETED','FAILED','CANCELLED','REJECTED') AND NOT EXISTS(SELECT 1 FROM source_file_extractions j WHERE j.run_id=r.id) LIMIT 1 FOR UPDATE SKIP LOCKED`)
	if len(orphans) > 0 {
		q.workflowCancel(orphans[0], true)
		return true
	}
	jobs := q.rows(`SELECT j.* FROM source_file_extractions j LEFT JOIN plugin_installations p ON p.id=j.plugin_id
 LEFT JOIN plugin_installations owner ON owner.id=j.source_plugin_id LEFT JOIN communication_sources s ON s.id=j.source_id
 WHERE j.state='WAITING' AND (j.deadline<now() OR p.id IS NULL OR NOT p.enabled OR p.package_sha256<>j.digest OR NOT owner.enabled OR NOT s.enabled OR s.configuration_deleted)
 LIMIT 1 FOR UPDATE OF j SKIP LOCKED`)
	if len(jobs) > 0 {
		q.ragCancelFileRun(jobs[0])
		q.exec("UPDATE source_file_extractions SET state='FAILED',payload=NULL,error='Source or converter unavailable' WHERE id=$1", jobs[0]["id"])
		return true
	}
	// Bound retention of completed text and failed deduplication entries.
	tag, err := q.db.Exec(q.Context, "DELETE FROM source_file_extractions WHERE deadline<now() AND state<>'WAITING'")
	check(err)
	return tag.RowsAffected() > 0
}
