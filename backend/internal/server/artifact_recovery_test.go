package server

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestArtifactRecoveryMixedEvidencePreservesMissingContent(t *testing.T) {
	lines := artifactContentSourceLines("Учебная платформа\nОтдельный исходный подзаголовок")
	value := M{"slides": []M{{"id": "title", "notes": "Учебная платформа"}}}
	state := M{}
	problem := artifactSemanticCheckContentCoverage(state, lines, value, M{"faithful": false, "issues": []string{"Потерян подзаголовок"}, "coverage": []M{
		{"line_id": 1, "status": "supported", "quote": "Выдуманная цитата"},
		{"line_id": 2, "status": "missing", "reason": "Исходной фразы нет в документе"},
	}})
	if problem == "" || state["step_failure_kind"] == "llm_response" || !boolean(state, "semantic_edit_pending") || len(stringsArray(obj(state, "content_corrections")["missing_source_lines"])) != 1 {
		t.Fatalf("independent missing content lost behind quote error: %s %#v", problem, state)
	}
}

func TestArtifactRecoveryNotesDoNotClearVisibleCorrections(t *testing.T) {
	state := M{"content_corrections": M{"missing_source_lines": []string{"Q1: проектирование"}, "visible_issues": []string{"Вернуть дорожную карту на девятый слайд"}}}
	artifactSemanticPruneContentCorrections(state, M{"slides": []M{{"notes": "Q1: проектирование"}}})
	corrections := obj(state, "content_corrections")
	if len(stringsArray(corrections["missing_source_lines"])) != 0 || len(stringsArray(corrections["visible_issues"])) != 1 {
		t.Fatal("restoring notes erased a visible content loss", state)
	}
}

func TestArtifactRecoverySchemaErrorSupersedesOldInspection(t *testing.T) {
	input := M{"editable_value": true, "source": M{"validation": M{"status": "invalid", "error": "height exceeds canvas"}, "value": M{"slides": []M{{"id": "table"}}}},
		"last_result": M{"total_errors": 1, "errors": []M{{"required_h": 7.64}}}, "last_result_artifact": M{"revision": 2},
		"failure": M{"message": "height exceeds canvas", "tool_result": M{"errors": []M{{"required_h": 7.64}}}, "step": M{"goal": "old height calculation"}}}
	if artifactSemanticCorrectionInput(input) || input["repair_focus"] != "height exceeds canvas" || input["last_result"] != nil || obj(input, "failure")["tool_result"] != nil {
		t.Fatal("obsolete sizes override current schema error", input)
	}
	if num(obj(obj(input, "previous_inspection"), "source_ref"), "revision") != 2 || len(obj(obj(input, "source"), "value")) == 0 {
		t.Fatal("repair lost its saved source or diagnostic provenance", input)
	}
}

func TestArtifactRecoveryTargetsOnlyUnresolvedEvidence(t *testing.T) {
	lines := artifactContentSourceLines("Заголовок\nПодзаголовок\nЧисло 17")
	previous := M{"faithful": false, "issues": []string{"Подзаголовок отсутствует"}, "coverage": []M{
		{"line_id": 1, "status": "supported", "quote": "Ложная цитата"},
		{"line_id": 2, "status": "missing"},
		{"line_id": 3, "status": "supported", "quote": "Число 17"},
	}}
	evidence := artifactContentEvidence(lines, M{"text": "Заголовок. Число 17"}, previous)
	requested := artifactEvidenceRepairLines(lines, evidence)
	if len(requested) != 1 || num(requested[0], "line_id") != 1 {
		t.Fatal("full review repeated", requested)
	}
	merged := artifactMergeEvidenceReview(previous, M{"faithful": true, "coverage": []M{{"line_id": 1, "status": "supported", "quote": "Заголовок"}, {"line_id": 2, "status": "supported", "quote": "invented"}}}, requested)
	checks := workflowRecords(merged["coverage"])
	if checks[1]["status"] != "missing" || merged["faithful"] != false || len(stringsArray(merged["issues"])) != 1 {
		t.Fatal("unrelated evidence was overwritten", merged)
	}
	duplicated := workflowClone(previous)
	duplicated["coverage"] = append(workflowRecords(duplicated["coverage"]), checks[0])
	fixed := artifactMergeEvidenceReview(duplicated, M{"faithful": true, "coverage": []M{checks[0]}}, requested)
	if len(workflowRecords(fixed["coverage"])) != 3 {
		t.Fatal("valid replacement retained duplicate evidence", fixed)
	}
}

func TestArtifactRecoveryContentDeltaIgnoresGeometry(t *testing.T) {
	before := M{"slides": []M{{"id": "roadmap", "title": "Дорожная карта", "notes": "Q1: проектирование", "blocks": []M{{"type": "text", "text": "Q1: проектирование", "w": 5}}}}}
	after := workflowClone(before)
	slides := workflowRecords(after["slides"])
	blocks := workflowRecords(slides[0]["blocks"])
	blocks[0]["w"] = 8
	slides[0]["blocks"] = blocks
	after["slides"] = slides
	if len(artifactContentDelta(before, after)) != 0 {
		t.Fatal("geometry treated as content")
	}
	blocks[0]["text"] = "Проверка прав доступа"
	slides[0]["blocks"] = blocks
	after["slides"] = slides
	delta := artifactContentDelta(before, after)
	if len(delta) != 1 || delta[0]["slide_id"] != "roadmap" || !strings.Contains(string(workflowJSON(delta)), "Q1: проектирование") {
		t.Fatal("lost actual before/after", delta)
	}
}

func TestArtifactRecoverySkillChannelAvailableWithoutArtifact(t *testing.T) {
	for _, name := range []string{"ChatArtifactPlan", "ChatSemanticArtifactStep"} {
		for _, reviewing := range []bool{false, true} {
			var schema M
			check(json.Unmarshal(generationSchema(name, M{"review_required": reviewing}), &schema))
			decision := prepareSkillDecision("core.skills.read_file", M{"file_id": newID(), "offset": 0, "limit": 16000})
			if p := workflowSchemaProblem(schema, decision); p != "" {
				t.Fatal(name, reviewing, p)
			}
			if _, err := parseLLMContent(string(workflowJSON(decision)), name); err != nil {
				t.Fatal(err)
			}
			if workflowValidateSchema(schema, prepareSkillDecision("core.files.save", M{"text": "not allowed"})) {
				t.Fatal("skill channel allowed writes")
			}
		}
	}
}

func TestArtifactRecoveryMarkdownEvidence(t *testing.T) {
	lines := artifactContentSourceLines("# Презентация: Учебная платформа\n| Компонент | Технология |")
	value := M{"slides": []M{{"notes": "Учебная платформа", "blocks": []M{{"type": "table", "headers": []string{"Компонент", "Технология"}}}}}}
	review := M{"coverage": []M{{"line_id": 1, "status": "supported", "quote": ""}, {"line_id": 2, "status": "supported", "quote": "| Компонент | Технология |"}}}
	if problem := artifactContentCoverageProblem(lines, value, review); problem != "" {
		t.Fatal(problem)
	}
	state := M{"content_corrections": M{"missing_source_lines": []string{"# Презентация: Учебная платформа"}}}
	artifactSemanticPruneContentCorrections(state, value)
	if len(obj(state, "content_corrections")) != 0 {
		t.Fatal("normalized source evidence still requests a duplicate notes edit", state)
	}
	checks := workflowRecords(review["coverage"])
	checks[1]["quote"] = "| Компонент | Выдуманная технология |"
	review["coverage"] = checks
	if problem := artifactContentCoverageProblem(lines, value, review); !strings.Contains(problem, "Цитата") {
		t.Fatal("invented table evidence accepted", problem)
	}
}

func TestArtifactRecoveryEditConsequencesBlockDelivery(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Исправь размеры учебных слайдов, сохрани дорожную карту.", false)
	chatWorkflowModel(t, s, func(input M) any {
		if len(workflowRecords(input["changes"])) != 1 {
			t.Error("review lost actual delta", input)
		}
		return M{"faithful": false, "issues": []string{"roadmap: восстановить этап проектирования вместо проверки прав"}, "permissions": []M{}}
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		before := M{"slides": []M{{"id": "roadmap", "notes": "Q1: проектирование", "blocks": []M{{"type": "text", "text": "Q1: проектирование"}}}}}
		contextID := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", contextID, turn["session_id"], "Учебный макет", workflowJSON(before))
		base := q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, q.chatContextRecord(contextID, str(turn, "session_id"), false), nil, nil, nil)
		after := M{"slides": []M{{"id": "roadmap", "notes": "Q1: проектирование", "blocks": []M{{"type": "text", "text": "Проверка прав доступа"}}}}}
		q.exec("UPDATE chat_context_items SET value=$2,revision=revision+1 WHERE id=$1", contextID, workflowJSON(after))
		doc := q.artifactPublish(turn, str(base, "id"), 1, "Учебный макет", "application/json", nil, q.chatContextRecord(contextID, str(turn, "session_id"), false), nil, nil, nil)
		state := M{"document": doc, "repair_baseline": pick(base, "id", "revision")}
		if problem := q.artifactReviewEditConsequences(turn, state, M{"kind": "llm", "goal": "Исправить размеры"}); problem == "" || !boolean(state, "semantic_edit_pending") || len(stringsArray(obj(state, "content_corrections")["visible_issues"])) == 0 {
			t.Fatal("corrupted slide accepted", problem, state)
		}
		if num(obj(state, "document"), "revision") != 2 {
			t.Fatal("intermediate artifact lost")
		}
	})
}

func TestArtifactRecoveryPlanReadsSkillWithoutFileConversion(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-method"), "references/guide.md": []byte("Учебное оформление")}), "", 201)
	turn := chatContextFixture(t, s, "", "Создай учебный документ", false)
	chatWorkflowModel(t, s, func(input M) any { return prepareSkillDecision("core.skills.read", M{"skill_id": "synthetic-method"}) })
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		state := M{"phase": "plan", "protocol": "semantic-v1"}
		if problem := q.artifactSemanticPlan(turn, state); problem != "" {
			t.Fatal(problem)
		}
		if len(workflowRecords(state["skills"])) != 1 || state["phase"] != "plan" || state["document"] != nil || len(q.wfRows("SELECT id FROM wf_runs")) != 0 {
			t.Fatal("skill read became file execution", state)
		}
	})
}

func TestArtifactRecoveryEvidenceRetryUsesSavedVerdict(t *testing.T) {
	for _, succeeds := range []bool{true, false} {
		t.Run(map[bool]string{true: "recovered", false: "bounded"}[succeeds], func(t *testing.T) {
			s := testServer(t)
			turn := chatContextFixture(t, s, "", "Учебная платформа\nЧисло 17", false)
			calls := 0
			chatWorkflowModel(t, s, func(input M) any {
				calls++
				lines := workflowRecords(input["source_lines"])
				quote := "Выдуманное число"
				coverage := []M{}
				if calls == 1 {
					if len(lines) != 2 {
						t.Error("initial review incomplete", lines)
					}
					coverage = append(coverage, M{"line_id": 1, "status": "supported", "quote": "Учебная платформа", "reason": "В заметках"})
				} else {
					if len(lines) != 1 || num(lines[0], "line_id") != 2 {
						t.Error("repeated unrelated evidence", lines)
					}
					if succeeds {
						quote = "Число 17"
					}
				}
				coverage = append(coverage, M{"line_id": 2, "status": "supported", "quote": quote, "reason": "В заметках"})
				return M{"faithful": true, "issues": []string{}, "coverage": coverage}
			})
			artifactTestJob(t, s, func(q *request) {
				q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
				value := M{"slides": []M{{"id": "title", "notes": "Учебная платформа. Число 17"}}}
				id := newID()
				q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", id, turn["session_id"], "Учебный макет", workflowJSON(value))
				doc := q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, q.chatContextRecord(id, str(turn, "session_id"), false), nil, nil, nil)
				state := M{"protocol": "semantic-v1", "document": doc}
				if q.artifactPipelineContentProblem(turn, state) == "" {
					t.Fatal("invalid evidence accepted")
				}
				if succeeds {
					if problem := q.artifactPipelineContentProblem(turn, state); problem != "" {
						t.Fatal(problem)
					}
					if problem := q.artifactPipelineContentProblem(turn, state); problem != "" || calls != 2 {
						t.Fatal("valid snapshot rechecked", calls, problem)
					}
				} else {
					for i := 0; i < 3; i++ {
						if q.artifactPipelineContentProblem(turn, state) == "" {
							t.Fatal("invalid evidence accepted")
						}
					}
					if calls != 3 || !boolean(state, "recovery_exhausted") {
						t.Fatal("evidence recovery unbounded", calls, state)
					}
				}
			})
		})
	}
}

func TestArtifactRecoveryContentFailureWaitsForEdit(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Учебная платформа\nИсходный подзаголовок", false)
	calls := 0
	chatWorkflowModel(t, s, func(input M) any {
		calls++
		return M{"faithful": false, "issues": []string{"Потерян подзаголовок"}, "coverage": []M{
			{"line_id": 1, "status": "supported", "quote": "Учебная платформа", "reason": "В заметках"},
			{"line_id": 2, "status": "missing", "quote": "", "reason": "Отсутствует"},
		}}
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		id := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", id, turn["session_id"], "Учебный макет", workflowJSON(M{"slides": []M{{"id": "title", "notes": "Учебная платформа"}}}))
		doc := q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, q.chatContextRecord(id, str(turn, "session_id"), false), nil, nil, nil)
		state := M{"protocol": "semantic-v1", "document": doc}
		for i := 0; i < 3; i++ {
			if q.artifactPipelineContentProblem(turn, state) == "" {
				t.Fatal("missing subtitle accepted")
			}
		}
		if calls != 1 || len(stringsArray(obj(state, "content_corrections")["missing_source_lines"])) != 1 {
			t.Fatal("unchanged invalid document re-reviewed instead of waiting for correction", calls, state)
		}
	})
}

func TestArtifactRecoveryInvalidDraftRemainsEditable(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Исправь размещение учебного слайда", false)
	y := 7.9
	chatWorkflowModel(t, s, func(input M) any {
		if !boolean(input, "editable_value") || len(obj(obj(input, "source"), "value")) == 0 {
			t.Error("invalid draft became an unstructured file")
		}
		return M{"action": "edit_value", "changes": []M{{"op": "replace", "path": "/slides/0/blocks/0/y", "value": y}}}
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		value := M{"filename": "sample.pptx", "slides": []M{{"id": "one", "blocks": []M{{"type": "text", "text": "Учебный слайд", "y": 1}}}}}
		id := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", id, turn["session_id"], "Учебный макет", workflowJSON(value))
		doc := q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, q.chatContextRecord(id, str(turn, "session_id"), false), nil, nil, nil)
		schema := M{"type": "object", "properties": M{"slides": M{"type": "array", "items": M{"type": "object", "properties": M{"blocks": M{"type": "array", "items": M{"type": "object", "properties": M{"y": M{"type": "number", "maximum": 7.5}}}}}}}}}
		state := M{"protocol": "semantic-v1", "document": doc, "plan": M{"title": "Учебный макет"}, "generation_target": M{"input_schema": schema}, "failure": M{"message": "Неверная геометрия"}}
		step := M{"kind": "llm", "goal": "Исправить размещение"}
		if q.artifactSemanticLLM(turn, state, step) == "" {
			t.Fatal("invalid geometry accepted")
		}
		invalid := obj(state, "document")
		if invalid["context_id"] != id || obj(invalid, "validation")["status"] != "invalid" || num(invalid, "revision") != 2 {
			t.Fatal("invalid draft lost editable identity", invalid)
		}
		y = 6
		if problem := q.artifactSemanticLLM(turn, state, step); problem != "" {
			t.Fatal(problem)
		}
		if obj(state, "document")["id"] != doc["id"] || obj(state, "document")["context_id"] != id || num(obj(state, "document"), "revision") != 3 {
			t.Fatal("correction recreated the artifact", state)
		}
		if hash(obj(q.artifactSemanticLoad(turn, doc), "value")) != hash(value) {
			t.Fatal("baseline was overwritten")
		}
	})
}
