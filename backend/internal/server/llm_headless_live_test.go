//go:build live_llm

package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// This is a connected-model regression, not a mock provider: the production
// reviewer must distinguish a created file from a genuinely displayed preview.
func TestLiveHeadlessVerificationEvidence(t *testing.T) {
	for _, shown := range []bool{false, true} {
		name := "created_without_preview"
		if shown {
			name = "confirmed_preview"
		}
		t.Run(name, func(t *testing.T) {
			s := liveConnectionServer(t)
			liveLLMWireTrace(t, s)
			// Even a connection override cannot enable thinking for internal reviews.
			policySQL(t, s, `UPDATE llm_connections SET settings=settings || '{"thinking":1}'::jsonb`)
			policyJob(t, s, func(q *request) {
				achievements := chatBatchAchievements([]string{"Учебная диаграмма показана пользователю предпросмотром draw.io"})
				observations := []M{{"tool_id": "drawio:create_drawio", "status": "COMPLETED", "result": M{"file_id": "ref_demo_source", "filename": "demo-context.drawio"}}}
				previews := []M{}
				if shown {
					observations = append(observations, M{"tool_id": "drawio:preview_drawio", "status": "COMPLETED", "result": M{"preview_id": "ref_demo_preview", "pages": []M{{"file_id": "ref_demo_png", "position": 0}}}})
					previews = append(previews, M{"id": "ref_demo_preview", "source_file_id": "ref_demo_source", "pages": []M{{"image_file_id": "ref_demo_png", "position": 0}}})
				}
				input := M{"batch_achievement_review": true, "achievements_to_verify": achievements, "user_request": "Покажи учебную диаграмму draw.io", "execution_step": M{"id": "preview", "expected_result": "Диаграмма показана предпросмотром"}, "observations": observations, "current_previews": previews}
				result, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_final", Schema: "ChatBatchAchievementReview", Prompt: chatBatchVerificationPrompt, Reasoning: true, Input: input})
				if err != nil {
					t.Fatal(err)
				}
				checks, verified := chatBatchAchievementResults(achievements, result)
				journeyArtifact(t, "review-"+name, M{"input": input, "output": result, "verified": verified})
				if len(checks) != 1 || verified != shown {
					t.Fatalf("preview evidence mismatch (shown=%v): %v", shown, result)
				}
				if !shown && str(checks[0], "status") == "met" {
					t.Fatal("creation was mistaken for display")
				}
			})
			// Inspect the actual request sent to the real provider, not just policy.
			if dir := os.Getenv("LIVE_LLM_TRACE_DIR"); dir != "" {
				path := filepath.Join(dir, "TestLiveHeadlessVerificationEvidence_"+name, "001-request.json")
				var request M
				check(json.Unmarshal(must(os.ReadFile(path)), &request))
				if value, exists := obj(request, "chat_template_kwargs")["enable_thinking"]; !exists || value != false {
					t.Fatalf("review thinking was not disabled on the wire: %v", request["chat_template_kwargs"])
				}
			}
		})
	}
}

func TestLiveHeadlessChat(t *testing.T) {
	s := liveConnectionServer(t)
	liveLLMWireTrace(t, s)
	row := journeyTurn(t, s, journeySession(t, s), "Учебная проверка: в первой коробке 17 деталей, во второй — 26. Сколько деталей всего? Ответь одним предложением по-русски. Не сохраняй задачи и не обращайся к внешним источникам.")
	journeyFacts(t, row, "43")
}

// Explicit opt-in suite: this exercises actual planning, plugin execution and
// rasterization. A model's claim of success cannot substitute for stored files.
func TestLiveHeadlessDrawioPreview(t *testing.T) {
	if os.Getenv("SECRETARY_EDITOR_RUNTIME") == "" {
		t.Fatal("drawio live regression requires SECRETARY_EDITOR_RUNTIME")
	}
	s := livePackageServer(t, "drawio")
	liveLLMWireTrace(t, s)
	session := journeySession(t, s)
	journeyTurn(t, s, session, "Создай и покажи предпросмотр простой учебной диаграммы C4 Context в draw.io: система «Учебный магазин», покупатель и платёжный шлюз. Связи: покупатель оформляет заказ в магазине; магазин запрашивает оплату у шлюза. Достаточно этих трёх элементов, без обращения к источникам.")
	assertHeadlessDrawioPreview(t, s, session)
}

func assertHeadlessDrawioPreview(t *testing.T, s *Server, session string) {
	t.Helper()
	policyJob(t, s, func(q *request) {
		files := q.rows("SELECT f.* FROM plugin_files f JOIN chat_session_files c ON c.file_id=f.id WHERE c.session_id=$1 AND f.filename LIKE '%.drawio' AND f.deleted_at IS NULL", session)
		if len(files) == 0 {
			t.Fatal("no real drawio file created")
		}
		pages := q.rows("SELECT f.* FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id JOIN plugin_files f ON f.id=p.image_file_id WHERE v.session_id=$1", session)
		if len(pages) == 0 {
			t.Fatal("no real preview rendered")
		}
		for index, page := range pages {
			data := q.pluginFileReadBytes(page)
			if !validPreviewPNG(data) {
				t.Fatal("invalid preview PNG")
			}
			if dir := os.Getenv("LIVE_LLM_ARTIFACT_DIR"); dir != "" {
				check(os.WriteFile(filepath.Join(dir, fmt.Sprintf("drawio-preview-%d.png", index)), data, 0600))
			}
		}
	})
}

// Separate from the model regression: prove the isolated plugin/Chromium path
// really creates and renders files, without asking a model to plan the calls.
func TestHeadlessDrawioRenderer(t *testing.T) {
	if os.Getenv("SECRETARY_EDITOR_RUNTIME") == "" {
		t.Fatal("set SECRETARY_EDITOR_RUNTIME")
	}
	s := livePackageServer(t, "drawio")
	turn := chatContextFixture(t, s, "", "Учебная проверка браузерного worker", false)
	args := M{"filename": "headless-demo.drawio", "title": "Учебный магазин", "auto_layout": true, "nodes": []M{{"id": "shop", "kind": "system", "label": "Учебный магазин"}, {"id": "buyer", "kind": "person", "label": "Покупатель"}, {"id": "payment", "kind": "external", "label": "Платёжный шлюз"}}, "edges": []M{{"id": "e1", "source": "buyer", "target": "shop", "label": "Оформляет заказ"}, {"id": "e2", "source": "shop", "target": "payment", "label": "Запрашивает оплату"}}}
	file := waitEditorTestRun(t, s, previewRun(t, s, turn, "drawio:create_drawio", args))
	if !validUUID(str(file, "id")) {
		t.Fatal("drawio create returned no file", file)
	}
	waitEditorTestRun(t, s, previewRun(t, s, turn, "drawio:preview_drawio", M{"file_id": file["id"]}))
	assertHeadlessDrawioPreview(t, s, str(turn, "session_id"))
}
