package server

import (
	"context"
	"testing"
	"time"
)

func TestProgramArtifactValuesStayInVMAndSession(t *testing.T) {
	s := testServer(t)
	first := chatContextFixture(t, s, "", "Учебная модель", false)
	second := chatContextFixture(t, s, "", "Другой учебный чат", false)
	policyJob(t, s, func(q *request) {
		ref := q.chatProgramStoreArtifact(first, "", "Synthetic model", M{"result": M{"nodes": []M{{"id": "sample"}}, "marker": "PRIVATE_VM_DATA"}})
		ref["path"] = "/result"
		foreign := q.chatProgramStoreArtifact(second, "", "Other model", M{"result": M{"marker": "OTHER_SESSION"}})
		foreign["path"] = "/result"
		input := M{"artifacts": M{"diagram": ref, "foreign": foreign}}
		vmInput := q.chatProgramMaterializedInput(input, first)
		if input["_runtime_artifact_values"] != nil {
			t.Fatal("planner input mutated")
		}
		code := `const ref=input.artifacts.diagram; assert(ref.value.nodes[0].id==="sample" && ref.nodes[0].id==="sample","loaded model"); assert(Object.isFrozen(ref.value)&&Object.isFrozen(ref.nodes),"immutable model"); assert(input.artifacts.foreign.value===undefined,"foreign context"); assert(!JSON.stringify(input).includes("PRIVATE_VM_DATA"),"body leaked to serialized input"); return {id:ref.id,node:ref.value.nodes[0].id};`
		out, err := chatProgramRun(context.Background(), code, vmInput, M{"version": 2, "history": []M{}}, nil, "fixed", time.Second)
		if err != nil || str(obj(out, "value"), "node") != "sample" {
			t.Fatal("VM value unavailable", err, out)
		}
		output := M{"model_output": M{"artifacts": []M{ref}}}
		outer := q.chatProgramStoreArtifact(first, "", "Synthetic result", M{"result": output})
		agent := M{}
		q.chatProgramBindStepResult(agent, M{"execution_step_id": "model"}, outer, output, first)
		bound := obj(obj(agent, "step_artifacts"), "model")
		if bound["id"] != ref["id"] || str(bound, "path") != "/result" {
			t.Fatal("single model reference retained an extra wrapper", bound)
		}
	})
}
