package server

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func (s *Server) mcpAgentControlTools(sdk *mcp.Server, client string) {
	add := func(name, description string, schema M, invoke mcpAgentHandler) {
		s.mcpAgentTool(sdk, client, &mcp.Tool{Name: name, Description: description, InputSchema: schema}, schema, invoke, mcpAgentReply, false)
	}
	id := mcpAgentUUID()
	offset := M{"type": "integer", "minimum": 0}
	limit := M{"type": "integer", "minimum": 1}
	workspace := toolObject(M{
		"title": M{"type": "string"}, "tag_ids": M{"type": "array", "items": id},
		"all_projects": M{"type": "boolean"},
		"object_type":  M{"type": "string", "enum": []string{"task", "delegation", "result", "review", "thread"}},
		"object_id":    id,
	})
	workspace["dependentRequired"] = M{"object_id": []string{"object_type"}, "object_type": []string{"object_id"}}
	add("workspace.open", "Create an isolated workspace for files, context and related tool calls. An empty tag_ids selects the installation owner's common workspace and permits search across spaces, as in the local product.", workspace, (*request).mcpAgentOpenWorkspace)
	add("secretary.spaces.list", "List project spaces and their IDs for workspace.open.", toolObject(M{"offset": offset}), func(q *request, _ string, a M) M {
		rows := q.rows(`SELECT id,name,parent_id FROM tags ORDER BY name,id`)
		start := int(min(num(a, "offset"), float64(len(rows))))
		return M{"items": rows[start:], "next_offset": nil}
	})
	add("secretary.instructions.read", "Read the installation owner's current AI instructions. Apply them in the external conversation as relevant.", toolObject(M{}), func(q *request, _ string, _ M) M {
		return M{"text": str(q.settings(), "ai_instructions")}
	})
	add("secretary.execution.read", "Read the current status, reviews and complete result by execution_id. Use optional offset and limit only when you want a specific range of the result JSON, counted in Unicode characters.", toolObject(M{
		"execution_id": id, "offset": offset, "limit": limit,
	}, "execution_id"), (*request).mcpAgentReadExecution)
	add("secretary.execution.cancel", "Cancel an execution and its queued child operations. Already completed external effects cannot be undone.", toolObject(M{"execution_id": id}, "execution_id"), func(q *request, client string, a M) M {
		run := q.mcpAgentOwnedRun(client, str(a, "execution_id"), true)
		if !mcpAgentTerminal(str(run, "state")) {
			q.workflowCancel(run, true)
			run["state"] = "CANCELLED"
		}
		return mcpAgentExecutionInfo(run)
	})
	add("secretary.review.resolve", "Submit your decision for a review explicitly returned by a tool call or execution.read.", toolObject(M{
		"review_id": id, "revision": M{"type": "integer", "minimum": 1},
		"status": M{"type": "string", "enum": []string{"APPROVED", "REJECTED"}},
		"answer": M{"type": "object", "description": "Review answer accepted by the workflow. For a confirmation gate omit it."},
	}, "review_id", "revision", "status"), (*request).mcpAgentResolveReview)
	add("secretary.file.put", "Upload a file in base64 into a workspace. The HTTP upload_url from workspace.open also accepts the raw file bytes.", toolObject(M{
		"workspace_id": id, "filename": M{"type": "string", "minLength": 1},
		"base64": M{"type": "string", "minLength": 1},
	}, "workspace_id", "filename", "base64"), (*request).mcpAgentPutFile)
	add("secretary.file.read", "Get file metadata and an HTTP download_url for a file in this workspace or an enabled skill resource. Fetch download_url with GET on the MCP server using the client's configured Bearer authorization. The HTTP response contains the file bytes. Optional offset sets the starting byte for the download. Pass file_id directly to tools that accept it.", toolObject(M{
		"workspace_id": id, "file_id": id, "offset": offset,
	}, "workspace_id", "file_id"), (*request).mcpAgentReadFile)
}

func (q *request) mcpAgentOpenWorkspace(client string, args M) M {
	scope := M{"query": "MCP workspace", "tag_ids": args["tag_ids"], "all_projects": boolean(args, "all_projects")}
	for _, id := range stringsArray(scope["tag_ids"]) {
		q.memoryProject(id)
	}
	kind, objectID := str(args, "object_type"), str(args, "object_id")
	if (kind == "") != (objectID == "") {
		fail(422, "Укажите одновременно тип и идентификатор объекта")
	}
	context := q.chatScopedObjectPage(kind, objectID, scope, 0, 30)
	title := strings.TrimSpace(str(args, "title"))
	if title == "" {
		title = "MCP workspace"
	}
	// Context and media executors use these IDs as ownership keys. No queued
	// chat request or chat workflow is created by this anchor.
	session, anchor := newID(), newID()
	q.exec(`INSERT INTO chat_sessions(id,title,tag_ids,all_projects,context_type) VALUES($1,$2,$3,$4,'mcp')`, session, title, workflowJSON(scope["tag_ids"]), scope["all_projects"])
	q.exec(`INSERT INTO chat_requests(id,session_id,query,tag_ids,all_projects,object_context,status,context_valid,completed_at)
VALUES($1,$2,$3,$4,$5,$6,'COMPLETED',false,now())`, anchor, session, title, workflowJSON(scope["tag_ids"]), scope["all_projects"], workflowJSON(context))
	q.exec(`INSERT INTO mcp_agent_workspaces(id,client_id,request_id) VALUES($1,$2,$3)`, session, client, anchor)
	return M{"workspace_id": session, "upload_url": mcpAgentPath + "/workspaces/" + session + "/files",
		"scope": chatSearchScope(scope, q.projectSubtree(stringsArray(scope["tag_ids"])))}
}

func (q *request) mcpAgentWorkspace(client, id string, lock bool) M {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF w"
	}
	rows := q.rows(`SELECT w.id,w.request_id FROM mcp_agent_workspaces w JOIN chat_requests c ON c.id=w.request_id
WHERE w.id=$1 AND w.client_id=$2 AND c.control_state='RUNNING'`+suffix, id, client)
	if len(rows) == 0 {
		fail(404, "Рабочая область MCP недоступна")
	}
	return rows[0]
}

func (q *request) mcpAgentStart(client string, item, envelope M) M {
	w := q.mcpAgentWorkspace(client, str(envelope, "workspace_id"), true)
	id, args := str(item, "id"), obj(envelope, "arguments")
	if issue := workflowSchemaProblem(obj(item, "input_schema"), args); issue != "" {
		fail(422, issue)
	}
	fingerprint := hash(M{"tool": id, "arguments": args})
	key := strings.TrimSpace(str(envelope, "call_key"))
	if key == "" {
		key = newID()
	}
	keyHash := mcpAgentHash(key)
	eventKey := "mcp:" + str(w, "id") + ":" + keyHash
	if rows := q.wfRows(`SELECT c.fingerprint,c.tool_id,r.id,r.state FROM mcp_agent_calls c JOIN wf_runs r ON r.id=c.id
WHERE c.workspace_id=$1 AND r.definition_id='builtin.chat' AND r.event_key=$2 AND r.mode='live'`, w["id"], eventKey); len(rows) > 0 {
		if rows[0]["fingerprint"] != fingerprint {
			fail(409, "Ключ вызова уже использован с другими аргументами")
		}
		info := mcpAgentExecutionInfo(rows[0])
		info["reused"] = true
		return info
	}
	q.workflowSeed()
	original := q.get("chat_requests", w["request_id"])
	if object := obj(original, "object_context"); str(object, "type") != "" {
		original["object_context"] = q.chatScopedObjectPage(str(object, "type"), str(object, "id"), original, 0, 30)
	}
	env := M{"original": original, "context": M{}, "source": M{"kind": "mcp.tool", "object_id": w["id"]},
		"date": q.now(), "title": str(item, "name"), "sender": nil, "participants": []any{}}
	graph := workflowLinear([]string{"core.trigger", id, "core.finish"})
	graph.Nodes[0].Parameters = M{"object_type": "chat"}
	graph.Nodes[1].Name = str(item, "name")
	graph.Nodes[1].TypeVersion = int(num(item, "version"))
	graph.Nodes[1].Parameters = args
	def := q.wfOne(`SELECT * FROM wf_definitions WHERE id='builtin.chat'`)
	run := q.workflowStart(def, graph, graph.Nodes[0].ID, env, eventKey, "live", "chat", str(w, "request_id"), "", nil)
	// Legacy keys were trimmed. A leading space makes stored digests disjoint from them.
	q.exec(`INSERT INTO mcp_agent_calls(id,workspace_id,call_key,tool_id,fingerprint) VALUES($1,$2,$3,$4,$5)`, run["id"], w["id"], " "+keyHash, id, fingerprint)
	if id == "core.system.diagnose" {
		q.grantSystemDiagnostics("chat:" + str(w, "request_id"))
	}
	q.exec("SELECT pg_notify('improver_processing_wake','')")
	run["tool_id"] = id
	return mcpAgentExecutionInfo(run)
}

func (q *request) mcpAgentOwnedRun(client, run string, lock bool) M {
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF r"
	}
	rows := q.wfRows(`SELECT r.*,c.tool_id FROM wf_runs r JOIN mcp_agent_calls c ON c.id=r.id
JOIN mcp_agent_workspaces w ON w.id=c.workspace_id WHERE r.id=$1 AND w.client_id=$2`+suffix, run, client)
	if len(rows) == 0 {
		fail(404, "Вызов MCP недоступен")
	}
	return rows[0]
}

func mcpAgentTerminal(state string) bool {
	switch state {
	case "COMPLETED", "FAILED", "REJECTED", "CANCELLED":
		return true
	}
	return false
}

func mcpAgentExecutionInfo(run M) M {
	state := mcpAgentPublicState(str(run, "state"))
	return M{"execution_id": run["id"], "tool_id": toolPublicID(str(run, "tool_id")), "state": state, "terminal": mcpAgentTerminal(state)}
}

func mcpAgentPublicState(state string) string {
	if state == "PENDING" {
		return "IN_PROGRESS"
	}
	return state
}

func (s *Server) mcpAgentAwaitExecution(ctx context.Context, client string, initial M) (M, error) {
	tick := time.NewTicker(400 * time.Millisecond)
	defer tick.Stop()
	last := initial
	args := M{"execution_id": initial["execution_id"]}
	for ctx.Err() == nil {
		var result M
		_, err := s.job(ctx, func(q *request) bool {
			q.r, _ = ctx.Value(mcpAgentHTTPRequest{}).(*http.Request)
			q.mcpAgentCheckClient(client)
			result = q.mcpAgentReadExecution(client, args)
			return true
		})
		if err != nil {
			return last, err
		}
		if initial["reused"] != nil {
			result["reused"] = initial["reused"]
		}
		last = result
		if boolean(last, "terminal") || boolean(last, "needs_reconciliation") || len(workflowRecords(last["reviews"])) > 0 {
			return last, nil
		}
		select {
		case <-ctx.Done():
		case <-tick.C:
		}
	}
	return last, ctx.Err()
}

func (q *request) mcpAgentReadExecution(client string, args M) M {
	run := q.mcpAgentOwnedRun(client, str(args, "execution_id"), false)
	info := mcpAgentExecutionInfo(run)
	steps := q.wfRows(`SELECT id,node_id,state,nullif(error,'') AS error,operation->>'error_code' AS error_code FROM wf_steps WHERE run_id=$1 AND node_id NOT IN('step-0','step-2') ORDER BY created_at,id`, run["id"])
	info["steps"] = steps
	for _, step := range steps {
		if step["error_code"] == toolNotReachable {
			info["error_code"] = toolNotReachable
		} else {
			delete(step, "error_code")
		}
		step["state"] = mcpAgentPublicState(str(step, "state"))
		if step["state"] == "WAITING_EFFECT" {
			info["needs_reconciliation"] = true
		}
	}
	if run["state"] == "COMPLETED" {
		out := obj(obj(run, "output"), "context")
		result := out["tool_result"]
		if result == nil {
			// Some native components publish to a named context slot instead.
			result = out
		}
		if toolResultNotReachable(obj(M{"result": result}, "result")) {
			info["error_code"] = toolNotReachable
			info["state"] = "FAILED"
		}
		if args["offset"] == nil && args["limit"] == nil {
			info["result"] = result
		} else {
			chars := []rune(string(workflowJSON(result)))
			offset := int(min(num(args, "offset"), float64(len(chars))))
			end := len(chars)
			if args["limit"] != nil {
				end = offset + int(min(num(args, "limit"), float64(end-offset)))
			}
			page := M{"text": string(chars[offset:end]), "offset": offset, "total": len(chars), "next_offset": nil}
			if end < len(chars) {
				page["next_offset"] = end
			}
			info["result_page"] = page
		}
	}
	reviews := []M{}
	for _, item := range q.wfRows(`WITH RECURSIVE tree AS (SELECT id FROM wf_runs WHERE id=$1 UNION ALL SELECT r.id FROM wf_runs r JOIN tree t ON r.parent_id=t.id)
SELECT id FROM wf_reviews WHERE state='PENDING' AND run_id IN(SELECT id FROM tree) ORDER BY created_at,id`, run["id"]) {
		review := pick(q.workflowReview(str(item, "id")), "id", "title", "description", "revision", "fields", "choice", "status")
		if review["status"] == "PENDING" {
			review["status"] = "WAITING_REVIEW"
			reviews = append(reviews, review)
		}
	}
	info["reviews"] = reviews
	return info
}

func (q *request) mcpAgentResolveReview(client string, args M) M {
	review := str(args, "review_id")
	rows := q.wfRows(`WITH RECURSIVE parents AS (
 SELECT r.id,r.parent_id FROM wf_runs r JOIN wf_reviews v ON v.run_id=r.id WHERE v.id=$1
 UNION ALL SELECT r.id,r.parent_id FROM wf_runs r JOIN parents p ON p.parent_id=r.id
) SELECT c.id FROM parents p JOIN mcp_agent_calls c ON c.id=p.id JOIN mcp_agent_workspaces w ON w.id=c.workspace_id WHERE w.client_id=$2`, review, client)
	if len(rows) == 0 {
		fail(404, "Проверка MCP недоступна")
	}
	b := pick(args, "revision", "status")
	for k, v := range obj(args, "answer") {
		if k != "revision" && k != "status" {
			b[k] = v
		}
	}
	return pick(q.workflowReviewDecision(review, b), "id", "status", "revision", "answer")
}

func (q *request) isMCPAgentInvocation(run M, tool string) bool {
	if run["mode"] != "live" || str(obj(obj(run, "input"), "source"), "kind") != "mcp.tool" || !validUUID(str(run, "id")) {
		return false
	}
	return len(q.rows(`SELECT c.id FROM mcp_agent_calls c JOIN mcp_agent_workspaces w ON w.id=c.workspace_id
JOIN mcp_agent_clients a ON a.id=w.client_id WHERE c.id=$1 AND c.tool_id=$2 AND a.revoked_at IS NULL`, run["id"], tool)) > 0
}
