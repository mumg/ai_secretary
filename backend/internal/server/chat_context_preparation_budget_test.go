package server

import (
	"strings"
	"testing"
)

func TestChatContextStopsCompactingWhenEvidenceFits(t *testing.T) {
	body := M{"text": strings.Repeat("Нейтральные сведения учебного источника. ", 1000)}
	rows := []M{}
	for i := 0; i < 4; i++ {
		rows = append(rows, M{"run_id": newID(), "tool_id": "synthetic:source", "status": "COMPLETED", "arguments": M{"part": i}, "result": body})
	}
	input := M{"user_request": "Сведи сведения учебных источников.", "observations": rows}
	before := hash(input)
	content, _ := llmUserContent(input)
	estimate, _ := llmInputEstimate([]M{{"role": "system", "content": "Инструкция"}, {"role": "user", "content": content}}, nil)
	reserve := 1024
	context := estimate + reserve - llmTokenSize(body)/2
	packed, err := packChatInput(input, "Инструкция", nil, context, reserve)
	if err != nil {
		t.Fatal(err)
	}
	compacted := 0
	for _, row := range workflowRecords(packed["observations"]) {
		if boolean(row, "context_compacted") {
			compacted++
		}
	}
	if compacted != 1 || hash(input) != before {
		t.Fatal("packer hid more source bodies than needed to fit", compacted)
	}
}

func TestChatContextPacksDirectPreparations(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		items, context, reserve int
	}{{"small_window", 4, 32768, 4096}, {"reported_window", 17, 203250, 25406}} {
		t.Run(tc.name, func(t *testing.T) {
			reads := []M{}
			for i := 0; i < 5; i++ {
				items := []M{}
				for j := 0; j < tc.items; j++ {
					items = append(items, M{"id": newID(), "revision": 1, "cards": []M{{"key": "DEMO.stack", "object_id": "DEMO_SERVICE", "text": strings.Repeat("Учебный факт о технологии. ", 200), "truncated": false}}})
				}
				reads = append(reads, M{"tool_id": "core.memory.search", "arguments": M{"within": "DEMO_" + string(rune('A'+i))}, "status": "COMPLETED", "server_read": true, "result": M{"items": items, "total": tc.items, "next_offset": nil, "cards_complete": true}})
			}
			input := M{"user_request": "Составь полную таблицу технологий учебного продукта.", "context_preparation": reads}
			original := hash(input)
			if tc.name == "reported_window" {
				observations := []M{}
				for i := 0; i < 16; i++ {
					items := []M{}
					for j := 0; j < 50; j++ {
						items = append(items, M{"id": newID(), "description": strings.Repeat("Демонстрационное описание объекта. ", 8)})
					}
					observations = append(observations, M{"tool_id": "core.knowledge.objects", "run_id": newID(), "status": "COMPLETED", "result": M{"items": items, "total": 94, "next_offset": nil}})
				}
				input["observations"] = observations
			}
			original = hash(input)
			packed, err := packChatInput(input, "Обязательные инструкции", nil, tc.context, tc.reserve, 0.45)
			if err != nil {
				t.Fatal("addressable direct reads overflow the model window", err)
			}
			if packed["user_request"] != input["user_request"] || hash(input) != original {
				t.Fatal("packing altered the goal or durable evidence")
			}
			actual := workflowRecords(packed["context_preparation"])
			if hash(actual[0]["result"]) != hash(reads[0]["result"]) {
				t.Fatal("newest source page was hidden despite fitting on its own")
			}
			omitted := 0
			for i, read := range actual {
				if boolean(read, "context_compacted") {
					omitted++
					if read["tool_id"] != reads[i]["tool_id"] || hash(read["arguments"]) != hash(reads[i]["arguments"]) {
						t.Fatal("lost scoped source reader")
					}
				}
			}
			if omitted == 0 || num(obj(packed, "context_window"), "input_tokens_estimated")+float64(tc.reserve) > float64(tc.context) {
				t.Fatal("direct source preparation was not actually packed")
			}
			t.Logf("input: %.0f -> %.0f tokens; reply reserve: %d; window: %d", num(obj(packed, "context_window"), "input_tokens_before"), num(obj(packed, "context_window"), "input_tokens_estimated"), tc.reserve, tc.context)
		})
	}
}

func TestChatPreparationIndexSeparatesReadProofFromVisibleFacts(t *testing.T) {
	row := M{"tool_id": "core.memory.read", "arguments": M{"id": newID(), "card_key": "DEMO.stack", "offset": 0, "limit": 16000}, "result": M{"id": newID(), "revision": 3, "card_key": "DEMO.stack", "offset": 0, "end_offset": 12000, "next_offset": nil, "total": 12000, "text_complete": true, "text": "Учебное содержимое, скрываемое только из окна модели."}}
	index := chatPreparationContextIndex(row)
	if index["content_included"] != false || index["text"] != nil || index["text_complete"] != nil || obj(index, "source_read")["text_complete"] != true {
		t.Fatal("source read proof was confused with visible source content")
	}
	if hash(obj(index, "reader_call")["arguments"]) != hash(row["arguments"]) || num(obj(index, "source_read"), "revision") != 3 || num(obj(index, "source_read"), "end_offset") != 12000 {
		t.Fatal("lost scoped reader, revision or Unicode range")
	}
}

func TestChatContextDeduplicatesBodiesWithoutRemovingExecutions(t *testing.T) {
	first, latest := newID(), newID()
	result := M{"items": []M{{"id": newID(), "description": strings.Repeat("Учебное описание объекта. ", 600)}}}
	input := M{"user_request": "Сведи результаты.", "observations": []M{
		{"run_id": first, "tool_id": "core.knowledge.objects", "status": "COMPLETED", "arguments": M{"within": "DEMO"}, "result": result},
		{"run_id": latest, "tool_id": "core.knowledge.objects", "status": "COMPLETED", "arguments": M{"within": "DEMO"}, "result": result},
	}}
	before := hash(input)
	packed, err := packChatInput(input, "Инструкция", nil, 203250, 25406)
	if err != nil {
		t.Fatal(err)
	}
	rows := workflowRecords(packed["observations"])
	if len(rows) != 2 || rows[0]["run_id"] != first || rows[1]["run_id"] != latest || rows[0]["status"] != "COMPLETED" || hash(input) != before {
		t.Fatal("deduplication removed execution evidence or altered durable results")
	}
	index := obj(rows[0], "result")
	if obj(index, "same_result_as")["run_id"] != latest || !boolean(rows[0], "context_compacted") || hash(rows[1]["result"]) != hash(result) {
		t.Fatal("identical old payloads are still repeated despite a shared visible body")
	}
	if obj(obj(index, "reader_call"), "arguments")["run_id"] != first {
		t.Fatal("original execution is no longer addressable")
	}
}

func TestChatContextDoesNotMergeDifferentResultsOrCalls(t *testing.T) {
	for _, difference := range []string{"arguments", "revision", "failed", "same_run"} {
		t.Run(difference, func(t *testing.T) {
			first := M{"run_id": newID(), "tool_id": "synthetic.save", "status": "COMPLETED", "arguments": M{"key": "DEMO"}, "result": M{"id": newID(), "revision": 1, "text": strings.Repeat("Учебное сохранённое содержание. ", 500)}}
			second := workflowClone(first)
			second["run_id"] = newID()
			switch difference {
			case "arguments":
				second["arguments"] = M{"key": "ANOTHER_DEMO"}
			case "revision":
				obj(second, "result")["revision"] = 2
			case "failed":
				second["status"] = "FAILED"
			case "same_run":
				second["run_id"] = first["run_id"]
			}
			input := M{"user_request": "Проверь факты.", "observations": []M{first, second}}
			packed, err := packChatInput(input, "Инструкция", nil, 203250, 25406)
			if err != nil {
				t.Fatal(err)
			}
			if hash(packed["observations"]) != hash(input["observations"]) {
				t.Fatal("different evidence or self-reference was merged")
			}
		})
	}
}

func TestChatAssessmentKeepsEvidenceBeforeUnusedToolContracts(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Составь таблицу технологий учебного продукта.", false)
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"mode": "live", "object_type": "chat", "object_id": turn["id"]}
		rows := []M{}
		for i := 0; i < 4; i++ {
			rows = append(rows, M{"tool_id": "synthetic:source", "run_id": newID(), "status": "COMPLETED", "result": M{"text": "Источник " + string(rune('А'+i)) + ": " + strings.Repeat("Учебные факты о технологиях. ", 100)}})
		}
		tool := M{"id": "synthetic:presentation", "name": "Создать презентацию", "description": "Сборка презентации", "side_effects": false, "instructions": strings.Repeat("Подробные правила формирования презентаций. ", 4000), "input_schema": toolObject(M{"text": M{"type": "string"}}, "text")}
		input := M{"user_request": turn["query"], "pipeline_phase": "assessment", "preferred_tool_ids": []string{"synthetic:presentation"}, "tools": []M{tool}, "observations": rows}
		before := hash(input)
		packed, _, err := q.chatLLMInput(AnalysisRequest{Purpose: "chat_program_final", Schema: "ChatStepPlan", Input: input}, M{"provider": "ollama", "model": "synthetic-budget", "context_length": 65536}, 8192)
		if err != nil {
			t.Fatal(err)
		}
		actual := obj(M{"value": packed}, "value")
		for _, row := range workflowRecords(actual["observations"]) {
			if boolean(row, "context_compacted") || str(obj(row, "result"), "text") == "" {
				t.Fatal("unused presentation contracts evicted source facts during assessment")
			}
		}
		offered := workflowRecords(actual["tools"])
		if len(offered) != 1 || offered[0]["id"] != tool["id"] || offered[0]["input_schema"] != nil || offered[0]["instructions"] != nil || hash(input) != before {
			t.Fatal("assessment changed capabilities, durable input, or kept execution-only details")
		}
		schema := string(generationSchema("ChatStepPlan", actual))
		if !strings.Contains(schema, "core.memory.read") || !strings.Contains(schema, "card_key") {
			t.Fatal("assessment lost its scoped context reader contracts")
		}
	})
}

func TestChatContextKeepsFacetFactsBeforeAddressableCopies(t *testing.T) {
	facts := []M{}
	for _, part := range []string{"DEMO_A", "DEMO_B"} {
		facts = append(facts, M{"run_id": newID(), "tool_id": "core.knowledge.objects", "status": "COMPLETED", "arguments": M{"within": part, "aspect": "tech_stack"}, "result": M{"items": []M{{"id": part, "cards": []M{{"key": part + ".stack", "text": strings.Repeat(part+" Runtime 3.2; Store 16.4. ", 250), "truncated": false}}}}, "next_offset": nil}})
	}
	copyBody := M{"text": strings.Repeat("Сохранённый промежуточный материал учебного анализа. ", 3000)}
	rows := append(append([]M{}, facts...), M{"run_id": newID(), "tool_id": "core.execution.result", "status": "COMPLETED", "arguments": M{"run_id": newID()}, "result": copyBody}, M{"run_id": newID(), "tool_id": "synthetic:latest", "status": "COMPLETED", "result": M{"ok": true}})
	input := M{"user_request": "Составь полную таблицу технологий.", "requires_complete_sources": true, "observations": rows}
	original := hash(input)
	content, _ := llmUserContent(input)
	estimate, _ := llmInputEstimate([]M{{"role": "system", "content": "Инструкция"}, {"role": "user", "content": content}}, nil)
	packed, err := packChatInput(input, "Инструкция", nil, estimate+1024-llmTokenSize(copyBody)/2, 1024)
	if err != nil {
		t.Fatal(err)
	}
	actual := workflowRecords(packed["observations"])
	for i, fact := range facts {
		if boolean(actual[i], "context_compacted") || hash(actual[i]["result"]) != hash(fact["result"]) {
			t.Fatal("source facts evicted before an addressable intermediate copy", i)
		}
	}
	if !boolean(actual[2], "context_compacted") || hash(input) != original {
		t.Fatal("packing did not shorten the optional copy or altered the journal")
	}
}

func TestChatContextKeepsSourcesBeforeArchivedStepSummaries(t *testing.T) {
	body := M{"text": strings.Repeat("Точный учебный факт DemoRuntime 3.2. ", 200)}
	reader := M{"tool_id": "core.chat_context.read", "arguments": M{"id": newID(), "revision": 3}}
	input := M{"user_request": "Составь сводку.", "execution_plan": M{"completed": []M{{"step_id": "collect", "artifact": M{"reader": reader}, "result": strings.Repeat("Пересказ завершённого этапа учебного анализа. ", 2000)}}}, "observations": []M{{"run_id": newID(), "tool_id": "synthetic:source", "status": "COMPLETED", "result": body}, {"run_id": newID(), "tool_id": "synthetic:latest", "status": "COMPLETED", "result": M{"ok": true}}}}
	before := hash(input)
	content, _ := llmUserContent(input)
	estimate, _ := llmInputEstimate([]M{{"role": "system", "content": "Инструкция"}, {"role": "user", "content": content}}, nil)
	packed, err := packChatInput(input, "Инструкция", nil, estimate/2+1024, 1024)
	if err != nil {
		t.Fatal(err)
	}
	completed := workflowRecords(obj(packed, "execution_plan")["completed"])[0]
	if completed["result_content_included"] != false || completed["result"] != nil || hash(obj(completed, "artifact")["reader"]) != hash(reader) || hash(workflowRecords(packed["observations"])[0]["result"]) != hash(body) || hash(input) != before {
		t.Fatal("packing lost original source evidence or its archived summary reader")
	}
}

func TestChatFinalEvidenceExcludesPriorPassedRationale(t *testing.T) {
	checkpoint := M{"verified": true, "execution_step_id": "collect", "checks": []M{{"achievement_id": "a1", "achievement": "Собрать факты", "status": "met", "evidence": "Пересказ модели с диапазоном DemoRuntime 3–9"}}}
	for _, final := range []bool{false, true} {
		input := M{"pipeline_phase": "execution", "batch_verification": checkpoint, "verified_batch_checkpoint": checkpoint}
		if final {
			input["completion_review"] = true
		}
		before := hash(checkpoint)
		changed := chatIndexPriorBatchRationale(input)
		check := workflowRecords(obj(input, "verified_batch_checkpoint")["checks"])[0]
		if changed != final || (check["evidence"] == nil) != final || check["status"] != "met" || check["achievement_id"] != "a1" || hash(checkpoint) != before {
			t.Fatal("final evidence confused an old model rationale with source facts")
		}
		if final && chatIndexPriorBatchRationale(input) {
			t.Fatal("rationale indexing was not idempotent")
		}
	}
	failed := M{"pipeline_phase": "assessment", "batch_verification": M{"verified": false, "checks": []M{{"status": "unmet", "evidence": "Нужно дочитать источник"}}}}
	before := hash(failed)
	if chatIndexPriorBatchRationale(failed) || hash(failed) != before {
		t.Fatal("negative repair feedback was removed")
	}
}

func TestChatFinalEvidenceKeepsArchivedStepReader(t *testing.T) {
	reader := M{"tool_id": "core.chat_context.read", "arguments": M{"id": newID(), "revision": 7}}
	plan := M{"revision": 3, "completion_criteria": []string{"Сохранить все конкретные значения"}, "completed": []M{{"step_id": "collect", "artifact": M{"reader": reader}, "result": strings.Repeat("Прежний пересказ модели о диапазоне версий. ", 100)}}}
	input := M{"pipeline_phase": "assessment", "execution_plan": plan}
	before := hash(plan)
	if !chatIndexPriorBatchRationale(input) {
		t.Fatal("a prior model summary remained a final source")
	}
	actual := obj(input, "execution_plan")
	step := workflowRecords(actual["completed"])[0]
	if step["result"] != nil || step["result_content_included"] != false || hash(obj(step, "artifact")["reader"]) != hash(reader) || hash(actual["completion_criteria"]) != hash(plan["completion_criteria"]) || actual["revision"] != float64(3) || hash(plan) != before {
		t.Fatal("summary indexing changed the accepted goal, reader or durable plan")
	}
}

func TestChatFinalFacetMetadataIsCompactBeforeAnyBudgetRefusal(t *testing.T) {
	text := strings.Repeat("DemoRuntime 3.2; DemoStore 16.4. ", 40)
	row := M{"tool_id": "core.knowledge.objects", "run_id": newID(), "status": "COMPLETED", "arguments": M{"within": "DEMO", "aspect": "tech_stack"}, "result": M{"items": []M{{"id": "DEMO_A", "name": "Учебный компонент", "level": "контейнер", "space": "Учебное пространство", "cards": []M{{"key": "DEMO_A.stack", "object_id": "DEMO_A", "aspects": []string{"tech_stack"}, "text": text, "truncated": false, "next_offset": nil, "offset": 0}}}, {"id": "DEMO_B", "name": "Компонент без карточки", "cards": []M{}}}, "total": 2, "next_offset": nil}}
	for _, mode := range []string{"assessment", "completion_review", "batch_achievement_review"} {
		input := M{"user_request": "Составь таблицу технологий.", "observations": []M{row}}
		if mode == "assessment" {
			input["pipeline_phase"] = mode
		} else {
			input[mode] = true
		}
		before := hash(input)
		packed, err := packChatInput(input, "Инструкция", nil, 1000000, 10000)
		if err != nil {
			t.Fatal(err)
		}
		actual := workflowRecords(packed["observations"])[0]
		result := obj(actual, "result")
		items := workflowRecords(result["items"])
		if !boolean(result, "fact_metadata_compacted") || len(items) != 1 || obj(items[0], "complete_cards")["DEMO_A.stack"] != text || len(stringsArray(result["objects_without_cards"])) != 1 || boolean(actual, "context_compacted") || hash(input) != before {
			t.Fatal("an unknown or large model window delayed lossless source packing until timeout")
		}
	}
}
