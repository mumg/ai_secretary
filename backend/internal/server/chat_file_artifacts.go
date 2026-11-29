package server

import (
	"strings"
	"unicode/utf8"
)

func (q *request) artifactEvent(original M, kind string, data M) {
	session := q.previewSession(original)
	q.one("SELECT id FROM chat_sessions WHERE id=$1 FOR NO KEY UPDATE", session)
	previous := ""
	if rows := q.rows("SELECT hash FROM chat_artifact_events WHERE session_id=$1 ORDER BY id DESC LIMIT 1", session); len(rows) > 0 {
		previous = str(rows[0], "hash")
	}
	digest := hash(M{"session_id": session, "request_id": original["id"], "kind": kind, "data": data, "previous_hash": previous})
	q.exec("INSERT INTO chat_artifact_events(session_id,request_id,kind,data,previous_hash,hash) VALUES($1,$2,$3,$4,$5,$6)", session, original["id"], kind, workflowJSON(data), previous, digest)
	q.chatActivity(original["id"], newID(), "artifact_event", artifactEventTitle(kind), M{"kind": kind, "data": data, "hash": digest})
}

func artifactEventTitle(kind string) string {
	switch kind {
	case "plan.created", "plan.revised":
		return "План работы с артефактом сохранён"
	case "artifact.saved":
		return "Рабочий результат сохранён"
	case "artifact.updated":
		return "Новая ревизия рабочего результата сохранена"
	case "step.failed":
		return "Шаг требует исправления"
	case "preview.attached":
		return "Результат показан в чате"
	case "skills.loaded":
		return "Правила оформления загружены"
	default:
		return "Выполняю план подготовки результата"
	}
}

func (q *request) artifactRevision(original M, id string, revision int, lock bool) M {
	if !validUUID(id) {
		fail(404, "Артефакт не найден")
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF a"
	}
	rows := q.rows("SELECT a.id,a.title,a.current_revision,r.* FROM chat_artifacts a JOIN chat_artifact_revisions r ON r.artifact_id=a.id AND r.revision=CASE WHEN $3::integer=0 THEN a.current_revision ELSE $3 END WHERE a.session_id=$1 AND a.id=$2"+suffix, q.previewSession(original), id, revision)
	if len(rows) == 0 {
		fail(404, "Артефакт не найден в текущем чате")
	}
	return rows[0]
}

func (q *request) artifactIndex(original M) []M {
	return q.rows(`SELECT a.id,a.title,a.current_revision AS revision,r.media_type,r.validation,
 r.file_id,r.context_id,r.context_revision,r.source_ref,r.skill_refs
 FROM chat_artifacts a JOIN chat_artifact_revisions r ON r.artifact_id=a.id AND r.revision=a.current_revision
 WHERE a.session_id=$1 ORDER BY a.updated_at DESC LIMIT 12`, q.previewSession(original))
}

// File-backed artifact heads follow editor saves. The previous artifact keeps
// its original file, model validation and previews.
func (q *request) chatPublishEditorArtifactRevision(file M) {
	q.exec(`WITH heads AS (
 SELECT a.id,a.current_revision,r.file_id,r.request_id,r.skill_refs
 FROM chat_artifacts a JOIN chat_artifact_revisions r ON r.artifact_id=a.id AND r.revision=a.current_revision
 JOIN plugin_editor_versions v ON v.file_id=r.file_id
 JOIN chat_session_files sf ON sf.session_id=a.session_id AND sf.file_id=$1
 WHERE v.document_id=$2
 ORDER BY a.id FOR UPDATE OF a
), added AS (
 INSERT INTO chat_artifact_revisions(artifact_id,revision,media_type,file_id,source_ref,skill_refs,validation,request_id)
 SELECT id,current_revision+1,$3,$1,
   jsonb_build_object('kind','editor_save','file_id',file_id,'artifact_id',id,'revision',current_revision),
   skill_refs,jsonb_build_object('status','editor_validated','sha256',$4::text),request_id
 FROM heads RETURNING artifact_id,revision
) UPDATE chat_artifacts a SET current_revision=added.revision,updated_at=clock_timestamp()
 FROM added WHERE a.id=added.artifact_id`, file["id"], obj(file, "editor")["document_id"], file["media_type"], file["sha256"])
}

// A logical ID stays stable; each accepted update appends one immutable
// snapshot and advances a checked current_revision pointer in the same tx.
func (q *request) artifactPublish(original M, id string, expected int, title, media string, file, working, source, validation M, skills []M) M {
	session := q.previewSession(original)
	if id == "" {
		id = newID()
		q.exec("INSERT INTO chat_artifacts(id,session_id,title) VALUES($1,$2,$3)", id, session, title)
	}
	row := q.one("SELECT * FROM chat_artifacts WHERE id=$1 AND session_id=$2 FOR UPDATE", id, session)
	if int(num(row, "current_revision")) != expected {
		fail(409, "Артефакт изменился; загрузите актуальную ревизию перед сохранением")
	}
	if strings.TrimSpace(title) == "" || len([]rune(title)) > 500 || !strings.Contains(media, "/") {
		fail(422, "Некорректное описание артефакта")
	}
	var fileID, contextID, contextRevision any
	if file != nil {
		fileID = file["id"]
		q.one("SELECT f.id FROM plugin_files f JOIN chat_session_files c ON c.file_id=f.id WHERE c.session_id=$1 AND f.id=$2 AND f.deleted_at IS NULL", session, fileID)
	}
	if working != nil {
		contextID = working["id"]
		contextRevision = working["revision"]
		q.chatContextRecord(str(working, "id"), session, false)
	}
	if source == nil {
		source = M{}
	}
	if validation == nil {
		validation = M{}
	}
	if file != nil {
		validation["sha256"] = file["sha256"]
		if len(obj(validation, "format")) == 0 {
			validation["format"] = artifactFormat(media, q.artifactPipelineCatalog())
		}
	}
	revision := expected + 1
	var snapshot any
	if working != nil {
		snapshot = workflowJSON(working["value"])
	}
	q.exec("INSERT INTO chat_artifact_revisions(artifact_id,revision,media_type,file_id,context_id,context_revision,source_ref,skill_refs,validation,request_id,value_snapshot) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)", id, revision, media, fileID, contextID, contextRevision, workflowJSON(source), workflowJSON(skills), workflowJSON(validation), original["id"], snapshot)
	q.exec("UPDATE chat_artifacts SET current_revision=$2,title=$3,updated_at=now() WHERE id=$1", id, revision, title)
	result := q.artifactRevision(original, id, revision, false)
	kind := "artifact.saved"
	if expected > 0 {
		kind = "artifact.updated"
	}
	q.artifactEvent(original, kind, pick(result, "id", "revision", "title", "media_type", "file_id", "context_id", "context_revision", "source_ref", "validation"))
	return result
}

func (q *request) artifactLoad(original, ref M) M {
	revision := q.artifactRevision(original, str(ref, "id"), int(num(ref, "revision")), false)
	loaded := pick(revision, "id", "title", "revision", "media_type", "source_ref", "skill_refs", "validation")
	if validUUID(str(revision, "file_id")) {
		file := q.one("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL", revision["file_id"])
		data := q.pluginFileReadBytes(file)
		loaded["file"] = q.pluginFileMetadata(file)
		if utf8.Valid(data) && !strings.ContainsRune(string(data), 0) {
			loaded["content"] = string(data)
		}
	}
	if validUUID(str(revision, "context_id")) {
		if snapshot := obj(revision, "value_snapshot"); len(snapshot) > 0 {
			loaded["value"] = snapshot
			return loaded
		}
		working := q.chatContextRecord(str(revision, "context_id"), q.previewSession(original), false)
		if int(num(working, "revision")) != int(num(revision, "context_revision")) {
			fail(409, "Рабочее содержимое артефакта изменилось")
		}
		loaded["value"] = working["value"]
	}
	return loaded
}
