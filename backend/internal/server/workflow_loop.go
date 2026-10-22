package server

import "fmt"

func (q *request) workflowLoop(n workflowNode, env, step, run M) (string, []int) {
	operation := obj(step, "operation")
	if len(operation) == 0 {
		items := []any{}
		if path := str(n.Parameters, "items_path"); path != "" {
			raw := workflowPath(env, path)
			var ok bool
			items, ok = raw.([]any)
			if !ok {
				fail(422, "Loop input must be an array")
			}
		} else {
			count := int(num(n.Parameters, "iterations"))
			if count < 0 || count > 100 {
				fail(422, "Loop requires 0–100 iterations")
			}
			for i := 0; i < count; i++ {
				items = append(items, i)
			}
		}
		limit := int(num(n.Parameters, "max_iterations"))
		if limit == 0 {
			limit = 100
		}
		if limit < 1 || limit > 100 || len(items) > limit {
			fail(422, "Loop iteration limit exceeded")
		}
		operation = M{"kind": "loop", "index": 0, "items": items}
	}
	index := int(num(operation, "index"))
	items := operation["items"].([]any)
	if saved := obj(operation, "envelope"); len(saved) > 0 {
		for k, v := range saved {
			env[k] = v
		}
	}
	if id := str(operation, "child_id"); id != "" {
		child := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1 AND parent_id=$2`, id, run["id"])
		switch str(child, "state") {
		case "COMPLETED":
			for k, v := range obj(child, "output") {
				env[k] = v
			}
			index++
			operation["index"] = index
			delete(operation, "child_id")
		case "FAILED", "CANCELLED", "REJECTED":
			fail(409, "Loop child did not complete: "+str(child, "state"))
		default:
			return "WAITING_CHILDREN", []int{}
		}
	}
	if index >= len(items) {
		return "COMPLETED", []int{0}
	}
	body := workflowDecode(n.Parameters["body"])
	q.validateWorkflow(body)
	entry := ""
	for _, node := range body.Nodes {
		if node.Type == "core.trigger" {
			entry = node.ID
			break
		}
	}
	input := workflowClone(env)
	obj(input, "context")["loop"] = M{"index": index, "item": items[index], "total": len(items)}
	def := M{"id": run["definition_id"], "published_version": run["version"]}
	child := q.workflowStart(def, body, entry, input, fmt.Sprintf("loop:%s:%d", step["id"], index), str(run, "mode"), str(run, "object_type"), str(run, "object_id"), str(run, "sandbox_schema"), run["id"])
	operation["child_id"], operation["envelope"] = child["id"], env
	q.wfExec(`UPDATE wf_steps SET operation=$2,next_at=now()+interval '1 second' WHERE id=$1`, step["id"], workflowJSON(operation))
	return "WAITING_CHILDREN", []int{}
}
