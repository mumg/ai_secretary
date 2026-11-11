package server

// Read only persisted queue state: status must remain available when the
// embedding service is offline, and must never start extraction or inference.
func (q *request) ragQueueStatus() M {
	metrics := q.one(`WITH active_runs AS (
   SELECT r.object_id,r.input->'original'->>'version' AS version,bool_or(EXISTS(SELECT 1 FROM wf_steps step
     WHERE step.run_id=r.id AND step.state='RUNNING' AND step.lease_until>now())) AS running
   FROM wf_runs r WHERE r.object_type='document_index'
     AND r.mode='live' AND r.state NOT IN ('COMPLETED','CANCELLED','REJECTED','FAILED')
   GROUP BY r.object_id,r.input->'original'->>'version'
), documents AS (
 SELECT d.*,w.object_id IS NOT NULL AS active,coalesce(w.running,false) AS running
 FROM rag_documents d LEFT JOIN active_runs w ON w.object_id=d.id::text AND w.version=d.version
 WHERE (d.source_id IS NULL OR EXISTS(SELECT 1 FROM communication_sources s WHERE s.id=d.source_id AND s.enabled))
   AND (d.folder_id IS NULL OR EXISTS(SELECT 1 FROM rag_folders f WHERE f.id=d.folder_id AND f.enabled))
), classified AS (
 SELECT *,CASE
   WHEN metadata->>'stale'='true' THEN 'STALE'
   WHEN running THEN 'PROCESSING'
   WHEN state='FAILED' THEN 'FAILED'
   WHEN state='PENDING' OR active THEN 'PENDING'
   ELSE state END AS queue_state
 FROM documents
)
SELECT count(*) AS rag_total,
 count(*) FILTER(WHERE queue_state='PENDING') AS rag_pending,
 count(*) FILTER(WHERE queue_state='PROCESSING') AS rag_processing,
 count(*) FILTER(WHERE queue_state='READY') AS rag_ready,
 count(*) FILTER(WHERE queue_state='FAILED') AS rag_failed,
 count(*) FILTER(WHERE queue_state='FAILED' AND retry_at IS NOT NULL) AS rag_retry_waiting,
 count(*) FILTER(WHERE queue_state='STALE') AS rag_stale
FROM classified`)
	files := q.one(`SELECT
 count(*) FILTER(WHERE j.state='WAITING' AND NOT EXISTS(SELECT 1 FROM wf_steps step WHERE step.run_id=j.run_id AND step.state='RUNNING' AND step.lease_until>now())) AS rag_files_pending,
 count(*) FILTER(WHERE j.state='WAITING' AND EXISTS(SELECT 1 FROM wf_steps step WHERE step.run_id=j.run_id AND step.state='RUNNING' AND step.lease_until>now())) AS rag_files_processing,
 count(*) FILTER(WHERE j.state='FAILED') AS rag_files_failed
 FROM rag_file_extractions j JOIN rag_folders f ON f.id=j.folder_id
 WHERE f.enabled AND (f.source_id IS NULL OR EXISTS(SELECT 1 FROM communication_sources s WHERE s.id=f.source_id AND s.enabled))`)
	for key, value := range files {
		metrics[key] = value
	}
	return metrics
}
