//go:build live_llm

package server

import (
	"encoding/xml"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func artifactXMLIdentity(t *testing.T, source string) (map[string]bool, map[string]string) {
	t.Helper()
	ids, edges := map[string]bool{}, map[string]string{}
	decoder := xml.NewDecoder(strings.NewReader(source))
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		attrs := map[string]string{}
		for _, a := range start.Attr {
			attrs[a.Name.Local] = a.Value
		}
		if attrs["id"] != "" {
			ids[attrs["id"]] = true
		}
		if attrs["edge"] == "1" {
			edges[attrs["id"]] = attrs["source"] + "->" + attrs["target"]
		}
	}
	return ids, edges
}

// Debug the failing edit decision against the already produced document. No
// first-turn generation, layout, or rendering is repeated by this test.
func TestLiveArtifactEditExistingSource(t *testing.T) {
	path := os.Getenv("LIVE_ARTIFACT_DRAWIO_SOURCE")
	if path == "" {
		t.Skip("set LIVE_ARTIFACT_DRAWIO_SOURCE")
	}
	source := string(must(os.ReadFile(path)))
	s := artifactApplicationServer(t)
	turn := chatContextFixture(t, s, "", "В созданной диаграмме ecom измени только название системы в фокусе на «Учебный интернет-магазин». Остальные элементы и связи сохрани. Обнови тот же drawio и покажи результат.", false)
	state := M{}
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		loaded, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read", "arguments": M{"skill_id": "mts-arch-c4"}}, state, turn)
		if problem != "" {
			t.Fatal(problem)
		}
		chatRememberSkill(state, loaded)
		if problem = q.chatPrepareRequiredSkillResources(state, turn); problem != "" {
			t.Fatal(problem)
		}
		file := q.saveToolFileMedia(M{}, M{"filename": "existing.drawio", "destination": "temporary"}, []byte(source), nil, true, "application/vnd.jgraph.mxfile")
		doc := q.artifactPublish(turn, "", 0, "C4 Context — Ecom", "application/vnd.jgraph.mxfile", file, nil, nil, nil, workflowRecords(state["skills"]))
		state["document"] = doc
		caps := []M{}
		for _, tool := range q.artifactPipelineCatalog() {
			caps = append(caps, pick(tool, "name", "description", "artifact_io"))
		}
		var plan M
		input := M{"user_request": turn["query"], "artifacts": q.artifactIndex(turn), "skills": q.chatActiveSkills(state), "resources": q.chatSkillResourceContext(state["skill_resource_refs"], q.chatActiveSkills(state)), "capabilities": caps}
		for attempt := 0; attempt < 3; attempt++ {
			plan = must(q.analysisValue(AnalysisRequest{Purpose: "artifact_plan", Schema: "ChatLegacyArtifactPlan", Prompt: artifactPlanPrompt, Input: input, Reasoning: true}))
			problem = artifactPipelinePlanProblem(plan)
			if problem == "" {
				problem = artifactPipelineCapabilityProblem(plan, q.artifactPipelineCatalog())
			}
			if problem == "" {
				problem = artifactPipelineFlowProblem(plan, doc)
			}
			if problem == "" && plan["source_artifact_id"] != doc["id"] {
				problem = "Для правки загрузи существующий source_artifact_id, новый документ не создаётся"
			}
			journeyArtifact(t, "edit-plan-attempt-"+string(rune('1'+attempt)), M{"plan": plan, "problem": problem})
			if problem == "" {
				break
			}
			input["failure"] = M{"message": problem, "proposed_plan": plan}
		}
		if problem != "" {
			t.Fatal(problem)
		}
		steps := workflowRecords(plan["steps"])
		if len(steps) == 0 || steps[0]["kind"] != "generate" || steps[0]["input"] != "document" {
			t.Fatal("edit did not begin with analysis of the saved source", plan)
		}
		state["plan"] = plan
		if problem = q.artifactPipelineGenerate(turn, state, steps[0]); problem != "" {
			t.Fatal(problem)
		}
		after := obj(state, "document")
		edited := str(q.artifactLoad(turn, after), "content")
		if after["id"] != doc["id"] || num(after, "revision") != 2 || !strings.Contains(edited, "Учебный интернет-магазин") {
			t.Fatal("edit lost artifact identity or requested label")
		}
		beforeIDs, beforeEdges := artifactXMLIdentity(t, source)
		afterIDs, afterEdges := artifactXMLIdentity(t, edited)
		if !reflect.DeepEqual(beforeIDs, afterIDs) || !reflect.DeepEqual(beforeEdges, afterEdges) {
			t.Fatal("edit changed unrelated IDs or topology", beforeIDs, afterIDs, beforeEdges, afterEdges)
		}
		check(os.WriteFile(filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), "edited.drawio"), []byte(edited), 0600))
	})
}
