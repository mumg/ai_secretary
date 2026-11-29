package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

const syntheticMRSkill = `---
name: merge-request-review
description: Synthetic method for reviewing a merge request
---
Read the changed file at the reviewed revision with read_file before reporting a finding.
`

func installMRSkill(t *testing.T, s *Server) M {
	t.Helper()
	return installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": []byte(syntheticMRSkill)}), "", 201)
}
func mrSkillSource(t *testing.T, s *Server) (func(string, M, int) M, func(string, string, bool) M) {
	t.Helper()
	credentials := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "skill_mr_source", "label": "Synthetic MR source", "permissions": []string{pluginTaskWrite, pluginWorkflowSubmit}}, 201).(map[string]any)
	seq := 0
	invoke := func(action string, body M, status int) M {
		seq++
		return signedPluginPathCall(t, s, "skill_mr_source", str(credentials, "secret"), fmt.Sprintf("skill_mr_nonce_%08d", seq), action, body, status)
	}
	submit := func(revision, content string, complete bool) M {
		invoke("tasks:batch", M{"tasks": []M{{"external_id": "project/mr/9", "title": "Synthetic MR", "status": "NEW", "defer_task": true, "object_type": "merge_request", "revision": revision, "workflow_input": M{"title": "Synthetic MR", "content": content, "complete": complete, "revision": revision}}}}, 200)
		var run M
		policyJob(t, s, func(q *request) {
			run = q.wfOne(`SELECT * FROM wf_runs WHERE object_type='merge_request' AND input->'source'->>'revision'=$1 ORDER BY created_at DESC LIMIT 1`, revision)
		})
		return run
	}
	return invoke, submit
}
func mrSkillRun(t *testing.T, s *Server, id any) M {
	t.Helper()
	return call(t, s, "GET", "/api/v1/admin/workflow-runs/"+fmt.Sprint(id), nil, 200).(map[string]any)
}
func TestWorkflowMRSkillReviewDataResumeAndVerification(t *testing.T) {
	s := testServer(t)
	installMRSkill(t, s)
	calls := 0
	chatWorkflowModel(t, s, func(input M) any {
		calls++
		skills := workflowRecords(input["active_skills"])
		if len(skills) != 1 || skills[0]["id"] != "merge-request-review" || !strings.Contains(str(skills[0], "instructions"), "read_file") {
			t.Error("Missing activated method", skills)
		}
		switch calls {
		case 1:
			return M{"tool": "read_file", "arguments": M{"path": "src/example.go"}}
		case 2:
			if len(workflowRecords(input["context"])) != 1 {
				t.Error("Missing source context")
			}
			return M{"review": "Candidate: synthetic defect"}
		case 3:
			if input["candidates"] != "Candidate: synthetic defect" || input["fragment"] != "Synthetic diff" {
				t.Error("Verification lost raw evidence", input)
			}
			return M{"summary": "Verified synthetic finding in src/example.go:4"}
		default:
			t.Error("Duplicate model call")
			return M{"summary": "Unexpected"}
		}
	})
	invoke, submit := mrSkillSource(t, s)
	run := submit("sha-a", "Synthetic diff", true)
	s.drainWorkflow(context.Background(), str(run, "id"))
	polled := invoke("workflow:poll", M{"run_id": run["id"]}, 200)
	requests := workflowRecords(polled["requests"])
	if len(requests) != 1 || requests[0]["operation"] != "read_file" || calls != 1 {
		t.Fatal("No persisted source request", polled, calls)
	}
	dataRequest := requests[0]
	invoke("workflow:data-complete", M{"id": dataRequest["id"], "result": M{"revision": "sha-b", "status": "available", "complete": true}}, 409)
	invoke("workflow:data-complete", M{"id": dataRequest["id"], "result": M{"revision": "sha-a", "status": "forbidden", "complete": true}}, 422)
	// A different authenticated source cannot supply this run's evidence.
	other := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "other_skill_source", "label": "Synthetic other source", "permissions": []string{pluginWorkflowSubmit}}, 201).(map[string]any)
	signedPluginPathCall(t, s, "other_skill_source", str(other, "secret"), "other_skill_source_nonce_001", "workflow:data-complete", M{"id": dataRequest["id"], "result": M{"revision": "sha-a", "status": "available", "complete": true}}, 404)
	body := M{"id": dataRequest["id"], "result": M{"revision": "sha-a", "status": "available", "complete": false, "content": "Synthetic source excerpt"}}
	invoke("workflow:data-complete", body, 200)
	invoke("workflow:data-complete", body, 200)
	// Recreate the server to prove the model decision and data request survive.
	restarted := New(s.Pool, s.Config, s.Version)
	// Consume the data and save the candidate before a transient model outage.
	for i := 0; i < 2; i++ {
		restarted.processWorkflowStep(context.Background(), str(run, "id"))
	}
	var modelURL string
	policyJob(t, s, func(q *request) { modelURL = str(q.llmConfig(), "base_url") })
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": "http://127.0.0.1:1"}}}, 200)
	restarted.processWorkflowStep(context.Background(), str(run, "id"))
	policyJob(t, s, func(q *request) {
		if q.wfOne(`SELECT state FROM wf_steps WHERE run_id=$1 AND node_id='step-2'`, run["id"])["state"] != "RETRY" {
			t.Fatal("Successful context waits consumed model retries")
		}
		q.wfExec(`UPDATE wf_steps SET next_at=now() WHERE run_id=$1`, run["id"])
	})
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": modelURL}}}, 200)
	restarted.drainWorkflow(context.Background(), str(run, "id"))
	result := obj(invoke("workflow:poll", M{"run_id": run["id"]}, 200), "result")
	if calls != 3 || result["coverage"] != "partial" || result["revision"] != "sha-a" || !strings.Contains(str(result, "summary"), "Verified synthetic") {
		t.Fatal("Review did not complete", mrSkillRun(t, restarted, run["id"]), calls)
	}
	policyJob(t, s, func(q *request) {
		if num(q.one(`SELECT count(*) AS n FROM workflow_runs`), "n") != 0 {
			t.Error("Legacy executor was started")
		}
		if !strings.Contains(str(q.one(`SELECT description FROM tasks`), "description"), "Verified synthetic") {
			t.Error("Unverified result reached task")
		}
	})
}
func TestWorkflowMRSkillMultipleFragmentsAndIncompleteSnapshot(t *testing.T) {
	s := testServer(t)
	installMRSkill(t, s)
	calls := 0
	chatWorkflowModel(t, s, func(input M) any {
		calls++
		if input["candidates"] != nil {
			return M{"summary": "Verified synthetic fragment"}
		}
		if input["fragment"] != nil {
			return M{"review": "Synthetic candidate"}
		}
		if len(workflowRecords(input["verified"])) != 2 {
			t.Error("Merge lost fragments")
		}
		return M{"summary": "Merged verified synthetic review"}
	})
	invoke, submit := mrSkillSource(t, s)
	run := submit("sha-a", strings.Repeat("Ж", 16001), true)
	s.drainWorkflow(context.Background(), str(run, "id"))
	polled := invoke("workflow:poll", M{"run_id": run["id"]}, 200)
	if polled["state"] != "COMPLETED" || calls != 5 || obj(polled, "result")["summary"] != "Merged verified synthetic review" {
		t.Fatal("Fragment review failed", polled, calls)
	}
	run = submit("sha-b", "Partial synthetic diff", false)
	s.drainWorkflow(context.Background(), str(run, "id"))
	if mrSkillRun(t, s, run["id"])["state"] != "FAILED" || calls != 5 {
		t.Fatal("Incomplete snapshot was analyzed")
	}
}
func TestWorkflowSkillActivationRejectsDisabledAndChangedMethods(t *testing.T) {
	for _, change := range []string{"disabled", "changed", "deleted"} {
		t.Run(change, func(t *testing.T) {
			s := testServer(t)
			installMRSkill(t, s)
			_, submit := mrSkillSource(t, s)
			run := submit("sha-a", "Synthetic diff", true)
			// Run just the trigger and activation; the inference must recheck the method.
			for i := 0; i < 2; i++ {
				if !s.processWorkflowStep(context.Background(), str(run, "id")) {
					t.Fatal("Activation did not run")
				}
			}
			policyJob(t, s, func(q *request) {
				switch change {
				case "disabled":
					q.exec(`UPDATE installed_skills SET enabled=false WHERE id='merge-request-review'`)
				case "changed":
					q.exec(`UPDATE installed_skills SET digest=$1 WHERE id='merge-request-review'`, strings.Repeat("f", 64))
				case "deleted":
					q.exec(`DELETE FROM installed_skills WHERE id='merge-request-review'`)
				}
			})
			s.drainWorkflow(context.Background(), str(run, "id"))
			if mrSkillRun(t, s, run["id"])["state"] != "FAILED" {
				t.Fatal("Unavailable method silently executed")
			}
		})
	}
}
func TestWorkflowMRSkillMigratesPackageProcessAndRetainsActiveGraph(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	installMRProcessPackage(t, s)
	_, submit := mrSkillSource(t, s)
	old := submit("sha-a", "Synthetic diff", true)
	policyJob(t, s, func(q *request) {
		q.exec(`INSERT INTO llm_analysis_routes(id,connection_id,settings) VALUES('plugin:mr_review_workflow:code_review','default','{"temperature":0.3}')`)
	})
	installMRSkill(t, s)
	policyJob(t, s, func(q *request) {
		if num(obj(q.one(`SELECT settings FROM llm_analysis_routes WHERE id='code_review'`), "settings"), "temperature") != 0.3 {
			t.Fatal("MR model routing settings were lost")
		}
		bindings := q.workflowBindings("merge_request", "skill_mr_source")
		if len(bindings) != 1 || bindings[0].definition["id"] != "package.mr_review_workflow.review_mr" || str(bindings[0].definition, "owner_plugin_id") != "" {
			t.Fatal("Migration duplicated subscriber or kept plugin dependency", bindings)
		}
		if bindings[0].graph.Nodes[1].Type != "core.skills.activate" {
			t.Fatal("Package process still invokes executor")
		}
		frozen := workflowDecode(q.wfOne(`SELECT graph FROM wf_runs WHERE id=$1`, old["id"])["graph"])
		if frozen.Nodes[1].Type != "core.optional" {
			t.Fatal("Active graph was rewritten")
		}
	})
}
func TestWorkflowActivatedSkillReachesGenericLLMNode(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method")}), "", 201)
	called := false
	chatWorkflowModel(t, s, func(input M) any {
		called = true
		skills := workflowRecords(input["active_skills"])
		if len(skills) != 1 || skills[0]["id"] != "synthetic-method" {
			t.Error("Generic LLM lost activated skill", input)
		}
		return M{"summary": "Synthetic result"}
	})
	g := workflowLinear([]string{"core.trigger", "core.skills.activate", "core.llm", "core.finish"})
	g.Nodes[1].Parameters = M{"skill_id": "synthetic-method"}
	g.Nodes[2].Parameters = M{"purpose": "freeform", "schema": "MRReviewResult", "prompt": "Apply the activated method"}
	runID := workflowOptionalSimulate(t, s, g)
	s.drainWorkflow(context.Background(), runID)
	if mrSkillRun(t, s, runID)["state"] != "COMPLETED" || !called {
		t.Fatal("Generic method failed", mrSkillRun(t, s, runID))
	}
}

func TestWorkflowActivatedSkillReachesChatAgent(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method")}), "", 201)
	called := false
	chatWorkflowModel(t, s, func(input M) any {
		called = true
		active := workflowRecords(input["active_skills"])
		if len(active) != 1 || active[0]["id"] != "synthetic-method" {
			t.Error("Chat agent lost workflow method", active)
		}
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		return M{"action": "answer", "summary": "Synthetic method applied", "answer": "Synthetic method result"}
	})
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		definition := q.workflowDefinition("builtin.chat")
		old := workflowDecode(definition["graph"])
		graph := workflowLinear([]string{"core.trigger", "core.skills.activate", "builtin.chat.answer", "builtin.chat.save", "core.finish"})
		graph.Nodes[0].Parameters = old.Nodes[0].Parameters
		graph.Nodes[1].Parameters = M{"skill_id": "synthetic-method"}
		q.workflowSyncDefinition("builtin.chat", str(definition, "name"), str(definition, "description"), graph, "synthetic-v2", "", true, false)
	})
	session := call(t, s, "POST", "/api/v1/chat/sessions", M{"title": "Synthetic method session"}, 201).(map[string]any)
	result := chatWorkflowTurn(t, s, session, "Примени методику к нейтральному тексту.")
	if !called || result["answer"] != "Synthetic method result" {
		t.Fatal("Workflow method did not reach chat", result)
	}
}

func TestWorkflowMRSkillInstalledBeforeServerUpdate(t *testing.T) {
	s := testServer(t)
	skill, err := inspectSkillPackage([]byte(syntheticMRSkill))
	check(err)
	policyJob(t, s, func(q *request) {
		q.exec(`INSERT INTO installed_skills(id,description,instructions,digest) VALUES($1,$2,$3,$4)`, skill.Name, skill.Description, skill.Instructions, skill.Digest)
	})
	restarted := New(s.Pool, s.Config, s.Version)
	policyJob(t, restarted, func(q *request) {
		q.workflowSeed()
		bindings := q.workflowBindings("merge_request", "synthetic-source")
		if len(bindings) != 1 || bindings[0].graph.Nodes[1].Type != "core.skills.activate" {
			t.Fatal("Preinstalled skill did not gain its MR process", bindings)
		}
	})
}

func TestWorkflowMRSkillExplicitFailedRetryPreservesCheckpoint(t *testing.T) {
	s := testServer(t)
	installMRSkill(t, s)
	invoke, submit := mrSkillSource(t, s)
	run := submit("sha-retry", "Synthetic retry diff", true)
	markFailed := func() {
		policyJob(t, s, func(q *request) {
			q.wfExec(`UPDATE wf_runs SET state='FAILED',error='Synthetic outage' WHERE id=$1`, run["id"])
			q.wfExec(`UPDATE wf_steps SET state='FAILED',attempts=3,operation=$2,error='Synthetic outage' WHERE run_id=$1 AND node_id='step-0'`, run["id"], workflowJSON(M{"confirmed": "Synthetic checkpoint"}))
		})
	}
	markFailed()
	body := M{"workflow_id": "mr_review_workflow", "optional": true, "external_id": "project/mr/9", "revision": "sha-retry", "input": M{"content": "Synthetic retry diff"}}
	if got := invoke("workflow:submit", body, 200); got["state"] != "FAILED" {
		t.Fatal("Polling retried a terminal failure", got)
	}
	policyJob(t, s, func(q *request) {
		q.exec(`UPDATE communication_events SET analysis_result=analysis_result::jsonb || '{"manual_analysis_result":"pending","manual_analysis_requested_at":"synthetic-request-1"}'::jsonb WHERE external_id='project/mr/9'`)
	})
	body["manual_requested_at"] = "stale-request"
	if got := invoke("workflow:submit", body, 200); got["state"] != "FAILED" {
		t.Fatal("Stale manual request retried", got)
	}
	body["manual_requested_at"] = "synthetic-request-1"
	if got := invoke("workflow:submit", body, 200); got["state"] != "PENDING" || got["id"] != run["id"] {
		t.Fatal("Explicit retry did not resume the same run", got)
	}
	policyJob(t, s, func(q *request) {
		step := q.wfOne(`SELECT * FROM wf_steps WHERE run_id=$1 AND node_id='step-0'`, run["id"])
		if step["state"] != "PENDING" || obj(step, "operation")["confirmed"] != "Synthetic checkpoint" || num(obj(step, "operation"), "retry_base") != 3 {
			t.Fatal("Retry lost confirmed state or failure budget", step)
		}
	})
	markFailed()
	if got := invoke("workflow:submit", body, 200); got["state"] != "FAILED" {
		t.Fatal("Same manual request granted another retry budget", got)
	}
}

func TestWorkflowMRSkillSourceDeletionErasesOwnedReviewHistory(t *testing.T) {
	s := testServer(t)
	installMRSkill(t, s)
	invoke, submit := mrSkillSource(t, s)
	first := submit("sha-cleanup", "Synthetic owned review", true)
	var child M
	policyJob(t, s, func(q *request) {
		binding := q.workflowBindings("merge_request", "skill_mr_source")[0]
		child = q.workflowStart(binding.definition, binding.graph, binding.node.ID, obj(first, "input"), "synthetic-child", "live", "synthetic_child", "child-object", "", first["id"])
	})
	other := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "other_cleanup_source", "label": "Synthetic independent source", "permissions": []string{pluginTaskWrite, pluginWorkflowSubmit}}, 201).(map[string]any)
	signedPluginPathCall(t, s, "other_cleanup_source", str(other, "secret"), "cleanup_other_nonce_0001", "tasks:batch", M{"tasks": []M{{"external_id": "project/mr/9", "title": "Synthetic independent MR", "status": "NEW", "object_type": "merge_request", "defer_task": true, "revision": "sha-other", "workflow_input": M{"content": "Synthetic independent review", "complete": true, "revision": "sha-other"}}}}, 200)
	policyJob(t, s, func(q *request) {
		q.wfExec(`INSERT INTO wf_runs(id,definition_id,version,graph,input,output,mode,root_schema,event_key,object_type,object_id,start_node)
        SELECT $2,definition_id,version,graph,input,output,'simulation',root_schema,'synthetic-retained-simulation',object_type,object_id,start_node FROM wf_runs WHERE id=$1`, first["id"], newID())
	})
	assertOwned := func(expected int) {
		policyJob(t, s, func(q *request) {
			if num(q.wfOne(`SELECT count(*) AS n FROM wf_runs WHERE mode='simulation' AND input->'source'->>'id'='skill_mr_source'`), "n") != 1 {
				t.Fatal("Unrelated simulation journal changed")
			}

			if got := int(num(q.wfOne(`SELECT count(*) AS n FROM wf_runs WHERE mode='live' AND input->'source'->>'id'='skill_mr_source'`), "n")); got != expected {
				t.Fatalf("Owned MR review history retained: got %d want %d", got, expected)
			}
			if num(q.wfOne(`SELECT count(*) AS n FROM wf_runs WHERE input->'source'->>'id'='other_cleanup_source'`), "n") != 1 {
				t.Fatal("Unrelated source history changed")
			}
		})
	}
	assertOwned(2)
	invoke("tasks:delete", M{"external_ids": []string{"project/mr/9"}}, 200)
	assertOwned(0)
	policyJob(t, s, func(q *request) {
		if len(q.wfRows(`SELECT id FROM wf_runs WHERE id=$1`, child["id"])) != 0 {
			t.Fatal("Derived child review history retained")
		}
	})
	submit("sha-cleanup-again", "Synthetic review recreated", true)
	// Mark this synthetic source with the same data-retention contract as GitLab.
	policyJob(t, s, func(q *request) {
		q.exec(`UPDATE plugin_installations SET package_manifest='{"delete_imported_data_on_delete":true}' WHERE id='skill_mr_source'`)
	})
	call(t, s, "DELETE", "/api/v1/admin/plugins/skill_mr_source", nil, 204)
	assertOwned(0)
}
