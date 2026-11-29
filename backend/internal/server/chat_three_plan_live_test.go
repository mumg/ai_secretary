//go:build live_llm

package server

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveChatThreePlansRetainFile(t *testing.T) {
	s := livePackageServer(t, "drawio")
	liveLLMWireTrace(t, s)
	turn := chatContextFixture(t, s, "", "Собери учебную схему, проверь её связь и после проверки исправь подпись.", false)
	agent := M{"understanding": M{"goal": turn["query"]}}
	var artifacts []M
	var source, edited M
	for stage, stageRequest := range []string{
		"Спланируй только создание исходной схемы training-route.drawio с двумя узлами: Посетитель и Учебный портал, и связью между ними.",
		"Спланируй только инспекцию ранее созданного файла и верни ID связи и исходную подпись. Изменение будет отдельным этапом.",
		"Спланируй только исправление проверенной связи: новая подпись «Открывает учебную страницу». В expected_result укажи исходную подпись из подтверждённого результата инспекции, чтобы можно было сверить выбор.",
	} {
		var decision M
		policyJob(t, s, func(q *request) {
			catalog := q.toolCatalog()
			var tools []M
			for _, id := range []string{"drawio:create_drawio", "drawio:inspect_drawio", "drawio:edit_drawio"} {
				tool := chatCatalogTool(catalog, id)
				if tool == nil {
					t.Fatal("missing contract", id)
				}
				tools = append(tools, chatToolSummary(tool))
			}
			input := M{"user_request": turn["query"], "pipeline_phase": "planning", "planning_question": chatPlanningQuestion,
				"tools": tools, "execution_plan": agent["execution_plan"], "execution_plan_history": agent["execution_plan_history"],
				"confirmed_steps": chatConfirmedSteps(agent)}
			if stage > 0 {
				input["replan_request"] = M{"reason": stageRequest}
			} else {
				input["stage_request"] = stageRequest
			}
			prompt := chatPipelinePrompt("planning", input) + "\nПланируй очередной этап из stage_request или replan_request.reason. Запрос пользователя задаёт общую цель. Каждый очередной план состоит из одного проверяемого результата этапа."
			for range 4 {
				var err error
				decision, err = q.analysisValue(AnalysisRequest{Purpose: "chat_program_plan", Schema: "ChatStepPlan", Prompt: prompt, Reasoning: true, Input: input})
				if err != nil {
					t.Fatal(err)
				}
				if decision["action"] != "prepare_skills" {
					break
				}
				q.chatPrepareSkills(decision, agent, turn)
				input["skill_preparation"], input["active_skills"] = agent["skill_preparation"], q.chatActiveSkills(agent)
			}
			artifacts = append(artifacts, M{"input": workflowClone(input), "model_plan": decision})
			journeyArtifact(t, "three-plans-context", artifacts)
			if decision["action"] != "plan" || len(workflowRecords(decision["execution_plan"])) != 1 {
				t.Fatalf("stage %d needs one accepted result: %v", stage+1, decision)
			}
			candidate, problem := chatExecutionPlanCandidate(decision, agent)
			if problem != "" {
				t.Fatal(problem)
			}
			q.chatExecutionPlanCommit(candidate, agent, turn)
		})
		plan := obj(agent, "execution_plan")
		step := chatExecutionPlanCurrent(plan)
		var result M
		switch stage {
		case 0:
			result = waitEditorTestRun(t, s, previewRun(t, s, turn, "drawio:create_drawio", M{"filename": "training-route.drawio", "title": "Учебный портал", "auto_layout": true,
				"nodes": []M{{"id": "visitor", "kind": "person", "label": "Посетитель"}, {"id": "portal", "kind": "system", "label": "Учебный портал"}},
				"edges": []M{{"id": "visit", "source": "visitor", "target": "portal", "label": "Открывает страницу"}}}))
			source = result
		case 1:
			result = waitEditorTestRun(t, s, previewRun(t, s, turn, "drawio:inspect_drawio", M{"file_id": source["id"]}))
			if !strings.Contains(str(result, "text"), "Открывает страницу") {
				t.Fatalf("read did not confirm original label: %v", result)
			}
		case 2:
			if !strings.Contains(str(step, "expected_result"), "Открывает страницу") {
				t.Fatalf("third model plan lost the inspection evidence: %v", step)
			}
			result = waitEditorTestRun(t, s, previewRun(t, s, turn, "drawio:edit_drawio", M{"file_id": source["id"], "filename": source["filename"], "operations": []M{{"op": "update", "id": "visit", "label": "Открывает учебную страницу"}}}))
			edited = result
		}
		proof := str(result, "text")
		if proof == "" {
			proof = string(workflowJSON(pick(result, "id", "filename", "editor", "status")))
		}
		if stage == 1 {
			var inspected M
			check(json.Unmarshal([]byte(proof), &inspected))
			for _, cell := range workflowRecords(inspected["cells"]) {
				if cell["id"] == "visit" {
					proof = "Инспекция файла " + str(source, "id") + " подтвердила связь visit: " + str(cell, "label")
					break
				}
			}
		}
		receipt := M{"step_id": step["id"], "result": proof, "verified": true}
		if source["id"] != nil {
			receipt["artifact"] = M{"file_id": source["id"]}
		}
		if edited["id"] != nil {
			receipt["artifact"] = M{"file_id": edited["id"]}
		}
		plan["completed"], plan["cursor"] = []M{receipt}, 1
		artifacts[stage]["verified_receipt"] = receipt
		journeyArtifact(t, "three-plans-context", artifacts)
	}
	policyJob(t, s, func(q *request) {
		if !validUUID(str(edited, "id")) || source["id"] == edited["id"] {
			t.Fatalf("not a new file revision: %v", edited)
		}
		old := q.pluginFileMetadata(q.one("SELECT * FROM plugin_files WHERE id=$1", source["id"]))
		file := q.one("SELECT * FROM plugin_files WHERE id=$1", edited["id"])
		rev := q.pluginFileMetadata(file)
		if str(obj(rev, "editor"), "document_id") == "" || obj(rev, "editor")["document_id"] != obj(old, "editor")["document_id"] {
			t.Fatalf("not the same editable document: %v => %v", old, rev)
		}
		if data := q.pluginFileReadBytes(file); !bytes.Contains(data, []byte("Открывает учебную страницу")) {
			t.Fatal("new file lacks the corrected label")
		}
		q.chatSaveExecutionContext(turn, M{"tool_agent": agent})
	})
	next := chatContextFixture(t, s, str(turn, "session_id"), "Продолжить работу", false)
	policyJob(t, s, func(q *request) {
		state := q.chatExecutionContext(next)
		if len(workflowRecords(state["confirmed_steps"])) != 3 || obj(workflowRecords(state["confirmed_steps"])[2], "artifact")["file_id"] != edited["id"] {
			t.Fatalf("the next turn did not receive the final accumulated state: %v", state)
		}
		journeyArtifact(t, "three-plans-saved-context", state)
	})
}

func TestLiveChatFourPromptsRetainFile(t *testing.T) {
	s := livePackageServer(t, "drawio")
	liveLLMWireTrace(t, s)
	turn := chatContextFixture(t, s, "", "Создать, последовательно изменить и показать одну учебную схему", false)
	agent := M{"understanding": M{"goal": turn["query"]}}
	stages := []struct{ prompt, tool string }{
		{"Сгенерируй классическую архитектуру интернет-магазина в draw.io и сохрани как shop-context.drawio. Включи клиента, интернет-магазин и CRM со связями.", "drawio:create_drawio"},
		{"Добавь логистического провайдера на существующую схему и свяжи его с интернет-магазином. Сохрани остальные компоненты и связи.", "drawio:edit_drawio"},
		{"Удали CRM и все связи с CRM из существующей схемы. Логистического провайдера и остальные элементы сохрани.", "drawio:edit_drawio"},
		{"Покажи предпросмотр текущей схемы.", "drawio:preview_drawio"},
	}
	var current, preview M
	var graph []M
	var evidence []M
	var document any
	for i, stage := range stages {
		var plan, args M
		policyJob(t, s, func(q *request) {
			catalog := q.toolCatalog()
			tool := chatCatalogTool(catalog, stage.tool)
			if tool == nil {
				t.Fatal("missing tool", stage.tool)
			}
			input := M{"assignment": stage.prompt, "parent_goal": turn["query"], "goal": stage.prompt, "tools": toolCatalogSummary([]M{tool}),
				"completed_sources": chatConfirmedSteps(agent), "current_file": current, "current_graph": graph}
			var err error
			plan, err = q.analysisValue(AnalysisRequest{scopedAgent: true, Purpose: "chat_agent_plan", Schema: "ChatAgentPlan", Prompt: chatAgentPlanningPrompt, Input: input})
			if err != nil {
				t.Fatal(err)
			}
			ids := stringsArray(plan["steps"])
			if len(ids) != 1 || ids[0] != stage.tool {
				t.Fatalf("stage %d did not plan the requested operation: %v", i+1, plan)
			}
			input["tool"], input["instruction"] = tool, plan["instruction"]
			answer, err := q.analysisValue(AnalysisRequest{scopedAgent: true, Purpose: "chat_agent_fix", Schema: "ChatAgentArguments",
				schemaInput: M{"arguments_schema": tool["input_schema"]},
				Prompt:      "Подготовь аргументы только для tool. Используй его схему и инструкции. current_file — последняя сохранённая версия; копируй её id в file_id. current_graph — результаты чтения этой версии. При удалении узла включи удаление всех связанных рёбер. Не выдумывай ID существующих объектов. Сохраняй в рамках сеанса: если схема объявляет destination, используй temporary. Для нового файла используй имя из задания; при правке сохрани current_file.filename.",
				Input:       input})
			if err != nil {
				t.Fatal(err)
			}
			args = obj(answer, "arguments")
		})
		if i > 0 && args["file_id"] != current["id"] {
			t.Fatalf("stage %d did not choose the latest revision: %v", i+1, args)
		}
		run := previewRun(t, s, turn, stage.tool, args)
		result := waitEditorTestRun(t, s, run)
		entry := M{"prompt": stage.prompt, "plan": plan, "tool": stage.tool, "arguments": args, "result": pick(result, "id", "source_file", "filename", "status", "editor", "pages")}
		if i == 3 {
			preview = result
			if obj(result, "source_file")["id"] != current["id"] && obj(result, "context_ref")["file_id"] != current["id"] {
				t.Fatalf("preview not bound to the latest revision: %v", entry)
			}
		} else {
			if !validUUID(str(result, "id")) || result["id"] == current["id"] {
				t.Fatalf("stage %d did not save a new revision: %v", i+1, result)
			}
			current = pick(result, "id", "filename", "editor")
			policyJob(t, s, func(q *request) {
				file := q.pluginFileMetadata(q.one("SELECT * FROM plugin_files WHERE id=$1", current["id"]))
				current["editor"] = file["editor"]
			})
			editor := obj(current, "editor")
			if i == 0 {
				document = editor["document_id"]
			}
			if document == nil || editor["document_id"] != document || num(editor, "revision") != float64(i+1) {
				t.Fatalf("stage %d is not a revision of the original diagram: %v", i+1, editor)
			}
			read := waitEditorTestRun(t, s, previewRun(t, s, turn, "drawio:inspect_drawio", M{"file_id": current["id"]}))
			var content M
			check(json.Unmarshal([]byte(str(read, "text")), &content))
			graph = nil
			for _, cell := range workflowRecords(content["cells"]) {
				graph = append(graph, pick(cell, "id", "label", "source", "target"))
			}
			graphText := string(workflowJSON(graph))
			if (i < 2) != strings.Contains(graphText, "CRM") || (i > 0) != strings.Contains(strings.ToLower(graphText), "логистическ") {
				t.Fatalf("unexpected CRM/logistics state after stage %d: %s", i+1, graphText)
			}
			entry["graph"] = graph
		}
		prior := obj(agent, "execution_plan")
		if len(prior) > 0 {
			agent["execution_plan_history"] = append(workflowRecords(agent["execution_plan_history"]), prior)
		}
		stepID := []string{"create", "add_logistics", "remove_crm", "preview"}[i]
		receipt := M{"step_id": stepID, "result": "Выполнено. Сохранённый файл: " + str(current, "filename"), "verified": true,
			"artifact": M{"file_id": current["id"], "revision": obj(current, "editor")["revision"], "source_run_id": run}}
		agent["execution_plan"] = M{"steps": []M{{"id": stepID, "title": stage.prompt}}, "completed": []M{receipt}, "cursor": 1}
		evidence = append(evidence, entry)
		journeyArtifact(t, "four-prompts-context", evidence)
	}
	policyJob(t, s, func(q *request) {
		pages := workflowRecords(preview["pages"])
		if len(pages) != 1 {
			t.Fatalf("expected a single preview page: %v", preview)
		}
		img := q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", pages[0]["file_id"]))
		if !validPreviewPNG(img) {
			t.Fatal("preview is not a valid PNG")
		}
		if dir := os.Getenv("LIVE_LLM_ARTIFACT_DIR"); dir != "" {
			check(os.WriteFile(filepath.Join(dir, "shop-context-final.png"), img, 0600))
		}
		q.chatSaveExecutionContext(turn, M{"tool_agent": agent})
	})
	next := chatContextFixture(t, s, str(turn, "session_id"), "Продолжить работу", false)
	policyJob(t, s, func(q *request) {
		state := q.chatExecutionContext(next)
		steps := workflowRecords(state["confirmed_steps"])
		if len(steps) != 4 || obj(steps[3], "artifact")["file_id"] != current["id"] {
			t.Fatalf("the next turn did not receive the final accumulated context: %v", state)
		}
		journeyArtifact(t, "four-prompts-saved-context", state)
	})
}
