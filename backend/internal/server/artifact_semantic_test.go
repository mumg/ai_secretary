package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestSemanticArtifactPlan(t *testing.T) {
	plan := M{"goal": "Создать и показать учебную диаграмму draw.io", "steps": []M{
		{"kind": "llm", "goal": "Сгенерировать исходник диаграммы draw.io"},
		{"kind": "tool", "goal": "Выполнить автоматическую раскладку диаграммы draw.io"},
		{"kind": "tool", "goal": "Получить изображение диаграммы"},
		{"kind": "tool", "goal": "Показать изображение в чате"},
	}}
	if _, err := parseLLMContent(string(workflowJSON(plan)), "ChatArtifactPlan"); err != nil {
		t.Fatal("semantic plan without interface wiring must be accepted", err)
	}
	for _, field := range []string{"operation", "input", "media_type", "query", "format", "tool_id"} {
		invalid := workflowClone(plan)
		steps := workflowRecords(invalid["steps"])
		steps[0][field] = "invented"
		invalid["steps"] = steps
		if _, err := parseLLMContent(string(workflowJSON(invalid)), "ChatArtifactPlan"); err == nil {
			t.Errorf("model plan must not contain executor field %s", field)
		}
	}
}

func TestSemanticArtifactContentCorrectionsRequireWrite(t *testing.T) {
	state := M{"protocol": "semantic-v1"}
	lines := artifactContentSourceLines("Учебная платформа\nИсходный подзаголовок\nПокажи результат")
	artifactSemanticRememberContentCorrections(state, lines, M{"coverage": []M{
		{"line_id": 1, "status": "supported"}, {"line_id": 2, "status": "missing", "reason": "Похожая фраза не заменяет исходную"}, {"line_id": 3, "status": "instruction"}, {"line_id": 99, "status": "missing"},
	}})
	missing := stringsArray(obj(state, "content_corrections")["missing_source_lines"])
	if !boolean(state, "semantic_edit_pending") || len(missing) != 1 || missing[0] != "Исходный подзаголовок" {
		t.Fatal("lost actionable missing content", state)
	}
	artifactSemanticRememberContentCorrections(state, lines, M{"coverage": []M{{"line_id": 2, "status": "supported"}}})
	if !boolean(state, "semantic_edit_pending") {
		t.Fatal("review metadata bypassed the required write")
	}
	artifactSemanticPruneContentCorrections(state, M{"slides": []M{{"notes": "Другой текст"}}})
	if len(obj(state, "content_corrections")) == 0 {
		t.Fatal("unresolved correction lost")
	}
	artifactSemanticPruneContentCorrections(state, M{"slides": []M{{"notes": "Исходный\nподзаголовок"}}})
	if len(obj(state, "content_corrections")) != 0 || state["content_checked_hash"] != nil {
		t.Fatal("resolved correction persisted or bypassed content review", state)
	}
}

func TestSemanticArtifactAssemblyTextUsesSupportedEvidence(t *testing.T) {
	source := M{"slides": []M{{"notes": "Полные исходные факты", "blocks": []M{{"type": "image", "file_id": "brand.logo"}, {"type": "text", "text": "14 дней", "font_size": 24}}}}, "theme": M{"font": "Synthetic font"}}
	result := M{"items": []M{{"slide": 1, "notes": "Полные исходные факты", "blocks": []M{{"type": "text", "text": "14 дней"}}}}, "images": []M{{"part": "ppt/media/image.png"}}}
	input := artifactAssemblyTextInput(source, result)
	encoded := string(workflowJSON(input))
	if strings.Contains(encoded, "brand.logo") || strings.Contains(encoded, "font_size") || strings.Contains(encoded, "title_metadata") || strings.Contains(encoded, "\"type\"") || strings.Contains(encoded, "ppt/media") || !strings.Contains(encoded, "14 дней") || !strings.Contains(encoded, "Полные исходные факты") {
		t.Fatal("unsupported media evidence or lost text", input)
	}
	if len(workflowRecords(workflowRecords(source["slides"])[0]["blocks"])) != 2 {
		t.Fatal("review projection mutated source")
	}
}

func TestSemanticArtifactAssemblyReviewHasTrustedSource(t *testing.T) {
	state := M{"inspection_review_pending": true, "last_result_io": M{"input_kind": "file", "output_kind": "inspection"}}
	if !artifactSemanticNeedsAssemblyReview(state, M{"value": M{"slides": []M{{"title": "Учебный слайд"}}}}) {
		t.Fatal("assembled file not reviewed against source")
	}
	if artifactSemanticNeedsAssemblyReview(state, M{"value": M{"unrelated": "document"}}) || artifactSemanticNeedsAssemblyReview(state, M{}) {
		t.Fatal("comparison without an expected source")
	}
	obj(state, "last_result_io")["input_kind"] = "value"
	if artifactSemanticNeedsAssemblyReview(state, M{"value": M{"slides": []M{{}}}}) {
		t.Fatal("layout inspection treated as assembled file")
	}
}

func TestSemanticArtifactEditDoesNotExposeCreationSchema(t *testing.T) {
	input := M{"editable_value": true, "value_schema": M{"type": "object"}, "source": M{"value": M{"slides": []M{{"title": "Учебный слайд"}}}}}
	artifactSemanticEditInput(input)
	if input["value_schema"] != nil || len(obj(input, "source")) == 0 {
		t.Fatal("editing prompt lost its source or retained creation defaults")
	}
	var schema M
	check(json.Unmarshal(generationSchema("ChatSemanticArtifactStep", input), &schema))
	patch := M{"action": "edit_value", "changes": []M{{"op": "replace", "path": "/slides/0/title", "value": "Исправленный слайд"}}}
	if problem := workflowSchemaProblem(schema, patch); problem != "" {
		t.Fatal(problem)
	}
	if workflowSchemaProblem(schema, M{"action": "write_text", "filename": "deck.pptx", "text": "{}"}) == "" {
		t.Fatal("editing without creation schema allowed raw-text replacement")
	}
}

func TestSemanticArtifactStructuredEditRetainsContract(t *testing.T) {
	state := M{"document": M{"id": newID(), "context_id": newID()}}
	raw := M{"id": "raw", "artifact_io": M{"input_kind": "file"}}
	structured := M{"id": "structured", "artifact_io": M{"input_kind": "value"}}
	got := artifactSemanticGenerationCatalog([]M{raw, structured}, state)
	if !artifactSemanticPreserveStructuredSource(state) || len(got) != 1 || got[0]["id"] != "structured" {
		t.Fatal("structured source lost its editable contract", got)
	}
	state["source_action"] = "convert"
	if artifactSemanticPreserveStructuredSource(state) || len(artifactSemanticGenerationCatalog([]M{raw, structured}, state)) != 2 {
		t.Fatal("explicit conversion was blocked")
	}
}

func TestSemanticArtifactModelFailureKeepsPendingReview(t *testing.T) {
	state := M{"protocol": "semantic-v1", "phase": "execute", "inspection_review_pending": true, "document": M{"id": newID(), "revision": 7}, "plan": M{"steps": []M{{"kind": "llm", "goal": "Оценить инспекцию"}}}, "cursor": 0}
	before := hash(obj(state, "document"))
	artifactPipelineRecordFailure(state, M{"kind": "llm_response", "message": "Model response repeated"})
	if state["phase"] != "plan" || !boolean(state, "inspection_review_pending") || hash(obj(state, "document")) != before {
		t.Fatal("model failure changed the document or waived its pending review", state)
	}
	artifactPipelineRecordFailure(state, M{"kind": "quality", "message": "Actual document error"})
	if boolean(state, "inspection_review_pending") {
		t.Fatal("document correction cannot write while review is pending")
	}
}

func TestSemanticArtifactContentRetryKeepsAcceptedInspection(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Учебный факт", false)
	inspections, contents := 0, 0
	chatWorkflowModel(t, s, func(input M) any {
		if input["source_lines"] != nil {
			contents++
			quote := "Выдуманная цитата"
			if contents > 1 {
				quote = "Учебный факт"
			}
			coverage := []M{{"line_id": 1, "status": "supported", "quote": quote, "reason": "Сохранён"}}
			return M{"faithful": true, "issues": []string{}, "coverage": coverage}
		}
		inspections++
		return M{"action": "continue", "reason": "Инспекция принята"}
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		id := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", id, turn["session_id"], "Учебный макет", workflowJSON(M{"slides": []M{{"notes": "Учебный факт"}}}))
		doc := q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, q.chatContextRecord(id, str(turn, "session_id"), false), nil, nil, nil)
		step := M{"kind": "llm", "goal": "Оценить результат проверки"}
		state := M{"protocol": "semantic-v1", "document": doc, "inspection_review_pending": true, "last_result": M{"ok": true}, "plan": M{"steps": []M{step}}, "phase": "execute", "cursor": 0}
		problem := q.artifactSemanticLLM(turn, state, step)
		if problem == "" || state["step_failure_kind"] != "llm_response" || len(artifactSemanticInspectionApproval(state)) == 0 {
			t.Fatal("invalid content review lost the accepted inspection", problem, state)
		}
		artifactPipelineRecordFailure(state, M{"kind": "llm_response", "message": problem})
		state = workflowClone(state) // Persisted workflow state survives a retry.
		delete(state, "step_failure_kind")
		if problem = q.artifactSemanticLLM(turn, state, step); problem != "" || inspections != 1 || contents != 2 || boolean(state, "inspection_review_pending") {
			t.Fatal("content retry re-ran or waived the accepted inspection", problem, inspections, contents, state)
		}
		if num(q.artifactRevision(turn, str(doc, "id"), 0, false), "revision") != 1 {
			t.Fatal("verification retry changed the document")
		}
		changed := workflowClone(state)
		obj(changed, "document")["revision"] = 2
		if len(artifactSemanticInspectionApproval(changed)) > 0 {
			t.Fatal("old inspection approved a new revision")
		}
		changed = workflowClone(state)
		changed["last_result"] = M{"ok": false}
		if len(artifactSemanticInspectionApproval(changed)) > 0 {
			t.Fatal("changed inspection reused an old approval")
		}
	})
}

func TestSemanticArtifactReviewUsesCurrentEvidence(t *testing.T) {
	input := M{"plan": M{"goal": "old proposed coordinates"}, "analyses": []M{{"text": "failed calculation"}}, "failure": M{"message": "older revision"}, "user_request": "Учебная презентация", "source": M{"revision": 7}, "last_result": M{"ok": true}, "skills": []M{{"id": "synthetic-skill"}}}
	artifactSemanticReviewInput(input)
	for _, field := range []string{"plan", "analyses", "failure"} {
		if _, ok := input[field]; ok {
			t.Fatal("stale reasoning leaked into review", field)
		}
	}
	for _, field := range []string{"user_request", "source", "last_result", "skills"} {
		if input[field] == nil {
			t.Fatal("current evidence lost", field)
		}
	}
}

func TestSemanticArtifactInspectionSchedulesReview(t *testing.T) {
	for _, hasNext := range []bool{true, false} {
		steps := []M{{"kind": "tool", "goal": "Проверить файл"}}
		if hasNext {
			steps = append(steps, M{"kind": "tool", "goal": "Показать файл"})
		}
		state := M{"protocol": "semantic-v1", "inspection_review_pending": true, "cursor": 1, "plan": M{"steps": steps}, "semantic_plan": M{"steps": steps}, "repairs": 0}
		if !artifactSemanticRequireReview(state) || artifactPipelineCurrent(state)["kind"] != "llm" {
			t.Fatal("inspection skipped model assessment")
		}
		if artifactSemanticRequireReview(state) {
			t.Fatal("assessment scheduled twice")
		}
		if num(state, "repairs") != 0 || len(obj(state, "failure")) != 0 {
			t.Fatal("successful inspection treated as failed content")
		}
		got := workflowRecords(obj(state, "plan")["steps"])
		if hasNext && got[len(got)-1]["goal"] != "Показать файл" {
			t.Fatal("remaining plan was lost")
		}
	}
}

func TestSemanticArtifactActionCannotBecomePreview(t *testing.T) {
	inspector := M{"name": "Проверить макет PowerPoint", "artifact_io": M{"operation": "inspect"}}
	reader := M{"name": "Прочитать презентацию PowerPoint", "artifact_io": M{"operation": "inspect"}}
	if artifactSemanticActionCompatible("read", inspector) || !artifactSemanticActionCompatible("read", reader) {
		t.Fatal("reading was substituted with validation")
	}
	preview := M{"artifact_io": M{"operation": "show", "output_kind": "preview"}}
	renderer := M{"artifact_io": M{"operation": "show", "output_kind": "preview", "output_media_type": "image/png", "input_media_types": []string{"application/json"}}}
	if !artifactSemanticActionCompatible("render", renderer) || artifactSemanticActionCompatible("transform", renderer) {
		t.Fatal("combined renderer/show capability confused with layout")
	}
	obj(renderer, "artifact_io")["input_media_types"] = []string{"image/png"}
	if artifactSemanticActionCompatible("render", renderer) {
		t.Fatal("image viewer treated as a native-document renderer")
	}
	for _, goal := range []string{"Выполнить автораскладку элементов draw.io", "Создать файл из исходника", "Прочитать собранный файл", "Экспортировать диаграмму в PNG"} {
		if artifactSemanticActionCompatible(artifactSemanticAction(goal), preview) {
			t.Fatal("action was substituted with preview", goal)
		}
	}
	if !artifactSemanticActionCompatible(artifactSemanticAction("Показать полученное изображение"), preview) {
		t.Fatal("actual preview rejected")
	}
	layout := M{"artifact_io": M{"operation": "transform", "output_kind": "file"}}
	if !artifactSemanticActionCompatible(artifactSemanticAction("Выполнить автораскладку диаграммы"), layout) {
		t.Fatal("layout rejected")
	}
	obj(layout, "artifact_io")["input_kind"] = "file"
	obj(layout, "artifact_io")["input_media_types"] = []string{"text/plain"}
	obj(preview, "artifact_io")["input_kind"] = "file"
	obj(preview, "artifact_io")["input_media_types"] = []string{"image/png"}
	doc := M{"id": newID(), "revision": 1, "file_id": newID(), "media_type": "text/plain"}
	png := M{"id": newID(), "revision": 1, "file_id": newID(), "media_type": "image/png", "source_ref": pick(doc, "id", "revision")}
	methods, input, media := artifactSemanticActionCandidates([]M{preview, layout}, doc, png, "transform")
	if len(methods) != 1 || input["id"] != doc["id"] || media != "text/plain" {
		t.Fatal("saved document was not reused for layout", methods, input)
	}
}

func TestSemanticArtifactDeliveryReusesIdenticalRenderedImage(t *testing.T) {
	doc := M{"id": newID(), "revision": 3}
	rendered := M{"id": newID(), "file_id": newID(), "source_ref": pick(doc, "id", "revision"), "validation": M{"sha256": "same-image"}}
	state := M{"document": doc, "rendered": rendered, "semantic_delivery_source": pick(doc, "id", "revision"), "semantic_delivery_pages": []M{{"sha256": "same-image"}}}
	args := M{"file_id": rendered["file_id"]}
	if !artifactSemanticDeliveryDuplicate(state, M{"id": "another-renderer"}, args, rendered) {
		t.Fatal("the same image of the same revision would be shown twice")
	}
	doc["revision"] = 4
	if artifactSemanticDeliveryDuplicate(state, M{"id": "another-renderer"}, args, rendered) {
		t.Fatal("previous revision prevented a new delivery")
	}
	doc["revision"] = 3
	obj(rendered, "validation")["sha256"] = "different-image"
	if artifactSemanticDeliveryDuplicate(state, M{"id": "another-renderer"}, args, rendered) {
		t.Fatal("different rendered content was hidden")
	}
}

func TestSemanticArtifactAnalysisIsBounded(t *testing.T) {
	text := strings.Repeat("Я", 1501)
	if _, err := parseLLMContent(string(workflowJSON(M{"action": "analysis", "text": text})), "ChatSemanticArtifactStep"); err == nil {
		t.Fatal("unbounded method recitation accepted as analysis")
	}
	if _, err := parseLLMContent(string(workflowJSON(M{"action": "write_text", "filename": "document.txt", "text": text})), "ChatSemanticArtifactStep"); err != nil {
		t.Fatal("analysis bound truncated document content", err)
	}
}

func TestSemanticArtifactContentReviewCanReason(t *testing.T) {
	q := &request{server: &Server{}}
	if !boolean(q.llmThinkingConfig(AnalysisRequest{Schema: "ArtifactContentReview", Reasoning: true}, M{}), "thinking_effective") {
		t.Fatal("content analysis silently lost its requested reasoning mode")
	}
	if boolean(q.llmThinkingConfig(AnalysisRequest{Schema: "ChatGoalReview", Reasoning: true}, M{}), "thinking_effective") {
		t.Fatal("artifact review changed ordinary command verification")
	}
}

func TestSemanticArtifactContentPathsDoNotDependOnPointerSpelling(t *testing.T) {
	value := M{"slides": []M{{"id": "intro", "notes": "Исходные заметки", "blocks": []M{{"x": 1, "y": 2}}}}}
	original := hash(value)
	for _, path := range []string{"/slides/0/blocks/0/x", "slides/0/blocks/0/x", "slides[0].blocks[0].x"} {
		t.Run(path, func(t *testing.T) {
			answer := M{"action": "edit_value", "changes": []M{{"op": "replace", "path": path, "value": 3}}}
			if _, err := parseLLMContent(string(workflowJSON(answer)), "ChatSemanticArtifactStep"); err != nil {
				t.Fatal("content address rejected as a tool interface", err)
			}
			changes, problem := artifactSemanticContentChanges(value, answer["changes"])
			if problem != "" {
				t.Fatal(problem)
			}
			after := chatContextPatchedValue(value, changes)
			slide := workflowRecords(after["slides"])[0]
			if num(workflowRecords(slide["blocks"])[0], "x") != 3 || slide["notes"] != "Исходные заметки" || hash(value) != original {
				t.Fatal("wrong content was changed", after)
			}
		})
	}
	for _, path := range []string{"slides[-1].notes", "slides[*].notes", "slides..notes", "slides[0]/notes", "slides['0'].notes"} {
		if _, problem := artifactSemanticContentChanges(value, []M{{"op": "replace", "path": path, "value": "test"}}); problem == "" {
			t.Fatal("unsupported ambiguous address accepted", path)
		}
	}
	if _, problem := artifactSemanticContentChanges(M{"a.b": "literal", "a": M{"b": "nested"}}, []M{{"op": "remove", "path": "a.b"}}); problem == "" {
		t.Fatal("literal key conflict accepted")
	}
	remove := M{"action": "edit_value", "changes": []M{{"op": "remove", "path": "/slides/0/notes"}}}
	if _, err := parseLLMContent(string(workflowJSON(remove)), "ChatSemanticArtifactStep"); err != nil {
		t.Fatal("remove incorrectly requires a value", err)
	}
	changes, _ := artifactSemanticContentChanges(value, remove["changes"])
	if workflowRecords(chatContextPatchedValue(value, changes)["slides"])[0]["notes"] != nil {
		t.Fatal("remove did not apply")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("nonexistent content address accepted")
			}
		}()
		changes, _ := artifactSemanticContentChanges(value, []M{{"op": "replace", "path": "slides[9].notes", "value": "test"}})
		chatContextPatchedValue(value, changes)
	}()
	if hash(value) != original {
		t.Fatal("failed patch mutated saved content")
	}
}

func TestSemanticArtifactContentReviewPreservesMeaningWithoutLayout(t *testing.T) {
	value := M{"title": "Учебная презентация", "theme": M{"font": "Example"}, "slides": []M{{
		"id": "overview", "title": "Показатели", "notes": "Полный исходный текст", "blocks": []M{
			{"type": "text", "text": "Видимый заголовок", "font_size": 48, "x": 1},
			{"type": "bullets", "items": []string{"Пункт один", "Покрытие — 68%"}, "h": 2},
			{"type": "table", "rows": [][]string{{"Метрика", "14 дней"}}, "w": 4},
			{"type": "chart", "chart_type": "bar", "series": []M{{"name": "Доступность", "labels": []string{"Текущая"}, "values": []float64{99.5}}}, "y": 3},
			{"type": "image", "file_id": "synthetic-image", "alt": "Учебная иллюстрация", "w": 2},
		},
	}}}
	before := hash(value)
	review := artifactContentReviewValue(value)
	slide := workflowRecords(review["slides"])[0]
	if review["theme"] != nil || slide["blocks"] != nil || slide["notes"] != "Полный исходный текст" || hash(value) != before {
		t.Fatal("projection mutated source, lost notes or retained layout", review)
	}
	text := strings.Join(stringsArray(slide["texts"]), "\n")
	for _, expected := range []string{"Видимый заголовок", "Пункт один", "68%", "14 дней"} {
		if !strings.Contains(text, expected) {
			t.Fatal("visible content was lost", expected, review)
		}
	}
	chart := workflowRecords(slide["charts"])[0]
	if !strings.Contains(string(workflowJSON(chart["series"])), "99.5") || chart["y"] != nil {
		t.Fatal("chart data was lost or geometry leaked", chart)
	}
	image := workflowRecords(slide["images"])[0]
	if image["alt"] != "Учебная иллюстрация" || image["w"] != nil {
		t.Fatal("image description was lost or geometry leaked", image)
	}
	if hash(artifactContentReviewValue(review)) != hash(review) {
		t.Fatal("projecting an existing text view lost content")
	}
	other := M{"document": []M{{"text": "Другой тип документа"}}}
	if hash(artifactContentReviewValue(other)) != hash(other) {
		t.Fatal("non-presentation content changed")
	}
}

func TestSemanticArtifactContentCoverage(t *testing.T) {
	lines := artifactContentSourceLines("Покажи презентацию\n\nИсходная тема\nИсходный подзаголовок")
	value := M{"slides": []M{{"notes": "Исходная тема\nИсходный подзаголовок"}}}
	review := M{"faithful": true, "coverage": []M{
		{"line_id": 1, "status": "instruction", "quote": "", "reason": "Подготовлены слайды"},
		{"line_id": 2, "status": "supported", "quote": "Исходная тема"},
		{"line_id": 3, "status": "supported", "quote": "Исходный подзаголовок"},
	}}
	if problem := artifactContentCoverageProblem(lines, value, review); problem != "" {
		t.Fatal(problem)
	}
	for _, mode := range []string{"omission", "duplicate", "invented_quote", "missing"} {
		t.Run(mode, func(t *testing.T) {
			bad := workflowClone(review)
			coverage := workflowRecords(bad["coverage"])
			switch mode {
			case "omission":
				coverage = coverage[:2]
			case "duplicate":
				coverage[2]["line_id"] = 2
			case "invented_quote":
				coverage[2]["quote"] = "Несуществующая фраза"
			case "missing":
				coverage[2]["status"] = "missing"
			}
			bad["coverage"] = coverage
			if artifactContentCoverageProblem(lines, value, bad) == "" {
				t.Fatal("unsubstantiated faithful verdict accepted")
			}
		})
	}
}

func TestSemanticArtifactReviewFailureDoesNotEditContent(t *testing.T) {
	lines := artifactContentSourceLines("Сохранённый подзаголовок")
	value := M{"slides": []M{{"notes": "Сохранённый подзаголовок"}}}
	for _, mode := range []string{"literal_empty_quote", "invented_quote", "absent_source", "missing", "visible_missing"} {
		t.Run(mode, func(t *testing.T) {
			state := M{}
			check := M{"line_id": 1, "status": "supported", "quote": ""}
			source := workflowClone(value)
			switch mode {
			case "invented_quote":
				check["quote"] = "Выдуманная цитата"
			case "absent_source":
				source = M{"slides": []M{{"notes": "Другой текст"}}}
			case "missing":
				check["status"] = "missing"
				source = M{"slides": []M{{"notes": "Другой текст"}}}
			case "visible_missing":
				check["status"] = "missing"
			}
			problem := artifactSemanticCheckContentCoverage(state, lines, source, M{"coverage": []M{check}})
			if mode == "literal_empty_quote" {
				if problem != "" || len(state) != 0 {
					t.Fatal("literal source match was not recognized", problem, state)
				}
			} else if mode == "missing" || mode == "visible_missing" {
				if problem == "" || state["step_failure_kind"] != nil || !boolean(state, "semantic_edit_pending") {
					t.Fatal("actual content loss did not request correction", problem, state)
				}
				if mode == "visible_missing" && state["content_corrections"] != nil {
					t.Fatal("visible omission requested re-adding an already saved note", state)
				}
			} else if problem == "" || state["step_failure_kind"] != "llm_response" || state["content_corrections"] != nil || state["semantic_edit_pending"] != nil {
				t.Fatal("invalid review requested a document edit", problem, state)
			}
		})
	}
}

func TestSemanticArtifactUnchangedWriteAfterCorrectionNeedsInspection(t *testing.T) {
	id := newID()
	state := M{"document": M{"id": id, "revision": 6}, "failure": M{"message": "Layout rejected", "source_ref": M{"id": id, "revision": 5}}}
	if artifactSemanticUnchangedCorrection(state) {
		t.Fatal("a new saved revision was rejected before its first inspection")
	}
	obj(state, "document")["revision"] = 5
	if !artifactSemanticUnchangedCorrection(state) {
		t.Fatal("the failed revision was accepted unchanged")
	}
}

func TestSemanticArtifactUsesActualInputFormat(t *testing.T) {
	var definitions []M
	check(json.Unmarshal(must(os.ReadFile("../../../plugins/drawio/tools.json")), &definitions))
	doc := M{"id": newID(), "revision": 1, "file_id": newID(), "media_type": "text/plain"}
	tools, _, media := artifactSemanticCandidates(definitions, doc, nil)
	found := false
	for _, tool := range tools {
		found = found || tool["id"] == "layout_drawio"
	}
	if !found || media != "text/plain" {
		t.Fatal("generated text cannot reach drawio's own validator")
	}
	doc["media_type"] = "application/vnd.jgraph.mxfile"
	rendered := M{"id": newID(), "file_id": newID(), "media_type": "image/png", "source_ref": pick(doc, "id", "revision")}
	show := M{"id": "show", "artifact_io": M{"input_kind": "file", "input_media_types": []string{"image/png"}, "output_kind": "preview", "output_media_type": "image/png"}}
	tools, input, media := artifactSemanticCandidates(append(definitions, show), doc, rendered)
	if len(tools) != 1 || tools[0]["id"] != "show" || input["id"] != rendered["id"] || media != "image/png" {
		t.Fatal("next step did not receive actual PNG result", tools, media)
	}
	doc["revision"] = 2
	_, input, media = artifactSemanticCandidates(definitions, doc, rendered)
	if input["id"] != doc["id"] || media != "application/vnd.jgraph.mxfile" {
		t.Fatal("stale derived image was reused")
	}
}

func TestSemanticArtifactFailureReplansSavedResult(t *testing.T) {
	doc := M{"id": newID(), "context_id": newID(), "revision": 3}
	state := M{"protocol": "semantic-v1", "phase": "execute", "inspection_review_pending": true, "document": doc, "plan": M{"steps": []M{{"kind": "tool", "goal": "Проверить презентацию"}}}, "bound_step": M{"operation": "inspect"}}
	state["analyses"] = []M{{"text": "Неудачная гипотеза о компоновке"}}
	artifactPipelineRecordFailure(state, M{"message": "Неверный исходник", "tool_result": M{"ok": false}})
	if state["phase"] != "plan" || boolean(state, "inspection_review_pending") || obj(state, "document")["id"] != doc["id"] || len(obj(state, "bound_step")) != 0 {
		t.Fatal("failure bypassed replanning or lost artifact", state)
	}
	if state["analyses"] != nil {
		t.Fatal("failed reasoning remains a constraint for the new attempt")
	}
	if semanticResultProblem(M{"ok": true, "warnings": []string{"text wrapped"}}) != "" {
		t.Fatal("successful correction must be reviewed by LLM, not rejected as a tool failure")
	}
	if semanticResultProblem(M{"ok": false}) == "" {
		t.Fatal("failed inspection passed")
	}
}

func TestSemanticArtifactFallbackKeepsComplexSourceDownloadable(t *testing.T) {
	path := artifactDeliveryPath("text/plain", false, artifactFallbackComponents(), artifactFormat("application/vnd.jgraph.mxfile", nil))
	if len(path) != 1 || path[0]["media_type"] != artifactDownloadMedia {
		t.Fatal("unprocessed drawio source became ordinary readable text", path)
	}
	path = artifactDeliveryPath("text/plain", false, artifactFallbackComponents(), artifactFormat("text/vnd.mermaid", nil))
	if len(path) != 1 || path[0]["media_type"] != "text/plain" {
		t.Fatal("readable source did not receive a copyable preview", path)
	}
}

func TestSemanticArtifactInspectionRequiresDecision(t *testing.T) {
	var schema M
	check(json.Unmarshal(generationSchema("ChatSemanticArtifactStep", M{"review_required": true}), &schema))
	for _, action := range []M{
		{"action": "continue", "reason": "Automatic corrections preserve all requirements"},
		{"action": "replan", "reason": "Text overlap remains", "steps": []M{{"kind": "llm", "goal": "Correct overlapping text"}}},
	} {
		if problem := workflowSchemaProblem(schema, action); problem != "" {
			t.Fatal(problem)
		}
	}
	if workflowSchemaProblem(schema, M{"action": "analysis", "text": "Maybe continue"}) == "" {
		t.Fatal("review accepted analysis without a decision")
	}
}

func TestSemanticArtifactNativeFilenameMedia(t *testing.T) {
	if got := semanticFilenameMedia("deck.pptx"); got != "application/vnd.openxmlformats-officedocument.presentationml.presentation" {
		t.Fatal(got)
	}
	if got := semanticFilenameMedia("diagram.drawio"); got != "application/vnd.jgraph.mxfile" {
		t.Fatal(got)
	}
}

func TestSemanticArtifactContentExcludesStorageOperations(t *testing.T) {
	schema := artifactContentSchema(M{"type": "object", "additionalProperties": false, "properties": M{"filename": M{"type": "string"}, "slides": M{"type": "array"}, "context_id": M{"type": "string"}, "context_revision": M{"type": "integer"}, "context_patch": M{"type": "array"}}, "anyOf": []M{{"required": []string{"filename", "slides"}}, {"required": []string{"context_id", "context_revision"}}}})
	if problem := workflowSchemaProblem(schema, M{"filename": "sample.pptx", "slides": []M{}}); problem != "" {
		t.Fatal(problem)
	}
	if workflowSchemaProblem(schema, M{"context_id": newID(), "context_revision": 1, "context_patch": []M{}}) == "" {
		t.Fatal("model can still write storage commands instead of document content")
	}
}

func TestSemanticArtifactInspectionPagination(t *testing.T) {
	first, next, problem := artifactInspectionPage(M{"items": []M{{"title": "One"}}, "next_offset": 1}, nil, 0)
	if problem != "" || next != 1 {
		t.Fatal(problem, next)
	}
	last, next, problem := artifactInspectionPage(M{"items": []M{{"title": "Two"}}, "next_offset": nil}, workflowRecords(first["items"]), 1)
	if problem != "" || next != 0 || len(workflowRecords(last["items"])) != 2 {
		t.Fatal(problem, last)
	}
	if _, _, problem := artifactInspectionPage(M{"items": []M{{"title": "One"}}, "next_offset": 1}, nil, 1); problem == "" {
		t.Fatal("non-progressing pagination accepted")
	}
}

func TestSemanticArtifactGenerationRepresentation(t *testing.T) {
	for _, hasValue := range []bool{false, true} {
		input := M{}
		if hasValue {
			input["value_schema"] = M{"type": "object", "required": []string{"filename", "slides"}, "properties": M{"filename": M{"type": "string"}, "slides": M{"type": "array"}}}
		}
		var schema M
		check(json.Unmarshal(generationSchema("ChatSemanticArtifactStep", input), &schema))
		text := M{"action": "write_text", "filename": "sample.pptx", "text": "{}"}
		value := M{"action": "write_value", "value": M{"filename": "sample.pptx", "slides": []M{}}}
		if (workflowSchemaProblem(schema, text) == "") == hasValue {
			t.Fatal("wrong text representation accepted", hasValue)
		}
		if (workflowSchemaProblem(schema, value) == "") != hasValue {
			t.Fatal("wrong value representation accepted", hasValue)
		}
	}
}

func TestSemanticArtifactRepairRetainsDiagnostics(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Исправь компоновку учебной презентации и покажи её.", false)
	value := M{"filename": "sample.pptx", "slides": []M{{"id": "one", "title": "Учебный слайд", "notes": "Исходный текст"}}}
	changed := false
	chatWorkflowModel(t, s, func(input M) any {
		if len(workflowRecords(input["changes"])) > 0 {
			return M{"faithful": true, "issues": []string{}, "permissions": []M{}}
		}
		if len(obj(input, "last_result")) == 0 {
			t.Error("repair lost inspection diagnostics")
		}
		title := "Учебный слайд"
		if changed {
			title = "Уточнённый учебный слайд"
		}
		return M{"action": "edit_value", "changes": []M{{"op": "replace", "path": "/slides/0/title", "value": title}}}
	})
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
		id := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,value) VALUES($1,$2,$3,$4)", id, turn["session_id"], "Учебный макет", workflowJSON(value))
		doc := q.artifactPublish(turn, "", 0, "Учебный макет", "application/json", nil, q.chatContextRecord(id, str(turn, "session_id"), false), nil, nil, nil)
		state := M{"protocol": "semantic-v1", "document": doc, "plan": M{"title": "Учебный макет"}, "generation_target": M{"input_schema": M{"type": "object", "properties": M{"filename": M{"type": "string"}, "slides": M{"type": "array"}}, "required": []string{"filename", "slides"}}}, "last_result": M{"ok": false, "errors": []M{{"message": "Synthetic layout error"}}}, "failure": M{"message": "Synthetic layout error"}}
		obj(state, "failure")["source_ref"] = pick(doc, "id", "revision")
		step := M{"kind": "llm", "goal": "Исправить сохранённый макет"}
		if problem := q.artifactSemanticLLM(turn, state, step); problem == "" {
			t.Fatal("unchanged repair was accepted")
		}
		if num(obj(state, "document"), "revision") != num(doc, "revision") {
			t.Fatal("identical content created a new revision")
		}
		changed = true
		if problem := q.artifactSemanticLLM(turn, state, step); problem != "" {
			t.Fatal(problem)
		}
		if num(obj(state, "document"), "revision") <= num(doc, "revision") {
			t.Fatal("changed content was not persisted")
		}
		if len(obj(state, "last_result")) == 0 || len(obj(state, "failure")) == 0 {
			t.Fatal("write cleared diagnostics before validation")
		}
		if problem := q.artifactSemanticLLM(turn, state, step); problem != "" {
			t.Fatal("duplicate write prevented inspection of the changed revision", problem)
		}
	})
}

func TestSemanticArtifactContentEditsRequireLoadedValue(t *testing.T) {
	edit := M{"action": "edit_value", "changes": []M{{"op": "replace", "path": "/slides/0/title", "value": "Новый заголовок"}}}
	for _, editable := range []bool{false, true} {
		var schema M
		check(json.Unmarshal(generationSchema("ChatSemanticArtifactStep", M{"editable_value": editable, "value_schema": M{"type": "object"}}), &schema))
		if (workflowSchemaProblem(schema, edit) == "") != editable {
			t.Fatal("content edit was not restricted to a loaded value", editable)
		}
		if editable && workflowSchemaProblem(schema, M{"action": "write_value", "value": M{}}) == "" {
			t.Fatal("edit step can overwrite the complete source instead of applying content changes")
		}
	}
}

func TestSemanticArtifactPendingEditCannotShowOldVersion(t *testing.T) {
	s := testServer(t)
	turn := chatContextFixture(t, s, "", "Переименуй систему в созданной диаграмме и покажи результат.", false)
	for _, phase := range []string{"execute", "finish"} {
		artifactTestJob(t, s, func(q *request) {
			q.workflowRun = M{"object_type": "chat", "object_id": turn["id"]}
			state := M{"protocol": "semantic-v1", "phase": phase, "semantic_edit_pending": true, "shown": true,
				"document": M{"id": newID(), "revision": 1, "file_id": newID(), "media_type": "image/png"},
				"plan":     M{"final_media_type": "image/png", "steps": []M{{"kind": "tool", "goal": "Показать результат"}}}}
			env := M{"original": turn, "context": M{"artifact_pipeline": state}}
			status, _ := q.workflowChatArtifact(workflowNode{ID: "artifact"}, env, M{"id": newID()}, M{})
			if status != "WAITING_TIME" || state["phase"] != "plan" || !boolean(state, "semantic_edit_pending") || len(obj(state, "child")) > 0 {
				t.Fatal("unsaved edit advanced to stale delivery", phase, state)
			}
			if num(q.one("SELECT count(*) n FROM chat_previews WHERE request_id=$1", turn["id"]), "n") != 0 {
				t.Fatal("old version was shown before saving the edit")
			}
		})
	}
}

func TestSemanticArtifactSearchFitsUTF8Limit(t *testing.T) {
	value := strings.Repeat("Презентация 🎨 ", 300)
	got := artifactGoalExcerpt(value, 1000)
	if len(got) > 1000 || got != strings.ToValidUTF8(got, "") || !strings.HasPrefix(value, got) {
		t.Fatal("invalid bounded query")
	}
}

func TestSemanticArtifactNotesRepairPreservesAcceptedLayout(t *testing.T) {
	step := M{"kind": "llm", "goal": "Добавить фирменный логотип на оба слайда"}
	inputForBranding := M{"editable_value": true, "step": step, "plan": M{"goal": "obsolete geometry"}, "analyses": []M{{"text": "old calculations"}}}
	if artifactSemanticCorrectionInput(inputForBranding) || hash(obj(inputForBranding, "step")) != hash(step) || inputForBranding["plan"] != nil || inputForBranding["analyses"] != nil {
		t.Fatal("repair lost its current semantic goal", inputForBranding)
	}
	before := M{"theme": M{"font": "Synthetic Sans"}, "slides": []M{{"id": "cover", "notes": "Original note", "blocks": []M{{"type": "text", "text": "Title", "w": 10}}}}}
	after := workflowClone(before)
	slides := workflowRecords(after["slides"])
	slides[0]["notes"] = "Original note\nMissing source line"
	after["slides"] = slides
	if problem := artifactSemanticNotesRepairProblem(before, after); problem != "" {
		t.Fatal(problem)
	}
	input := M{"editable_value": true, "plan": M{"goal": "obsolete geometry"}, "skills": []M{{"id": "brand"}}, "last_result": M{"geometry": "accepted"}, "source": M{"value": before}, "content_corrections": M{"missing_source_lines": []string{"Missing source line"}}}
	if !artifactSemanticCorrectionInput(input) || input["plan"] != nil || input["skills"] != nil || input["last_result"] != nil || len(obj(input, "source")) == 0 {
		t.Fatal("notes repair retained unrelated layout instructions", input)
	}
	changed := workflowClone(after)
	changedSlides := workflowRecords(changed["slides"])
	blocks := workflowRecords(changedSlides[0]["blocks"])
	blocks[0]["w"] = 11
	changedSlides[0]["blocks"] = blocks
	changed["slides"] = changedSlides
	if artifactSemanticNotesRepairProblem(before, changed) == "" {
		t.Fatal("notes restoration changed geometry")
	}
	slides[0]["notes"] = "Missing source line"
	after["slides"] = slides
	if artifactSemanticNotesRepairProblem(before, after) == "" {
		t.Fatal("notes restoration lost prior content")
	}
}
