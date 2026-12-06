package server

import "time"

func workflowBackgroundDefaults() []M {
	out := []M{}
	for _, d := range []struct {
		id, name, event string
		steps           []string
	}{
		{"meeting_mail", "Отправка результата встречи", "meeting_mail.created", []string{"core.condition", "core.javascript", "core.send_mail"}},
		{"chat", "Ответ на вопрос по материалам", "chat.requested", []string{"builtin.chat.answer", "builtin.chat.save"}},
		{"rag", "Индексация документов", "document.index_requested", []string{"builtin.rag.lexical", "builtin.rag.embedding"}},
		{"focused_tasks", "Уточняющее выделение задач", "task_extraction.requested", []string{"builtin.focused_tasks"}},
		{"thread_topics", "Резюме и темы переписки", "thread_topics.requested", []string{"builtin.thread.analyze", "builtin.thread.save"}},
		{"meeting_context", "Подготовка к встрече", "meeting_context.requested", []string{"builtin.context.analyze", "builtin.context.save"}},
	} {
		types := append([]string{"core.trigger"}, d.steps...)
		types = append(types, "core.finish")
		g := workflowLinear(types)
		g.Nodes[0].Parameters = M{"object_type": workflowObjectType(d.event)}
		if d.id == "rag" {
			// Keep existing node IDs stable so template updates preserve user edits.
			analysis := g.Nodes[2]
			analysis.ID, analysis.Type, analysis.Name = "knowledge-analysis", "builtin.rag.analyze", "Анализ документа и обновление памяти"
			analysis.Position = []float64{360, 180}
			g.Nodes = append(g.Nodes, analysis)
			g.Connections[analysis.ID] = g.Connections[g.Nodes[1].ID]
			g.Connections[g.Nodes[1].ID] = map[string][][]workflowConnection{"main": {{{Node: analysis.ID, Type: "main"}}}}
		}
		if d.id == "meeting_mail" {
			g.Nodes[1].Parameters = M{"path": "original.status", "operator": "equals", "value": "PENDING"}
			g.Connections["step-1"]["main"] = append(g.Connections["step-1"]["main"], []workflowConnection{{Node: "step-4", Type: "main"}})
			g.Nodes[2].Name = "Подготовить параметры письма"
			g.Nodes[2].Parameters = M{"code": `const mailing = envelope.original;
context.outgoing = {
 source_id: mailing.source_id, to: mailing.recipients,
 subject: mailing.subject, body: mailing.body,
 draft_only: mailing.draft_only, inline_images: mailing.inline_images
};`}
			g.Nodes[3].Parameters = M{"source_id": "=context.outgoing.source_id", "to": "=context.outgoing.to", "subject": "=context.outgoing.subject", "body": "=context.outgoing.body", "draft_only": "=context.outgoing.draft_only", "inline_images": "=context.outgoing.inline_images", "append_signature": false}
		}
		out = append(out, M{"id": "builtin." + d.id, "name": d.name, "description": "Перенесённый процесс фоновой обработки", "graph": g})
	}
	return out
}
func (q *request) workflowStartBackground(event, kind, id string, original M) string {
	q.workflowSeed()
	signature := M{}
	switch kind {
	case "document_index":
		signature = pick(original, "version")
	case "thread_topics":
		signature = pick(original, "topic_summary_target_version", "topic_summary_target_count")
	case "focused_tasks":
		signature = pick(original, "content_hash", "semantic_version")
	case "meeting_context":
		signature = pick(original, "requested_at", "title")
	}
	revision := hash(signature)
	active := q.wfRows(`SELECT * FROM wf_runs WHERE definition_id IN (SELECT id FROM wf_definitions WHERE deleted_at IS NULL) AND mode='live' AND object_type=$1 AND object_id=$2 AND input->'source'->>'revision'=$3 AND state NOT IN ('COMPLETED','CANCELLED','REJECTED') ORDER BY created_at DESC LIMIT 1`, kind, id, revision)
	if len(active) > 0 {
		q.wfExec(`UPDATE wf_steps SET next_at=now() WHERE run_id=$1 AND state='RETRY'`, active[0]["id"])
		if active[0]["state"] == "FAILED" {
			q.workflowResume(active[0])
		}
		return str(active[0], "id")
	}
	env := M{"date": original["updated_at"], "source": M{"id": original["source_id"], "kind": event, "object_id": id, "revision": original["updated_at"]}, "sender": nil, "participants": []any{}, "title": str(original, "title"), "original": original, "context": M{}}
	if kind == "focused_tasks" {
		env = workflowEventEnvelope(original)
	}
	obj(env, "source")["revision"] = revision
	bindings := q.workflowBindings(event, str(original, "source_id"))
	if len(bindings) == 0 {
		fail(409, "No active workflow for "+event)
	}
	first := ""
	key := event + ":" + id + ":" + newID()
	for _, b := range bindings {
		r := q.workflowStart(b.definition, b.graph, b.node.ID, env, key, "live", kind, id, "", nil)
		if first == "" {
			first = str(r, "id")
		}
	}
	return first
}
func (q *request) workflowResume(run M) {
	for _, definition := range q.wfRows(`WITH RECURSIVE tree AS (SELECT id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id FROM wf_runs r JOIN tree t ON r.parent_id=t.id) SELECT d.deleted_at FROM wf_definitions d JOIN wf_runs r ON r.definition_id=d.id JOIN tree t ON t.id=r.id ORDER BY d.id FOR KEY SHARE OF d`, run["id"]) {
		workflowRequireEditable(definition)
	}
	q.wfExec(`WITH RECURSIVE tree AS (SELECT id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id FROM wf_runs r JOIN tree t ON r.parent_id=t.id) UPDATE wf_steps SET state='PENDING',operation=jsonb_set(operation,'{retry_base}',to_jsonb(attempts)),error='',lease_token=NULL,lease_until=NULL,next_at=now(),updated_at=now() WHERE run_id IN(SELECT id FROM tree) AND state='FAILED'`, run["id"])
	q.wfExec(`WITH RECURSIVE tree AS (SELECT id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id FROM wf_runs r JOIN tree t ON r.parent_id=t.id) UPDATE wf_runs SET state='PENDING',error='',updated_at=now() WHERE id IN(SELECT id FROM tree) AND state='FAILED'`, run["id"])
	q.wfHistory(run["id"], nil, "", "resumed", M{})
	if run["legacy_run_id"] != nil {
		q.exec(`UPDATE workflow_runs SET state='PENDING',attempts=0,error='',next_at=now() WHERE id=$1 AND state='FAILED'`, run["legacy_run_id"])
	}
	if run["object_type"] == "event" {
		q.exec(`UPDATE communication_events SET analysis_state='PENDING',analysis_error=NULL,next_analysis_at=now() WHERE id=$1 AND wf_run_id=$2`, run["object_id"], run["id"])
	}
}
func (q *request) workflowBackgroundNode(n workflowNode, env M) bool {
	original, c := obj(env, "original"), obj(env, "context")
	switch n.Type {
	case "builtin.chat.save":
		result := obj(c, "chat_answer")
		q.chatSaveExecutionContext(original, c)
		q.updateChatRequest(original["id"], M{"status": "COMPLETED", "answer": result["answer"], "references": result["references"], "error": nil, "next_attempt_at": nil, "completed_at": time.Now(), "context_valid": true})
		live := &chatLiveWriter{server: q.server, ctx: q.Context, id: original["id"]}
		live.publish(chatUpdate{Stage: "complete", Message: "Ответ готов", Answer: str(result, "answer")})
	case "builtin.rag.lexical":
		q.workflowRAGLexical(env)
	case "builtin.rag.analyze":
		q.workflowRAGAnalyze(env)
	case "builtin.rag.embedding":
		q.workflowRAGEmbedding(env)
	case "builtin.focused_tasks":
		q.completeTaskExtraction(original)
		c["analysis"] = q.get("communication_events", original["id"])["analysis_result"]
	case "builtin.thread.analyze":
		q.requireCurrentThreadTopics(original)
		c["thread_analysis"] = q.analyzeThreadTopics(original)
	case "builtin.thread.save":
		q.exec("SELECT id FROM conversation_threads WHERE id=$1 FOR UPDATE", original["id"])
		q.requireCurrentThreadTopics(original)
		r := obj(c, "thread_analysis")
		q.update("conversation_threads", original["id"], M{"topics": r["topics"], "topic_changes": r["changes"], "summary": r["overview"], "summary_model": obj(q.settings(), "llm")["model"], "summarized_at": q.now(), "topic_summary_version": threadTopicsRevision, "topic_summary_event_count": original["topic_summary_target_count"], "topic_summary_status": "READY", "topic_summary_error": nil, "topic_summary_retry_at": nil, "topic_summary_attempts": 0})
	case "builtin.context.analyze":
		c["meeting_context"] = q.archiveAnswer(M{"query": original["title"], "history": []any{}, "tag_ids": []any{}, "literal_topic": true, "before": q.now()}, nil)
	case "builtin.context.save":
		id := original["meeting_id"]
		if id == nil {
			id = original["id"]
		}
		answer := obj(c, "meeting_context")
		q.exec(`UPDATE meeting_contexts SET status=CASE WHEN json_array_length($3::json)>0 THEN 'READY' ELSE 'EMPTY' END,summary=$2,"references"=$3,input_fingerprint=$4,generated_at=now(),notify_after=CASE WHEN requested_at IS NOT NULL THEN now() ELSE NULL END,next_refresh_at=now()+interval '15 minutes',error=NULL,updated_at=now() WHERE meeting_id=$1`, id, answer["answer"], workflowJSON(answer["references"]), hash(answer))
	default:
		return false
	}
	env["context"] = c
	return true
}
func (q *request) workflowDomainFailure(run M, state, detail string, attempt float64) {
	if run["mode"] != "live" || run["parent_id"] != nil && run["object_type"] == "chat" {
		return
	}
	switch str(run, "object_type") {
	case "chat":
		if boolean(q.one(`SELECT EXISTS(SELECT 1 FROM chat_requests WHERE id=$1 AND control_state='CANCELLED') AS cancelled`, run["object_id"]), "cancelled") {
			return
		}
		q.exec(`UPDATE chat_requests SET status=CASE WHEN $3='FAILED' THEN 'FAILED' ELSE 'PENDING' END,error=$2,next_attempt_at=CASE WHEN $3='FAILED' THEN NULL ELSE now()+interval '10 seconds' END,updated_at=now() WHERE id=$1 AND control_state<>'CANCELLED'`, run["object_id"], detail, state)
		q.historyEvent(run["object_id"], "workflow.failure", M{"run_id": run["id"], "state": state, "error": detail, "attempt": attempt})
		live := &chatLiveWriter{server: q.server, ctx: q.Context, id: run["object_id"]}
		stage, message := "retrying", "Повторю запрос после ошибки модели"
		if state == "FAILED" {
			stage, message = "failed", "Обработка завершилась ошибкой"
		}
		live.publish(chatUpdate{Stage: stage, Message: message})
	case "document_index":
		q.exec(`UPDATE rag_documents SET state='FAILED',error=$2,attempts=attempts+1,retry_at=CASE WHEN $3='FAILED' THEN NULL ELSE now()+interval '10 seconds' END WHERE id=$1 AND version=$4`, run["object_id"], detail, state, obj(obj(run, "input"), "original")["version"])
	case "thread_topics":
		original := obj(obj(run, "input"), "original")
		q.exec(`UPDATE conversation_threads SET topic_summary_status='FAILED',topic_summary_error=$2,topic_summary_retry_at=CASE WHEN $3='FAILED' THEN NULL ELSE now()+interval '10 seconds' END,updated_at=now()
 WHERE id=$1 AND topic_summary_status IN ('PROCESSING','FAILED') AND topic_summary_target_version=$4 AND topic_summary_target_count=$5`,
			run["object_id"], detail, state, original["topic_summary_target_version"], original["topic_summary_target_count"])
	case "meeting_context":
		q.exec(`UPDATE meeting_contexts SET status=CASE WHEN $3='FAILED' THEN 'FAILED' ELSE 'PROCESSING' END,error=$2,updated_at=now() WHERE meeting_id=$1`, run["object_id"], detail, state)
	case "focused_tasks":
		event := q.get("communication_events", run["object_id"])
		analysis := obj(event, "analysis_result")
		analysis["task_extraction"] = M{"status": "PENDING", "attempts": attempt, "error": detail, "next_at": time.Now().Add(10 * time.Second)}
		q.update("communication_events", run["object_id"], M{"analysis_result": analysis})
	}
}
