package server

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestChatContextPatchPreservesValuesDuringArrayOperations(t *testing.T) {
	before := M{"units": []M{{"id": "alpha", "value": 11}, {"id": "beta", "value": 22}, {"id": "gamma", "value": 33}}}
	original := hash(before)
	after := chatContextPatchedValue(before, []M{
		{"op": "test", "path": "/units/0/id", "value": "alpha"},
		{"op": "move", "from": "/units/0", "path": "/units/2"},
		{"op": "copy", "from": "/units/2", "path": "/units/1"},
		{"op": "remove", "path": "/units/3"},
		{"op": "add", "path": "/units/-", "value": M{"id": "delta", "value": 44}},
	})
	want := []M{{"id": "beta", "value": 22}, {"id": "alpha", "value": 11}, {"id": "gamma", "value": 33}, {"id": "delta", "value": 44}}
	if hash(after["units"]) != hash(want) || hash(before) != original {
		t.Fatal("Array operations lost identity, values or immutable input", after)
	}
}

func contextPatchRun(t *testing.T, s *Server, turn M, tool string, args M, review bool, acceptedUpdates any) string {
	t.Helper()
	var id string
	policyJob(t, s, func(q *request) {
		q.workflowSeed()
		g := workflowLinear([]string{"core.trigger", tool, "core.finish"})
		g.Nodes[0].Parameters = M{"object_type": "chat"}
		g.Nodes[1].Parameters = args
		g.Nodes[1].Settings = M{"require_review": review}
		env := M{"date": time.Now().Format(time.RFC3339), "source": M{"kind": "synthetic"}, "sender": nil, "participants": []any{}, "title": "Учебная проверка", "original": M{"id": turn["id"]}, "context": M{}}
		if acceptedUpdates != nil {
			obj(env, "context")["_ai_updates_revision"] = hash(acceptedUpdates)
		}
		q.validateWorkflow(g)
		run := q.workflowStart(q.workflowDefinition("builtin.chat"), g, g.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
		id = str(run, "id")
	})
	return id
}

func TestChatContextPatchAndPluginShareCommittedVersion(t *testing.T) {
	s, plugin, session, turn := previewFixture(t)
	policyJob(t, s, func(q *request) {
		q.exec("UPDATE plugin_installations SET package_manifest=jsonb_set(package_manifest,'{tools,0,side_effects}','false') WHERE id=$1", plugin["id"])
	})
	value := previewSpec()
	saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value})
	args := M{"context_id": saved["id"], "context_revision": 1, "page": 2, "context_patch": []M{{"op": "replace", "path": "/slides/1/title", "value": "Исправленный раздел"}}}
	tool := str(plugin, "id") + ":preview"
	if !chatCallsHaveSideEffects([]M{{"tool_id": tool, "arguments": args}}, []M{{"id": tool, "side_effects": false}}) {
		t.Fatal("A host mutation was treated as read-only")
	}
	run := previewRun(t, s, turn, tool, args)
	policyJob(t, s, func(q *request) {
		after := q.chatContextRecord(str(saved, "id"), session, false)
		pages := workflowRecords(obj(after, "value")["slides"])
		op := obj(q.wfOne("SELECT operation FROM wf_steps WHERE run_id=$1 AND operation->>'component'=$2", run, tool), "operation")
		if num(after, "revision") != 2 || pages[1]["title"] != "Исправленный раздел" || hash(pages[0]) != hash(workflowRecords(value["slides"])[0]) || num(obj(op, "context_ref"), "revision") != 2 || !boolean(op, "side_effects") {
			t.Fatal("Patch and plugin handoff diverged", after["revision"], op)
		}
		parameters := obj(op, "parameters")
		if parameters["context_patch"] != nil || parameters["context_id"] != nil || workflowRecords(parameters["slides"])[1]["title"] != "Исправленный раздел" {
			t.Fatal("Host patch protocol leaked to the plugin", parameters)
		}
	})
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", previewBody(step), 200)
	preview := previewGet(t, s, session)
	if num(obj(preview, "context_ref"), "revision") != 2 || obj(preview, "context_ref")["id"] != saved["id"] {
		t.Fatal("Rendered page refers to an older layout", preview)
	}
}

func TestChatContextPatchFailureDoesNotChangeWorkingData(t *testing.T) {
	for _, name := range []string{"stale", "foreign", "test", "missing", "negative", "root-array", "too-many-pages", "bad-page"} {
		t.Run(name, func(t *testing.T) {
			s, plugin, session, turn := previewFixture(t, 2)
			value := previewSpec()
			saved := contextSave(t, s, turn, M{"title": "Учебный макет", "value": value})
			operations := []M{{"op": "replace", "path": "/slides/1/title", "value": "Новый вариант"}}
			args := M{"context_id": saved["id"], "context_revision": 1, "page": 2, "context_patch": operations}
			switch name {
			case "stale":
				args["context_revision"] = 7
			case "foreign":
				turn = chatContextFixture(t, s, "", "Другой учебный разговор", false)
			case "test":
				args["context_patch"] = []M{{"op": "test", "path": "/slides/0/title", "value": "Несовпадающее условие"}, operations[0]}
			case "missing":
				args["context_patch"] = []M{{"op": "replace", "path": "/missing/title", "value": "Нет такого раздела"}}
			case "negative":
				args["context_patch"] = []M{{"op": "remove", "path": "/slides/-1"}}
			case "root-array":
				args["context_patch"] = []M{{"op": "replace", "path": "", "value": []M{}}}
			case "too-many-pages":
				args["context_patch"] = []M{{"op": "add", "path": "/slides/-", "value": M{"id": "third", "title": "Третий раздел"}}}
			case "bad-page":
				args["page"] = 9
			}
			run := previewRun(t, s, turn, str(plugin, "id")+":preview", args)
			policyJob(t, s, func(q *request) {
				after := q.chatContextRecord(str(saved, "id"), session, false)
				if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "FAILED" || num(after, "revision") != 1 || hash(after["value"]) != hash(value) || num(q.wfOne("SELECT count(*) n FROM wf_steps WHERE run_id=$1 AND operation->>'component'=$2", run, str(plugin, "id")+":preview"), "n") != 0 {
					t.Fatal("Rejected patch mutated data or reached the plugin", after["revision"])
				}
			})
		})
	}
}

func TestChatContextPatchWaitsForReviewAndRejectsNewerInput(t *testing.T) {
	for _, fresh := range []bool{true, false} {
		t.Run(fmt.Sprint(fresh), func(t *testing.T) {
			s, plugin, session, turn := previewFixture(t)
			saved := contextSave(t, s, turn, M{"title": "Учебная запись", "value": previewSpec()})
			policyJob(t, s, func(q *request) {
				q.exec("UPDATE plugin_installations SET package_manifest=jsonb_set(package_manifest,'{tools,0,side_effects}','false') WHERE id=$1", plugin["id"])
			})
			args := M{"context_id": saved["id"], "context_revision": 1, "page": 2, "context_patch": []M{{"op": "replace", "path": "/slides/1/title", "value": "Согласованная правка"}}}
			run := contextPatchRun(t, s, turn, str(plugin, "id")+":preview", args, true, []M{})
			if !fresh {
				policySQL(t, s, "UPDATE chat_requests SET user_updates=$2 WHERE id=$1", turn["id"], workflowJSON([]M{{"text": "Изменились условия", "at": "2026-01-01T10:00:00Z"}}))
			}
			s.drainWorkflow(context.Background(), run)
			var review M
			policyJob(t, s, func(q *request) {
				if num(q.chatContextRecord(str(saved, "id"), session, false), "revision") != 1 {
					t.Fatal("Mutation happened before the gate")
				}
				if !fresh {
					if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", run)["state"] != "FAILED" {
						t.Fatal("New user input did not invalidate the action")
					}
					return
				}
				review = q.wfOne("SELECT * FROM wf_reviews WHERE run_id=$1 AND state='PENDING'", run)
				if hash(obj(obj(obj(review, "envelope"), "context"), "proposed_action")["arguments"]) != hash(args) {
					t.Fatal("Review is not bound to the actual patch", review)
				}
			})
			if !fresh {
				return
			}
			call(t, s, "POST", "/api/v1/review/"+str(review, "id")+"/decision", M{"status": "APPROVED", "revision": review["revision"]}, 200)
			s.drainWorkflow(context.Background(), run)
			policyJob(t, s, func(q *request) {
				if num(q.chatContextRecord(str(saved, "id"), session, false), "revision") != 2 {
					t.Fatal("Approved patch did not commit")
				}
			})
		})
	}
}

func TestChatContextPatchAndPreviewHandleFiftyPages(t *testing.T) {
	s, plugin, session, turn := previewFixture(t)
	value := previewSpec()
	pages := []M{}
	for i := 0; i < 50; i++ {
		pages = append(pages, M{"id": fmt.Sprintf("unit-%d", i+1), "title": fmt.Sprintf("Учебный раздел %d", i+1), "notes": strings.Repeat("Нейтральный исходный материал. ", 100), "blocks": []M{}})
	}
	value["slides"] = pages
	if len(workflowJSON(value)) <= 65536 {
		t.Fatal("Fixture does not cross the old preview limit")
	}
	saved := contextSave(t, s, turn, M{"title": "Большой учебный объект", "value": value})
	patchRun := previewRun(t, s, turn, "core.chat_context.patch", M{"id": saved["id"], "revision": 1, "operations": []M{{"op": "replace", "path": "/slides/24/notes", "value": "Уточнённый учебный факт: 45 элементов"}}})
	policyJob(t, s, func(q *request) {
		if q.wfOne("SELECT state FROM wf_runs WHERE id=$1", patchRun)["state"] != "COMPLETED" {
			t.Fatal("Scalar patch failed")
		}
	})
	previewRun(t, s, turn, str(plugin, "id")+":preview", M{"context_id": saved["id"], "context_revision": 2, "page": 25, "context_patch": []M{{"op": "replace", "path": "/slides/24/title", "value": "Уточнённый раздел"}}})
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	if len(step) == 0 {
		t.Fatal("Large patched context never reached the renderer")
	}
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", previewBody(step), 200)
	policyJob(t, s, func(q *request) {
		after := q.chatContextRecord(str(saved, "id"), session, false)
		current := workflowRecords(obj(after, "value")["slides"])
		if len(current) != 50 || num(after, "revision") != 3 || current[24]["title"] != "Уточнённый раздел" || current[24]["notes"] != "Уточнённый учебный факт: 45 элементов" {
			t.Fatal("Large targeted edit was lost")
		}
		for i, page := range pages {
			if i != 24 && hash(page) != hash(current[i]) {
				t.Errorf("Unrequested page %d changed", i+1)
			}
		}
		if num(q.one("SELECT count(*) n FROM chat_preview_pages WHERE position=24"), "n") != 1 {
			t.Fatal("Wrong page was shown")
		}
	})
}
