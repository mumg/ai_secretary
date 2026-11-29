package server

const chatEditorChangesInstruction = `editor_changes.items сообщает о версиях, которые пользователь сохранил в редакторе и которые ещё не были переданы модели в завершённом запросе. Для продолжения работы с этим документом используй current_file_id и current_revision. previous_file_id — версия на момент последнего снимка, user_saved_file_id — версия, созданная ручным сохранением. Старые предпросмотры, выгрузки, исходники шагов и черновики не включают ручную правку автоматически. Если изменение важно для задачи, прочитай актуальный файл подходящим инструментом. Ручное сохранение является фактом о документе и само по себе не расширяет поручение.`

// Capture the committed version pointers in one database statement alongside
// the completed response. A retry cannot replace the original snapshot.
func (q *request) chatSaveArtifactSnapshot(row M) {
	session := str(row, "session_id")
	if !validUUID(session) {
		return
	}
	q.wfExec(`WITH files AS (
 SELECT f.id AS file_id, d.id AS document_id, COALESCE(v.revision,1) AS revision
 FROM chat_session_files sf JOIN plugin_files f ON f.id=sf.file_id
 LEFT JOIN plugin_editor_versions v ON v.file_id=f.id
 LEFT JOIN plugin_editor_documents d ON d.id=v.document_id
 WHERE sf.session_id=$2 AND f.deleted_at IS NULL AND (d.id IS NULL OR d.current_file_id=f.id)
   AND NOT EXISTS (SELECT FROM chat_preview_pages p WHERE p.image_file_id=f.id)
   AND NOT EXISTS (SELECT FROM plugin_editor_previews p WHERE p.image_file_id=f.id)
), plugin_versions AS (
 SELECT DISTINCT ON (result->>'resource_id') result->>'resource_id' AS resource_id,
        result->'draft_revision' AS revision
 FROM chat_requests c JOIN wf_runs r ON r.object_type='chat' AND r.object_id=c.id::text AND r.mode='live'
 JOIN wf_steps s ON s.run_id=r.id AND s.state='COMPLETED' AND s.node_id='step-1'
 CROSS JOIN LATERAL (SELECT s.output#>'{context,tool_result}' AS result) tool
 WHERE c.session_id=$2 AND (c.created_at,c.id)<=($3::timestamptz,$1)
   AND jsonb_typeof(result->'resource_id')='string'
   AND jsonb_typeof(result->'draft_revision') IN ('number','string')
 ORDER BY result->>'resource_id',s.updated_at DESC,s.id DESC
)
INSERT INTO chat_artifact_snapshots(request_id,versions) VALUES($1,jsonb_build_object(
 'files',COALESCE((SELECT jsonb_agg(row_to_json(f) ORDER BY f.file_id) FROM files f),'[]'),
 'artifacts',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'revision',current_revision) ORDER BY id)
   FROM chat_artifacts WHERE session_id=$2 AND current_revision>0),'[]'),
 'working',COALESCE((SELECT jsonb_agg(jsonb_build_object('id',id,'revision',revision) ORDER BY id)
   FROM chat_context_items WHERE session_id=$2 AND COALESCE(value->>'kind','') NOT IN ($4,$5,$6)),'[]'),
 'plugin_resources',COALESCE((SELECT jsonb_agg(row_to_json(p) ORDER BY p.resource_id) FROM plugin_versions p),'[]')
)) ON CONFLICT (request_id) DO NOTHING`, row["id"], session, row["created_at"], chatDecisionMemoryKind, chatArtifactKind, chatExecutionContextKind)
}

func (q *request) chatEditorChanges(row M) M {
	if !validUUID(str(row, "session_id")) {
		return nil
	}
	changes := q.rows(`WITH previous AS (
 SELECT r.id, s.versions
 FROM chat_requests r JOIN chat_artifact_snapshots s ON s.request_id=r.id
 WHERE r.session_id=$1 AND (r.created_at,r.id)<($2::timestamptz,$3::uuid)
 ORDER BY s.captured_at DESC,r.id DESC LIMIT 1
), seen AS (
 SELECT e.document_id,max(e.revision) AS revision
 FROM chat_requests r JOIN chat_editor_context_seen e ON e.request_id=r.id
 WHERE r.session_id=$1 AND r.status='COMPLETED' AND (r.created_at,r.id)<($2::timestamptz,$3::uuid)
 GROUP BY e.document_id
)
SELECT p.id AS snapshot_request_id, d.id AS document_id, f.filename, f.media_type,
       b.file_id AS previous_file_id, b.revision AS previous_revision,
       e.file_id AS user_saved_file_id, e.revision AS user_saved_revision,
       d.current_file_id, d.revision AS current_revision
FROM chat_session_files sf
JOIN plugin_editor_versions head ON head.file_id=sf.file_id
JOIN plugin_editor_documents d ON d.id=head.document_id AND d.current_file_id=head.file_id
JOIN plugin_files f ON f.id=sf.file_id AND f.deleted_at IS NULL
LEFT JOIN previous p ON true
LEFT JOIN LATERAL jsonb_to_recordset(p.versions->'files') b(document_id uuid,file_id uuid,revision integer)
  ON b.document_id=d.id
LEFT JOIN seen ON seen.document_id=d.id
JOIN LATERAL (
 SELECT v.file_id,v.revision FROM plugin_editor_versions v
 WHERE v.document_id=d.id AND v.saved_by_user AND v.revision>COALESCE(seen.revision,0)
 ORDER BY v.revision DESC LIMIT 1
) e ON true
WHERE sf.session_id=$1 ORDER BY f.created_at DESC,d.id`, row["session_id"], row["created_at"], row["id"])
	if len(changes) == 0 {
		return nil
	}
	result := M{"items": changes}
	if id := changes[0]["snapshot_request_id"]; id != nil {
		result["snapshot_request_id"] = id
	}
	for _, change := range changes {
		delete(change, "snapshot_request_id")
		if change["previous_revision"] == nil {
			delete(change, "previous_revision")
			delete(change, "previous_file_id")
		}
	}
	return result
}

func (q *request) chatRecordEditorContext(requestID any, input M) {
	items := workflowRecords(obj(input, "editor_changes")["items"])
	if len(items) == 0 {
		return
	}
	// A save can commit after the last model call and before the answer.
	// A snapshot can contain that save before the model has seen it.
	q.chatStateExec(`INSERT INTO chat_editor_context_seen(request_id,document_id,revision)
 SELECT $1,document_id,user_saved_revision
 FROM jsonb_to_recordset($2) AS changes(document_id uuid,user_saved_revision integer)
 ON CONFLICT(request_id,document_id) DO UPDATE SET revision=greatest(chat_editor_context_seen.revision,excluded.revision)`,
		requestID, workflowJSON(items))
}
