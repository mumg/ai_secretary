//go:build live_llm

package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveChatSIMCompetencies(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	fixtures := []struct{ title, content string }{
		{"Учебный каталог: Продажа SIM-карт", "Процесс «Продажа SIM-карт» учебного оператора использует три бизнес-компетенции: DEMO-CAP-101 — Подбор предложения; DEMO-CAP-102 — Оформление договора; DEMO-CAP-103 — Активация подключения. Это компетенции организации, не квалификация сотрудников. Других компетенций для этого процесса в учебном каталоге не указано."},
		{"DEMO-CAP-101 — Подбор предложения", "Бизнес-компетенция DEMO-CAP-101 «Подбор предложения»: определение потребности клиента и выбор тарифного предложения. Применяется в процессе «Продажа SIM-карт»."},
		{"DEMO-CAP-102 — Оформление договора", "Бизнес-компетенция DEMO-CAP-102 «Оформление договора»: идентификация клиента и оформление подключения по выбранному предложению. Применяется в процессе «Продажа SIM-карт»."},
		{"DEMO-CAP-103 — Активация подключения", "Бизнес-компетенция DEMO-CAP-103 «Активация подключения»: активация SIM-карты и проверка доступности услуги. Применяется в процессе «Продажа SIM-карт»."},
		{"DEMO-CAP-999 — Ремонт оборудования", "Бизнес-компетенция DEMO-CAP-999 «Ремонт оборудования» относится к обслуживанию базовых станций. Не входит в процесс «Продажа SIM-карт»."},
	}
	for _, f := range fixtures {
		memoryFixture(t, s, f.title, f.content, "ACTIVE", nil, nil)
	}
	for attempt := 1; attempt <= 3; attempt++ {
		t.Run(fmt.Sprint(attempt), func(t *testing.T) {
			row := journeyTurnWithin(t, s, journeySession(t, s), "Найди компетенции для «Продажа сим карт». Покажи таблицу с названием компетенции, её назначением и источником.", 12*time.Minute)
			journeyFacts(t, row, "DEMO-CAP-101", "DEMO-CAP-102", "DEMO-CAP-103")
			answer := str(row, "answer")
			if !strings.Contains(answer, "|") || len(workflowRecords(row["references"])) == 0 {
				t.Error("competencies were not delivered as a sourced table")
			}
			if strings.Contains(answer, "DEMO-CAP-999") && !strings.Contains(strings.ToLower(answer), "не входит") && !strings.Contains(strings.ToLower(answer), "не относ") {
				t.Error("unrelated competency included without an exclusion")
			}
			artifactTestJob(t, s, func(q *request) {
				if num(q.one("SELECT count(*) n FROM memory_entries"), "n") != float64(len(fixtures)) {
					t.Error("read-only search changed the knowledge base")
				}
				journeyArtifact(t, "sim-competencies-"+fmt.Sprint(attempt), M{"request": row, "activity": q.rows("SELECT kind,title,details FROM chat_activity WHERE request_id=$1 ORDER BY id", row["id"])})
			})
		})
	}
}

func TestLiveSemanticArtifactJourneys(t *testing.T) {
	for attempt := 1; attempt <= 3; attempt++ {
		t.Run(fmt.Sprint(attempt), func(t *testing.T) {
			directory := filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), fmt.Sprintf("attempt-%d", attempt))
			check(os.MkdirAll(directory, 0700))
			t.Setenv("LIVE_LLM_ARTIFACT_DIR", directory)
			TestLiveArtifactApplicationJourneys(t)
		})
	}
}

func TestLiveSemanticSourceSelection(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	first := chatContextFixture(t, s, "", "Создай учебную C4-диаграмму магазина.", false)
	var source M
	artifactTestJob(t, s, func(q *request) {
		q.workflowRun = M{"object_type": "chat", "object_id": first["id"]}
		file := q.saveToolFileMedia(M{}, M{"filename": "shop.drawio", "destination": "temporary"}, []byte("<mxfile><diagram name=\"Учебный магазин\"/></mxfile>"), nil, true, "application/vnd.jgraph.mxfile")
		source = q.artifactPublish(first, "", 0, "C4 Context — учебный интернет-магазин", "application/vnd.jgraph.mxfile", file, nil, nil, nil, nil)
	})
	for _, test := range []struct {
		name, query string
		edit        bool
	}{
		{"edit", "В созданной диаграмме измени только название магазина на «Учебный интернет-магазин».", true},
		{"new", artifactPresentationQuery, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			turn := chatContextFixture(t, s, str(first, "session_id"), test.query, false)
			state := M{}
			artifactTestJob(t, s, func(q *request) {
				if problem := q.artifactSemanticResolveSource(turn, state); problem != "" {
					t.Fatal(problem)
				}
				if test.edit {
					if obj(state, "document")["id"] != source["id"] || !boolean(state, "semantic_edit_pending") {
						t.Fatal("follow-up did not retain its source and pending edit")
					}
				} else if len(obj(state, "document")) > 0 || len(workflowRecords(state["skills"])) > 0 {
					t.Fatal("independent presentation reused the previous diagram")
				}
				journeyArtifact(t, "source-selection-"+test.name, state)
			})
		})
	}
}

// Replay a synthetic captured inspection boundary without regenerating its deck.
func TestLiveSemanticInspectionReplay(t *testing.T) {
	path := os.Getenv("SEMANTIC_REVIEW_REQUEST")
	if path == "" {
		t.Skip("SEMANTIC_REVIEW_REQUEST is required")
	}
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	var wire M
	check(json.Unmarshal(must(os.ReadFile(path)), &wire))
	var input M
	for _, message := range workflowRecords(wire["messages"]) {
		if message["role"] == "user" {
			check(json.Unmarshal([]byte(str(message, "content")), &input))
		}
	}
	input["review_required"] = true
	artifactSemanticReviewInput(input)
	delete(input, "value_schema")
	delete(input, "content_instructions")
	delete(obj(input, "last_result"), "presentation")
	artifactTestJob(t, s, func(q *request) {
		result, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ChatSemanticArtifactStep", Prompt: artifactSemanticReviewPrompt, Input: input, Reasoning: true})
		if err != nil {
			t.Fatal(err)
		}
		journeyArtifact(t, "inspection-replay", result)
		if result["action"] != "replan" {
			t.Fatal("overlapping text and missing mandatory brand assets must be corrected", result)
		}
		steps := workflowRecords(result["steps"])
		if len(steps) < 3 || steps[0]["kind"] != "llm" {
			t.Fatal("correction/reinspection/review sequence missing", result)
		}
		inspects := false
		for _, step := range steps {
			if step["kind"] == "tool" {
				action := artifactSemanticAction(str(step, "goal"))
				if action == "edit" || strings.Contains(strings.ToLower(str(step, "goal")), "json patch") {
					t.Fatal("model delegated its edit to a nonexistent patch tool", result)
				}
				inspects = inspects || action == "inspect"
			}
		}
		if !inspects {
			t.Fatal("replan must use a real inspection tool before LLM assessment", result)
		}
	})
}

func TestLiveSemanticStepReplay(t *testing.T) {
	path := os.Getenv("SEMANTIC_STEP_REQUEST")
	if path == "" {
		t.Skip("SEMANTIC_STEP_REQUEST is required")
	}
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	var wire, input M
	check(json.Unmarshal(must(os.ReadFile(path)), &wire))
	for _, message := range workflowRecords(wire["messages"]) {
		if message["role"] == "user" {
			check(json.Unmarshal([]byte(str(message, "content")), &input))
		}
	}
	artifactTestJob(t, s, func(q *request) {
		result, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ChatSemanticArtifactStep", Prompt: artifactSemanticStepPrompt, Input: input, Reasoning: false})
		if err != nil {
			t.Fatal(err)
		}
		journeyArtifact(t, "semantic-step-replay", result)
		if result["action"] != "analysis" || len([]rune(str(result, "text"))) > 1500 {
			t.Fatal("expected bounded analysis of the already loaded resources", result)
		}
	})
}

func TestLiveSemanticContentReviewReplay(t *testing.T) {
	path := os.Getenv("SEMANTIC_CONTENT_REQUEST")
	if path == "" {
		t.Skip("SEMANTIC_CONTENT_REQUEST is required")
	}
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	var wire, input M
	check(json.Unmarshal(must(os.ReadFile(path)), &wire))
	for _, message := range workflowRecords(wire["messages"]) {
		if message["role"] == "user" {
			check(json.Unmarshal([]byte(str(message, "content")), &input))
		}
	}
	input["source_lines"] = artifactContentSourceLines(str(input, "user_request"))
	input["value"] = artifactContentReviewValue(obj(input, "value"))
	prompt := strings.ReplaceAll(artifactContentReviewPrompt, "permissions всегда пустой массив.", "") + artifactContentCoveragePrompt
	reasoning := os.Getenv("SEMANTIC_CONTENT_REASONING") != "false"
	artifactTestJob(t, s, func(q *request) {
		result, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ArtifactContentReview", Prompt: prompt, Input: input, Reasoning: reasoning})
		if err != nil {
			t.Fatal(err)
		}
		journeyArtifact(t, "semantic-content-review-replay", result)
		problem := artifactContentCoverageProblem(workflowRecords(input["source_lines"]), obj(input, "value"), result)
		if result["faithful"] != false || !strings.Contains(problem, "От монолитных систем") {
			t.Fatal("missing source subtitle was approved", result)
		}
		// Positive diagnostic control: only the omitted source sentence is
		// restored; this is not counted as an autonomous repair journey.
		complete := workflowClone(input)
		slides := workflowRecords(obj(complete, "value")["slides"])
		first := slides[0]
		first["notes"] = "От монолитных систем к микросервисам и искусственному интеллекту.\n" + str(first, "notes")
		obj(complete, "value")["slides"] = slides
		if controlPath := os.Getenv("SEMANTIC_CONTENT_COMPLETE_VALUE"); controlPath != "" {
			var control M
			check(json.Unmarshal(must(os.ReadFile(controlPath)), &control))
			complete["value"] = control["value"]
		}
		accepted, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ArtifactContentReview", Prompt: prompt, Input: complete, Reasoning: reasoning})
		if err != nil {
			t.Fatal(err)
		}
		journeyArtifact(t, "semantic-content-review-positive-control", accepted)
		if accepted["faithful"] != true || len(stringsArray(accepted["issues"])) != 0 {
			t.Fatal("complete content rejected because of structural request labels", accepted)
		}
		if problem := artifactContentCoverageProblem(workflowRecords(complete["source_lines"]), obj(complete, "value"), accepted); problem != "" {
			t.Fatal(problem, accepted)
		}
	})
}

// A complete notes transcript must not conceal lost visible slide content.
func TestLiveSemanticVisibleContentReviewReplay(t *testing.T) {
	path := os.Getenv("SEMANTIC_VISIBLE_CONTENT_VALUE")
	if path == "" {
		t.Skip("SEMANTIC_VISIBLE_CONTENT_VALUE is required")
	}
	var captured M
	check(json.Unmarshal(must(os.ReadFile(path)), &captured))
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	for _, restored := range []bool{false, true} {
		t.Run(fmt.Sprint(restored), func(t *testing.T) {
			value := workflowClone(obj(captured, "value"))
			if restored {
				slides := workflowRecords(value["slides"])
				blocks := workflowRecords(slides[1]["blocks"])
				fixed := 0
				for _, block := range blocks {
					items := stringsArray(block["items"])
					if block["type"] != "bullets" || len(items) == 0 {
						continue
					}
					if strings.Contains(items[0], "Монолитные") {
						block["items"] = append(items, "Интеграции между приложениями становятся сложнее.")
						fixed++
					} else if strings.Contains(items[0], "Среднее время") {
						block["items"] = append(items, "Покрытие мониторингом — 68%.")
						fixed++
					}
				}
				if fixed != 2 {
					t.Fatal("positive diagnostic control did not restore both visible omissions")
				}
				slides[1]["blocks"], value["slides"] = blocks, slides
			}
			artifactTestJob(t, s, func(q *request) {
				lines := artifactContentSourceLines(artifactPresentationQuery)
				input := M{"user_request": artifactPresentationQuery, "source_lines": lines, "value": artifactContentReviewValue(value)}
				prompt := strings.ReplaceAll(artifactContentReviewPrompt, "permissions всегда пустой массив.", "") + artifactContentCoveragePrompt
				answer, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ArtifactContentReview", Prompt: prompt, Input: input, Reasoning: true})
				if err != nil {
					t.Fatal(err)
				}
				journeyArtifact(t, "visible-content-review-"+fmt.Sprint(restored), answer)
				if boolean(answer, "faithful") != restored {
					t.Fatal("review did not distinguish visible omissions from complete slides", answer)
				}
				if restored {
					if problem := artifactContentCoverageProblem(lines, value, answer); problem != "" {
						t.Fatal(problem)
					}
				} else if len(stringsArray(answer["issues"])) == 0 {
					t.Fatal("missing visible content has no diagnosis")
				}
			})
		})
	}
}

func TestLiveSemanticCorrectionReplay(t *testing.T) {
	path := os.Getenv("SEMANTIC_CORRECTION_REQUEST")
	if path == "" {
		t.Skip("SEMANTIC_CORRECTION_REQUEST is required")
	}
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	var wire, input M
	check(json.Unmarshal(must(os.ReadFile(path)), &wire))
	for _, message := range workflowRecords(wire["messages"]) {
		if message["role"] == "user" {
			check(json.Unmarshal([]byte(str(message, "content")), &input))
		}
	}
	delete(input, "analyses") // Failed reasoning is historical, not a constraint.
	if goal := os.Getenv("SEMANTIC_CORRECTION_GOAL"); goal != "" {
		input["step"] = M{"kind": "llm", "goal": goal}
	}
	artifactSemanticEditInput(input)
	missingLine := os.Getenv("SEMANTIC_MISSING_SOURCE_LINE")
	if missingLine != "" {
		input["content_corrections"] = M{"missing_source_lines": []string{missingLine}}
	}
	artifactTestJob(t, s, func(q *request) {
		notesRepair := artifactSemanticCorrectionInput(input)
		prompt := artifactSemanticStepPrompt + artifactSemanticCorrectionPrompt
		if notesRepair {
			prompt = artifactSemanticNotesPrompt
		}
		result, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ChatSemanticArtifactStep", Prompt: prompt, Input: input, Reasoning: !notesRepair && os.Getenv("SEMANTIC_CORRECTION_REASONING") == "true"})
		if err != nil {
			t.Fatal(err)
		}
		journeyArtifact(t, "semantic-correction-replay", result)
		if result["action"] != "edit_value" {
			t.Fatal("correction must save its result", result)
		}
		before := obj(obj(input, "source"), "value")
		changes, problem := artifactSemanticContentChanges(before, result["changes"])
		if problem != "" {
			t.Fatal(problem)
		}
		after := chatContextPatchedValue(before, changes)
		if notesRepair {
			if problem := artifactSemanticNotesRepairProblem(before, after); problem != "" {
				t.Fatal(problem, result)
			}
		}
		if hash(before) == hash(after) {
			t.Fatal("correction repeated the failed value")
		}
		if os.Getenv("SEMANTIC_REQUIRE_BRAND_LOGO") == "true" {
			for _, slide := range workflowRecords(after["slides"]) {
				found := false
				for _, block := range workflowRecords(slide["blocks"]) {
					found = found || block["type"] == "image" && block["file_id"] == "brand.mws-logo"
				}
				if !found {
					t.Fatal("branding step did not add the requested logo", slide["id"])
				}
			}
			return // This replay checks branding; the following tool checks layout.
		}
		if missingLine != "" {
			found := false
			for _, slide := range workflowRecords(after["slides"]) {
				found = found || strings.Contains(str(slide, "notes"), missingLine)
			}
			if !found {
				t.Fatal("correction did not save the missing source line", result)
			}
			for i, slide := range workflowRecords(before["slides"]) {
				updated := workflowRecords(after["slides"])[i]
				for _, line := range strings.Split(str(slide, "notes"), "\n") {
					if !strings.Contains(str(updated, "notes"), line) {
						t.Fatal("correction lost an existing note line", line, result)
					}
				}
			}
		}
		// This replay checks the captured overflow, not overall slide acceptance.
		for _, slide := range workflowRecords(after["slides"]) {
			for _, block := range workflowRecords(slide["blocks"]) {
				if num(block, "y")+num(block, "h") > 7.501 || num(block, "x")+num(block, "w") > 13.334 {
					t.Fatal("correction retained canvas overflow", block)
				}
			}
		}
	})
}

// The assembled file must be compared with the accepted source, not subjected
// to a new editorial interpretation. The negative control corrupts only output.
func TestLiveSemanticAssemblyReviewReplay(t *testing.T) {
	path := os.Getenv("SEMANTIC_REVIEW_REQUEST")
	if path == "" {
		t.Skip("SEMANTIC_REVIEW_REQUEST is required")
	}
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	var wire, input M
	check(json.Unmarshal(must(os.ReadFile(path)), &wire))
	for _, message := range workflowRecords(wire["messages"]) {
		if message["role"] == "user" {
			check(json.Unmarshal([]byte(str(message, "content")), &input))
		}
	}
	if len(obj(input, "expected_source")) > 0 {
		input = M{"source": M{"value": input["expected_source"]}, "last_result": input["actual_output"]}
	}
	if len(workflowRecords(obj(obj(input, "source"), "value")["slides"])) == 0 || len(workflowRecords(obj(input, "last_result")["items"])) == 0 {
		t.Fatal("captured comparison has no source slides or read-back items")
	}
	artifactSemanticReviewInput(input)
	for _, corrupt := range []bool{false, true} {
		t.Run(fmt.Sprint(corrupt), func(t *testing.T) {
			candidate := workflowClone(input)
			if corrupt {
				serialized := string(workflowJSON(candidate["last_result"]))
				changed := strings.ReplaceAll(serialized, "14 дней", "140 дней")
				if changed == serialized {
					t.Fatal("negative control did not change the output")
				}
				var result M
				check(json.Unmarshal([]byte(changed), &result))
				candidate["last_result"] = result
			}
			artifactTestJob(t, s, func(q *request) {
				answer, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ArtifactAssemblyReview", Prompt: artifactAssemblyReviewPrompt, Input: artifactAssemblyTextInput(obj(obj(candidate, "source"), "value"), obj(candidate, "last_result")), Reasoning: true})
				if err != nil {
					t.Fatal(err)
				}
				journeyArtifact(t, "assembly-review-"+fmt.Sprint(corrupt), answer)
				if boolean(answer, "faithful") == corrupt {
					t.Fatal("assembly review did not distinguish serialization loss from editorial preference", answer)
				}
				issues := workflowRecords(answer["issues"])
				if !corrupt && len(issues) > 0 {
					t.Fatal("faithful output had issues", answer)
				}
				if corrupt {
					found := false
					for _, issue := range issues {
						found = found || strings.Contains(str(issue, "expected"), "14 дней") && strings.Contains(str(issue, "actual"), "140 дней")
					}
					if !found {
						t.Fatal("review reversed the trusted source and corrupted output", answer)
					}
				}
			})
		})
	}
}
