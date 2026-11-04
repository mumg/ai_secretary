package server

import (
	"context"
	"testing"
)

func TestWorkflowFallbackSeed(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		bindings := q.workflowBindings("merge_request", "synthetic-source")
		if len(bindings) != 1 || bindings[0].definition["id"] != "builtin.unhandled_object" {
			t.Fatal("missing fallback", len(bindings))
		}
	})
}

func TestWorkflowFallbackOnlyForUnsubscribedObjectsAndNoTaskRecursion(t *testing.T) {
	s := testServer(t)
	emit := func(object M) M {
		var run M
		policyJob(t, s, func(q *request) {
			q.workflowEmit("thread.created", object)
			run = q.wfOne(`SELECT * FROM wf_runs WHERE object_id=$1 ORDER BY created_at DESC LIMIT 1`, object["id"])
		})
		return run
	}
	object := M{"id": newID(), "title": "Synthetic unhandled result", "body": "Synthetic meeting result", "created_at": "2026-01-01T10:00:00Z"}
	first := emit(object)
	if first["definition_id"] != "builtin.unhandled_object" {
		t.Fatal("unhandled object did not use base process")
	}
	s.drainWorkflow(context.Background(), str(first, "id"))
	if duplicate := emit(object); duplicate["id"] != first["id"] {
		t.Fatal("duplicate object restarted fallback")
	}
	policyJob(t, s, func(q *request) {
		task := q.one(`SELECT * FROM tasks`)
		if task["title"] != object["title"] || task["description"] != object["body"] {
			t.Fatal("fallback lost object contents")
		}
	})
	g := workflowLinear([]string{"core.trigger", "core.review", "core.finish"})
	g.Nodes[0].Parameters = M{"object_type": "thread"}
	custom := workflowPublishObjectTest(t, s, g)
	object["id"] = newID()
	run := emit(object)
	if run["definition_id"] != custom {
		t.Fatal("fallback ran beside subscriber")
	}
	s.drainWorkflow(context.Background(), str(run, "id"))
	policyJob(t, s, func(q *request) {
		if q.wfOne(`SELECT state FROM wf_runs WHERE id=$1`, run["id"])["state"] != "WAITING_REVIEW" {
			t.Fatal("custom process not running")
		}
		if num(q.wfOne(`SELECT count(*) AS count FROM wf_runs WHERE object_id=$1 AND definition_id='builtin.unhandled_object'`, object["id"]), "count") != 0 {
			t.Fatal("review wait activated fallback")
		}
		q.wfExec(`UPDATE wf_definitions SET enabled=false WHERE id=$1`, custom)
	})
	object["id"] = newID()
	run = emit(object)
	if run["definition_id"] != "builtin.unhandled_object" {
		t.Fatal("disabled subscription suppressed fallback")
	}
	policyJob(t, s, func(q *request) { q.wfExec(`UPDATE wf_definitions SET enabled=false WHERE id='builtin.tasks'`) })
	task := call(t, s, "POST", "/api/v1/tasks", M{"title": "Synthetic existing task"}, 201).(map[string]any)
	var taskRun M
	policyJob(t, s, func(q *request) {
		taskRun = q.wfOne(`SELECT * FROM wf_runs WHERE object_id=$1 AND definition_id='builtin.unhandled_object'`, task["id"])
	})
	s.drainWorkflow(context.Background(), str(taskRun, "id"))
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS count FROM tasks`), "count") != 2 {
			t.Fatal("fallback recursively created tasks")
		}
	})
}

func installMRProcessPackage(t *testing.T, s *Server) M {
	t.Helper()
	// Preserve the old wire contract as a fixture, independently of the retired
	// executable package. New distributions ship merge-request-review instead.
	raw := testSourcePluginPackage(t, "1.0.3", func(manifest M) {
		manifest["id"], manifest["label"], manifest["kind"] = "mr_review_workflow", "Synthetic legacy MR review", "workflow"
		manifest["permissions"] = []string{pluginWorkflowExecute, pluginLLMAnalyze}
		delete(manifest, "source_capabilities")
		manifest["analysis_types"] = []M{{"id": "code_review", "label": "Synthetic review"}}
		manifest["workflow_definitions"] = []M{{"id": "review_mr", "name": "Обработка MR с ревью кода", "description": "Обрабатывает объект MR и создаёт итоговую задачу", "graph": workflowMRDefault()}}
	})
	return uploadSourcePluginPackage(t, s, raw, 201)
}

func TestWorkflowMRProcessInstalledWithPackageAndFallbackAfterRemoval(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	provider := installMRProcessPackage(t, s)
	if !boolean(provider, "enabled") {
		t.Fatal("installed process package was not activated")
	}
	processID := "package.mr_review_workflow.review_mr"
	policyJob(t, s, func(q *request) {
		bindings := q.workflowBindings("merge_request", "synthetic-source")
		if len(bindings) != 1 || bindings[0].definition["id"] != processID {
			t.Fatal("package process did not replace fallback", len(bindings))
		}
		d := q.workflowDefinition(processID)
		if d["owner_plugin_id"] != "mr_review_workflow" || num(d, "published_version") != 1 {
			t.Fatal("package process ownership or publication missing")
		}
	})
	call(t, s, "POST", "/api/v1/admin/plugins/mr_review_workflow/disable", M{}, 409)
	source := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_process_source", "label": "Synthetic MR source", "permissions": []string{pluginTaskWrite, pluginWorkflowSubmit}}, 201).(map[string]any)
	body := M{"tasks": []M{{"external_id": "project/mr/7", "title": "Synthetic MR", "status": "NEW", "defer_task": true, "object_type": "merge_request", "revision": "sha-a", "workflow_input": M{"title": "Synthetic MR", "content": "Synthetic diff", "complete": true, "revision": "sha-a"}}}}
	signedPluginPathCall(t, s, "synthetic_process_source", str(source, "secret"), "package_process_source_nonce_01", "tasks:batch", body, 200)
	var run M
	policyJob(t, s, func(q *request) {
		run = q.wfOne(`SELECT * FROM wf_runs WHERE definition_id=$1 AND object_type='merge_request'`, processID)
		if num(q.one(`SELECT count(*) AS count FROM tasks`), "count") != 0 {
			t.Fatal("task created before MR processing")
		}
	})
	s.drainWorkflow(context.Background(), str(run, "id"))
	claimed := obj(signedPluginPathCall(t, s, "mr_review_workflow", str(provider, "secret"), "package_process_claim_nonce_01", "workflow:claim", M{}, 200), "run")
	if len(claimed) == 0 {
		t.Fatal("installed process did not invoke code review")
	}
	signedPluginPathCall(t, s, "mr_review_workflow", str(provider, "secret"), "package_process_finish_nonce_01", "workflow:complete", M{"run_id": claimed["id"], "lease_token": claimed["lease_token"], "result": M{"summary": "Synthetic review"}}, 200)
	policyJob(t, s, func(q *request) { q.wfExec(`UPDATE wf_steps SET next_at=now() WHERE run_id=$1`, run["id"]) })
	s.drainWorkflow(context.Background(), str(run, "id"))
	policyJob(t, s, func(q *request) {
		if q.one(`SELECT description FROM tasks`)["description"] != "Synthetic review" {
			t.Fatal("review did not reach final task")
		}
	})
	call(t, s, "DELETE", "/api/v1/admin/plugins/mr_review_workflow", nil, 204)
	task := body["tasks"].([]M)[0]
	task["revision"] = "sha-b"
	task["workflow_input"] = M{"title": "Synthetic MR", "content": "Synthetic revised diff", "complete": true, "revision": "sha-b"}
	signedPluginPathCall(t, s, "synthetic_process_source", str(source, "secret"), "package_process_source_nonce_02", "tasks:batch", body, 200)
	policyJob(t, s, func(q *request) {
		run = q.wfOne(`SELECT * FROM wf_runs WHERE object_type='merge_request' AND input->'source'->>'revision'='sha-b'`)
		if run["definition_id"] != "builtin.unhandled_object" {
			t.Fatal("removed plugin still intercepted MR")
		}
	})
	s.drainWorkflow(context.Background(), str(run, "id"))
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS count FROM tasks`), "count") != 1 || q.one(`SELECT description FROM tasks`)["description"] != "Synthetic revised diff" {
			t.Fatal("fallback lost or duplicated MR task")
		}
	})
}
