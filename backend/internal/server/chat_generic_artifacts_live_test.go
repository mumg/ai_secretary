//go:build live_llm

package server

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLiveChatRasterIsFinalArtifact(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	j := &presentationJourney{t: t, s: s, session: str(session, "id"), directory: root}
	snapshot, failures := j.turn(presentationGoal{code: "Raster-only", intent: "request", show: []int{1}}, M{
		"message": "Используй $mts-presentation. Сделай одну готовую PNG-страницу в стиле MWS: заголовок «Учебный пилот», три показателя — 12 этапов, 24 проверки и 45 ячеек. Это окончательный результат: нужна только PNG-картинка, без PowerPoint и без отдельной сборки другого файла.",
		"intent":  "request", "target_slides": []int{1},
	})
	presentationWrite(filepath.Join(root, "raster-only-result.json"), snapshot)
	if len(failures) > 0 || len(workflowRecords(snapshot["pages"])) != 1 || len(workflowRecords(snapshot["files"])) != 0 {
		t.Fatal("Image request was forced into separate presentation assembly", failures)
	}
	theme := obj(obj(obj(snapshot, "context"), "value"), "theme")
	// One-shot images may be rendered directly. Check the parameters actually
	// executed rather than requiring an unrelated saved working object.
	for _, tool := range workflowRecords(snapshot["tools"]) {
		op := obj(tool, "operation")
		if op["preview_action"] == "render" && tool["state"] == "COMPLETED" {
			theme = obj(obj(op, "parameters"), "theme")
		}
	}
	if num(theme, "min_font_size") != 18 || theme["image_fit"] != "contain" {
		t.Fatal("The method omitted its provider-side layout policy", theme)
	}
}

func TestLiveChatDiagramSourceSurvivesContinuation(t *testing.T) {
	for _, provider := range []string{"plantuml", "mermaid"} {
		t.Run(provider, func(t *testing.T) {
			s := livePreviewServer(t)
			installArtifactTestPlugin(t, s, provider)
			root := filepath.Join(os.Getenv("LIVE_LLM_ARTIFACT_DIR"), provider)
			check(os.MkdirAll(root, 0700))
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			j := &presentationJourney{t: t, s: s, session: str(session, "id"), directory: root}
			source := "@startuml\nparticipant Client\nparticipant Service\nClient -> Service : Учебный запрос\nService --> Client : Ответ\n@enduml"
			if provider == "mermaid" {
				source = "flowchart LR\nA[Учебный запрос] --> B[Проверка] --> C[Ответ]"
			}
			first := livePreviewTurn(t, s, j.session, "Сохрани этот исходник "+provider+" в рабочем контексте только текущего чата для последующих правок и покажи его как PNG через соответствующий плагин. Окончательный результат — картинка; PowerPoint не нужен. Исходник сохрани точно:\n\n"+source)
			initial := j.snapshot(str(first, "id"))
			presentationWrite(filepath.Join(root, "initial.json"), initial)
			if len(workflowRecords(initial["pages"])) != 1 || len(workflowRecords(initial["files"])) != 0 {
				t.Fatal("Diagram was not delivered as the requested final image")
			}
			var saved M
			policyJob(t, s, func(q *request) {
				rows := q.rows("SELECT id,revision,value FROM chat_context_items WHERE session_id=$1 AND jsonb_path_exists(value,'$.** ? (@ == $source)'::jsonpath,jsonb_build_object('source',$2::text)) ORDER BY updated_at DESC", j.session, source)
				if len(rows) != 1 {
					t.Fatal("Exact editable diagram source was not retained", len(rows))
				}
				saved = rows[0]
			})
			second := livePreviewTurn(t, s, j.session, "В сохранённой схеме замени только надпись «Ответ» на «Готово» и покажи обновлённую PNG. Остальное сохрани. PowerPoint не нужен.")
			j.history = append(j.history, M{"answer": first["answer"]})
			updated := j.snapshot(str(second, "id"))
			presentationWrite(filepath.Join(root, "updated.json"), updated)
			if len(workflowRecords(updated["pages"])) != 1 || len(workflowRecords(updated["files"])) != 0 {
				t.Fatal("Diagram continuation did not deliver the updated image")
			}
			policyJob(t, s, func(q *request) {
				current := q.one("SELECT revision,value FROM chat_context_items WHERE id=$1", saved["id"])
				expected := strings.ReplaceAll(string(workflowJSON(saved["value"])), string(workflowJSON(source)), string(workflowJSON(strings.ReplaceAll(source, "Ответ", "Готово"))))
				if num(current, "revision") <= num(saved, "revision") || string(workflowJSON(current["value"])) != expected {
					t.Fatal("Continuation did not preserve and edit the same source", current)
				}
			})
		})
	}
}

func TestLiveChatRecoversFromProviderInputDiagnostic(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	check(os.MkdirAll(root, 0700))
	previous := chatContextFixture(t, s, "", "Сохрани учебный макет для дальнейшего показа.", false)
	fonts := []M{}
	policyJob(t, s, func(q *request) {
		for _, row := range q.rows("SELECT id FROM skill_files WHERE path IN ('assets/fonts/MTSSans-Regular.ttf','assets/fonts/MTSSans-Bold.ttf') ORDER BY path") {
			fonts = append(fonts, M{"file_id": row["id"]})
		}
	})
	text := "Технологии: Kubernetes, Kafka, PostgreSQL, API Gateway, LLM, RAG"
	spec := M{"theme": M{"font": "MTS Sans", "min_font_size": 18, "fonts": fonts}, "slides": []M{{"id": "title", "title": "Учебная архитектура", "blocks": []M{{"type": "text", "text": "Учебная архитектура", "x": .6, "y": .5, "w": 11, "h": 1, "font_size": 30}, {"type": "text", "text": text, "x": .6, "y": 2, "w": 6.3, "h": .6, "font_size": 18}}}}}
	saved := contextSave(t, s, previous, M{"title": "Учебный макет", "value": spec})
	policySQL(t, s, "UPDATE chat_requests SET status='COMPLETED',answer='Учебный макет сохранён.' WHERE id=$1", previous["id"])
	j := &presentationJourney{t: t, s: s, session: str(previous, "session_id"), directory: root}
	result, failures := j.turn(presentationGoal{code: "Provider-fit-recovery", intent: "edit", show: []int{1}}, M{"message": "Покажи титульную страницу сохранённого учебного макета как PNG. При необходимости исправь вёрстку, сохрани весь текст и размер шрифта не менее 18 pt. PowerPoint не нужен.", "intent": "edit", "target_slides": []int{1}})
	presentationWrite(filepath.Join(root, "provider-fit-result.json"), result)
	if len(failures) != 0 {
		t.Fatal("Provider diagnostic did not lead to a completed image", failures)
	}
	current := obj(result, "context")
	value := obj(current, "value")
	if current["id"] != saved["id"] || num(obj(value, "theme"), "min_font_size") != 18 {
		t.Fatal("Recovery discarded the working object or its font constraint")
	}
	texts := []string{}
	for _, page := range workflowRecords(value["slides"]) {
		for _, block := range workflowRecords(page["blocks"]) {
			if block["type"] == "text" || block["type"] == "bullets" {
				texts = append(texts, str(block, "text"))
				texts = append(texts, stringsArray(block["items"])...)
				if block["font_size"] != nil && num(block, "font_size") < 18 {
					t.Fatal("Recovery reduced a requested font below its floor", block)
				}
			}
		}
	}
	if !strings.Contains(strings.Join(strings.Fields(strings.Join(texts, "\n")), " "), text) {
		t.Fatal("Recovery lost the exact technology line", texts)
	}
	for _, operation := range workflowRecords(result["tools"]) {
		if operation["state"] == "FAILED" && strings.HasSuffix(str(operation, "tool_id"), ":preview_presentation") && !strings.Contains(str(operation, "error"), "Invalid tool input: /slides/") {
			t.Fatal("Actual renderer validation remained generic", operation["error"])
		}
	}
}

func TestLiveChatReadsPreviousPreviewSource(t *testing.T) {
	s := liveConnectionServer(t)
	raw := rewritePluginManifest(t, syntheticToolsPackage(t, "1.0.0", false), func(m M) {
		m["file_transport"], m["permissions"] = "binary", []string{pluginWorkflowExecute}
		m["tools"] = []pluginTool{{ID: "render", Name: "Учебная схема", Instructions: "Render source", Version: 1, InputSchema: toolObject(M{"source": M{"type": "string"}}, "source"), OutputSchema: M{"type": "object"}, SideEffects: true, Idempotent: true, PreviewFormat: "pages"}}
	})
	plugin := uploadSourcePluginPackage(t, s, raw, 201)
	first := chatContextFixture(t, s, "", "Покажи произвольную учебную архитектуру", false)
	source := "flowchart LR\n    A[Учебный шлюз " + newID() + "] --> B[Сервис проверки]\n    B --> C[(Хранилище)]"
	previewRun(t, s, first, str(plugin, "id")+":render", M{"source": source})
	step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{}, "preview_output": M{"format": "pages", "pages": []M{{"key": "diagram", "position": 0, "title": "Учебная архитектура", "media_type": "image/png", "data_base64": base64.StdEncoding.EncodeToString(previewPNG("Synthetic"))}}}}, 200)
	policySQL(t, s, "UPDATE chat_requests SET status='COMPLETED',answer=$2 WHERE id=$1", first["id"], "Учебная диаграмма показана.\n```mermaid\nflowchart LR\nWRONG[Пример] --> OTHER[Новый сервис]\n```")
	result := livePreviewTurn(t, s, str(first, "session_id"), "Покажи код диаграммы")
	if !strings.Contains(str(result, "answer"), source) {
		t.Fatal("Model reconstructed the diagram instead of reading its exact source", result["answer"])
	}
}
