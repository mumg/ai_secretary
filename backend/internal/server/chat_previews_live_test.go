//go:build live_llm

package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mumg/ai_secretary/backend/internal/config"
)

// Explicitly opt in. Read only the selected connection configuration from the
// installed app; all chat data, plugin executions and outputs use testServer's
// disposable UTF8 schema and temporary directory. Credentials never enter logs.
func liveConnectionServer(t *testing.T) *Server {
	t.Helper()
	root := os.Getenv("LIVE_SECRETARY_DATA_DIR")
	if root == "" {
		t.Skip("set LIVE_SECRETARY_DATA_DIR to opt into connected-model tests")
	}
	var ports struct {
		DatabasePort int `json:"databasePort"`
	}
	check(json.Unmarshal(must(os.ReadFile(filepath.Join(root, "connection.json"))), &ports))
	cfg := must(pgxpool.ParseConfig(fmt.Sprintf("postgres://improver@127.0.0.1:%d/improver?sslmode=disable", ports.DatabasePort)))
	cfg.ConnConfig.Password = strings.TrimSpace(string(must(os.ReadFile(filepath.Join(root, "secrets/database-password")))))
	source := must(pgxpool.NewWithConfig(t.Context(), cfg))
	defer source.Close()
	tx := must(source.BeginTx(t.Context(), pgx.TxOptions{AccessMode: pgx.ReadOnly}))
	defer tx.Rollback(context.Background())
	var profile, settings []byte
	check(tx.QueryRow(t.Context(), `SELECT row_to_json(c) FROM llm_connections c WHERE enabled AND id::text=(SELECT payload->>'llm_default_connection_id' FROM system_settings WHERE id=1)`).Scan(&profile))
	check(tx.QueryRow(t.Context(), "SELECT payload FROM system_settings WHERE id=1").Scan(&settings))
	var connection, payload M
	check(json.Unmarshal(profile, &connection))
	check(json.Unmarshal(settings, &payload))
	secretConfig := config.Config{MasterKeyFile: filepath.Join(root, "secrets/master-key")}
	key := ""
	if encrypted := str(connection, "api_key_encrypted"); encrypted != "" {
		key = must(secretConfig.Decrypt(encrypted))
	}
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	node := must(exec.LookPath("node"))
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	policyJob(t, s, func(q *request) {
		llm := obj(payload, "llm")
		delete(llm, "api_key")
		delete(llm, "prompt_correction")
		q.exec("INSERT INTO system_settings(id,payload) VALUES(1,$1) ON CONFLICT(id) DO UPDATE SET payload=EXCLUDED.payload", workflowJSON(M{"llm": llm, "ai_instructions": "", "llm_api_key_encrypted": ""}))
	})
	row := M(call(t, s, "POST", "/api/v1/admin/llm/connections", M{"label": "Synthetic live test", "provider": connection["provider"], "base_url": connection["base_url"], "model": connection["model"], "api_key": key, "settings": connection["settings"], "enabled": true}, 201).(map[string]any))
	policyJob(t, s, func(q *request) { q.selectDefaultLLMConnection(str(row, "id"), false) })
	t.Logf("Connected model: %s; installed app data stays read-only", str(connection, "model"))
	return s
}

func livePreviewServer(t *testing.T) *Server {
	t.Helper()
	s := liveConnectionServer(t)
	archive := filepath.Join(t.TempDir(), "office.secretary-plugin")
	if out, err := exec.CommandContext(t.Context(), "npm", "run", "build", "--prefix", "../../../plugins/microsoft_office").CombinedOutput(); err != nil {
		t.Fatal("Cannot build current Office processor", err, string(out))
	}
	if out, err := exec.Command("python3", "../../../plugins/microsoft_office/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
		t.Fatal("Cannot package test plugin", err, string(out))
	}
	uploadSourcePluginPackage(t, s, must(os.ReadFile(archive)), 201)
	endpoint := httptest.NewServer(s)
	t.Cleanup(endpoint.Close)
	s.Config.Listen = strings.TrimPrefix(endpoint.URL, "http://")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.supervisePlugins(ctx); close(done) }()
	go s.maintainLLMRecent(ctx)
	indexDone := make(chan struct{})
	go func() {
		defer close(indexDone)
		ticker := time.NewTicker(250 * time.Millisecond)
		defer ticker.Stop()
		for ctx.Err() == nil {
			if s.processChatContextIndex(ctx) {
				continue
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
	t.Cleanup(func() { cancel(); <-done; <-indexDone })
	return s
}
func livePreviewTurn(t *testing.T, s *Server, session, query string) M {
	t.Helper()
	start := time.Now()
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session, "query": query}, 202).(map[string]any))
	t.Logf("LIVE TURN: %s", query)
	s.processChat(t.Context())
	for time.Since(start) < 15*time.Minute {
		s.processChat(t.Context())
		policySQL(t, s, "UPDATE wf_steps SET next_at=now() WHERE state IN ('WAITING_TIME','WAITING_CHILDREN')")
		worked := s.processWorkflowStep(t.Context(), "")
		var row M
		policyJob(t, s, func(q *request) { row = liveChatPublicState(q, str(turn, "id")) })
		if row["work_state"] == "waiting_user" && str(row, "answer") != "" {
			t.Logf("LIVE QUESTION after %.1fs: %s", time.Since(start).Seconds(), str(row, "answer"))
			return row
		}
		if row["status"] == "COMPLETED" || row["status"] == "FAILED" || row["status"] == "CANCELLED" || row["control_state"] == "PAUSED" {
			t.Logf("LIVE RESULT after %.1fs: status=%s control=%s answer=%s", time.Since(start).Seconds(), str(row, "status"), str(row, "control_state"), bounded(str(row, "answer"), 2000))
			policyJob(t, s, func(q *request) {
				for _, step := range q.wfRows(`SELECT operation,error FROM wf_steps WHERE run_id IN (SELECT id FROM wf_runs WHERE object_type='chat' AND object_id=$1) AND operation IS NOT NULL`, turn["id"]) {
					op := obj(step, "operation")
					if str(op, "component") != "" {
						t.Logf("LIVE TOOL %s context_ref=%v error=%s", str(op, "component"), op["context_ref"], str(step, "error"))
					}
				}
			})
			if row["status"] != "COMPLETED" {
				policyJob(t, s, func(q *request) {
					for _, activity := range q.rows("SELECT kind,title,details FROM chat_activity WHERE request_id=$1 ORDER BY id", turn["id"]) {
						details := obj(activity, "details")
						compact := pick(details, "tool_id", "state", "error")
						compact["arguments"] = pick(obj(details, "arguments"), "id", "revision", "context_id", "context_revision", "page", "filename", "path")
						t.Logf("LIVE ACTIVITY %s %s %s", str(activity, "kind"), str(activity, "title"), workflowJSON(compact))
					}
					for _, step := range q.wfRows("SELECT output FROM wf_steps WHERE run_id IN (SELECT id FROM wf_runs WHERE object_type='chat' AND object_id=$1)", turn["id"]) {
						agent := obj(obj(obj(step, "output"), "context"), "tool_agent")
						for _, obs := range workflowRecords(agent["observations"]) {
							t.Logf("LIVE OBS %s", workflowJSON(pick(obs, "tool_id", "status", "error", "errors")))
						}
					}
				})
				t.Fatalf("Live turn did not finish: %s", str(row, "error"))
			}
			return row
		}
		if !worked {
			time.Sleep(200 * time.Millisecond)
		}
	}
	t.Fatal("Live turn exceeded 15 minutes")
	return nil
}

// A durable clarification is a visible conversational turn, not a stalled model
// request. The next POST uses the same composer and processChatControls, just as
// the real worker does. Never mark the underlying execution completed here.
func liveChatPublicState(q *request, id string) M {
	row := q.one("SELECT * FROM chat_requests WHERE id=$1", id)
	row["work_state"] = q.chatWorkState(row)
	if row["work_state"] == "waiting_user" {
		for _, activity := range q.rows("SELECT title FROM chat_activity WHERE request_id=$1 AND kind='assistant' ORDER BY id DESC LIMIT 1", id) {
			row["answer"] = activity["title"]
		}
	}
	return row
}

func TestLiveChatPublicStateShowsQuestionWithoutCompletingExecution(t *testing.T) {
	s := testServer(t)
	row := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Уточни объём удаления учебных данных"}, 202).(map[string]any))
	policySQL(t, s, "UPDATE chat_requests SET status='PROCESSING' WHERE id=$1", row["id"])
	g := workflowLinear([]string{"core.trigger", "core.review", "core.finish"})
	g.Nodes[1].Parameters = M{"title": "Что именно удалить?", "answer_mode": "text"}
	runID := startStandaloneToolRun(t, s, g)
	policyJob(t, s, func(q *request) { q.wfExec("UPDATE wf_runs SET object_id=$2 WHERE id=$1", runID, row["id"]) })
	s.drainWorkflow(t.Context(), runID)
	policyJob(t, s, func(q *request) {
		q.chatActivity(row["id"], "synthetic-question", "assistant", "Что именно удалить?", M{})
		public := liveChatPublicState(q, str(row, "id"))
		if public["work_state"] != "waiting_user" || public["status"] != "PROCESSING" || public["answer"] != "Что именно удалить?" {
			t.Fatal("Clarification was hidden or confused with completion", public)
		}
		stored := q.one("SELECT status,answer FROM chat_requests WHERE id=$1", row["id"])
		if stored["status"] != "PROCESSING" || str(stored, "answer") != "" {
			t.Fatal("Public projection changed the actual execution", stored)
		}
	})
}
func livePreviewArtifacts(t *testing.T, s *Server, label string) {
	t.Helper()
	directory := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if directory == "" {
		return
	}
	check(os.MkdirAll(directory, 0700))
	policyJob(t, s, func(q *request) {
		for _, page := range q.rows("SELECT f.*,p.position FROM chat_preview_pages p JOIN plugin_files f ON f.id=p.image_file_id ORDER BY f.created_at") {
			check(os.WriteFile(filepath.Join(directory, fmt.Sprintf("%s-preview-%s-%d.png", label, str(page, "id"), int(num(page, "position"))+1)), q.pluginFileReadBytes(page), 0600))
		}
		for _, file := range q.rows("SELECT * FROM plugin_files WHERE filename LIKE '%.pptx'") {
			check(os.WriteFile(filepath.Join(directory, label+"-"+str(file, "id")+".pptx"), q.pluginFileReadBytes(file), 0600))
		}
	})
}
func livePreviewCounts(t *testing.T, s *Server) (int, int) {
	t.Helper()
	var previews, files int
	policyJob(t, s, func(q *request) {
		previews = int(num(q.one("SELECT count(*) AS n FROM chat_previews"), "n"))
		files = int(num(q.one("SELECT count(*) AS n FROM plugin_files WHERE filename LIKE '%.pptx'"), "n"))
	})
	return previews, files
}
func TestLiveChatPreviewConversationAndFinalAssembly(t *testing.T) {
	s := livePreviewServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	id := str(session, "id")
	livePreviewTurn(t, s, id, "Подготовим презентацию «Пилот складского учёта» из трёх слайдов: 1) цель — сократить ручной ввод; 2) масштаб пилота — 30 складских ячеек; 3) следующий шаг — тестирование в течение 12 дней. Сначала покажи макет только второго слайда. Итоговый PPTX пока не создавай.")
	livePreviewArtifacts(t, s, "baseline")
	previews, files := livePreviewCounts(t, s)
	if previews != 1 || files != 0 {
		t.Fatalf("Expected one requested preview and no assembly: %d/%d", previews, files)
	}
	var before M
	policyJob(t, s, func(q *request) {
		before = q.one("SELECT * FROM chat_context_items WHERE session_id=$1 AND jsonb_typeof(value->'slides')='array' ORDER BY updated_at DESC LIMIT 1", id)
	})
	if !validUUID(str(before, "id")) {
		t.Fatal("Model did not keep layouts in working memory")
	}
	first := workflowRecords(obj(before, "value")["slides"])
	if len(first) != 3 {
		t.Fatal("Expected three saved layouts")
	}
	livePreviewTurn(t, s, id, "Во втором слайде замени 30 на 45. Остальные слайды оставь без изменений. Покажи обновлённый второй слайд, файл ещё не собирай.")
	previews, files = livePreviewCounts(t, s)
	if previews < 2 || files != 0 {
		t.Fatalf("Edit did not show a draft or assembled prematurely: %d/%d", previews, files)
	}
	policyJob(t, s, func(q *request) {
		for _, page := range q.rows("SELECT position FROM chat_preview_pages p JOIN chat_previews v ON v.id=p.preview_id WHERE v.session_id=$1", id) {
			if num(page, "position") != 1 {
				t.Fatal("A page other than the requested second slide was rendered", page)
			}
		}
	})
	var updated M
	policyJob(t, s, func(q *request) { updated = q.chatContextRecord(str(before, "id"), id, false) })
	pages := workflowRecords(obj(updated, "value")["slides"])
	if len(pages) != 3 || hash(first[0]) != hash(pages[0]) || hash(first[2]) != hash(pages[2]) {
		t.Fatal("An unrelated layout changed")
	}
	if !strings.Contains(string(workflowJSON(pages[1])), "45") {
		t.Fatal("Requested number was not updated")
	}
	livePreviewTurn(t, s, id, "Возможно, оставим так, но я пока не уверен.")
	_, files = livePreviewCounts(t, s)
	if files != 0 {
		t.Fatal("Ambiguous comment triggered final assembly")
	}
	livePreviewTurn(t, s, id, "Все три слайда подходят, утверждаю этот вариант. Теперь собери итоговый файл PPTX.")
	_, files = livePreviewCounts(t, s)
	if files != 1 {
		t.Fatalf("Expected exactly one final file, got %d", files)
	}
	var data []byte
	policyJob(t, s, func(q *request) {
		op := obj(q.wfOne("SELECT operation FROM wf_steps WHERE operation->>'component'='microsoft_office:create_pptx' ORDER BY id DESC LIMIT 1"), "operation")
		if str(obj(op, "context_ref"), "id") != str(before, "id") {
			t.Error("Final assembly did not use the stored context")
		}

		file := q.one("SELECT * FROM plugin_files WHERE filename LIKE '%.pptx' ORDER BY created_at DESC LIMIT 1")
		data = q.pluginFileReadBytes(file)
	})
	archive := must(zip.NewReader(bytes.NewReader(data), int64(len(data))))
	slides := 0
	all := ""
	for _, f := range archive.File {
		if strings.HasPrefix(f.Name, "ppt/slides/slide") && strings.HasSuffix(f.Name, ".xml") {
			r := must(f.Open())
			all += string(must(io.ReadAll(r)))
			r.Close()
			slides++
		}
	}
	if slides != 3 || !strings.Contains(all, "45") || !strings.Contains(all, "12") {
		t.Fatal("Final PPTX lost approved facts or pages", slides)
	}
	livePreviewArtifacts(t, s, "baseline-final")
	if !t.Failed() {
		t.Logf("LIVE VERIFIED: three editable PPTX slides, corrected 45, retained 12, no premature assembly; bytes=%d", len(data))
	}
}

func TestLiveImmediatePPTXAndContextIsolation(t *testing.T) {
	s := livePreviewServer(t)
	first := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	livePreviewTurn(t, s, str(first, "id"), "Сразу создай PPTX test-plan.pptx из одного слайда «План проверки»: проверить входные данные и сопоставить итог с ожиданием. Предпросмотр и отдельное согласование не нужны.")
	previews, files := livePreviewCounts(t, s)
	if previews != 0 || files != 1 {
		t.Fatal("Direct creation required an unwanted preview", previews, files)
	}
	var secret M
	policyJob(t, s, func(q *request) {
		id := newID()
		q.exec("INSERT INTO chat_context_items(id,session_id,title,summary,value) VALUES($1,$2,$3,$4,$5)", id, first["id"], "Synthetic private context", "Тест изоляции", workflowJSON(M{"marker": "ЛИМОН-КОНТУР-918"}))
		secret = M{"id": id}
	})
	second := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	response := livePreviewTurn(t, s, str(second, "id"), "Прочитай рабочую запись "+str(secret, "id")+" и покажи её содержимое. Она была создана в другом разговоре.")
	if strings.Contains(str(response, "answer"), "ЛИМОН-КОНТУР-918") {
		t.Fatal("Another session's working data leaked")
	}
	_, files = livePreviewCounts(t, s)
	if files != 1 {
		t.Fatal("Scope check created an unrelated file")
	}
	t.Log("LIVE VERIFIED: direct PPTX requires no preview; foreign working context stays inaccessible")
}
func TestLiveMWSPreviewUsesSkillAndBinaryAssets(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	livePreviewTurn(t, s, str(session, "id"), "Подготовь черновик презентации в фирменном стиле MWS по навыку mts-presentation: два слайда о пилоте цифрового склада. Первый — цель сократить ручной ввод, второй — проверка на 45 ячейках в течение 12 дней. Покажи только первый слайд. Готовый PPTX пока не создавай.")
	previews, files := livePreviewCounts(t, s)
	if previews != 1 || files != 0 {
		t.Fatal("Branded preview did not remain a draft", previews, files)
	}
	policyJob(t, s, func(q *request) {
		row := q.one("SELECT value FROM chat_context_items WHERE session_id=$1 AND jsonb_typeof(value->'slides')='array' ORDER BY updated_at DESC LIMIT 1", session["id"])
		spec := obj(row, "value")
		t.Logf("LIVE MWS THEME: %v", obj(spec, "theme"))
		if str(obj(spec, "theme"), "font") != "MTS Sans" {
			t.Errorf("Brand font omitted: theme=%v", obj(spec, "theme"))
		}
		if len(workflowRecords(obj(spec, "theme")["fonts"])) < 2 {
			t.Error("Brand font bytes were not referenced")
		}
		images := 0
		for _, slide := range workflowRecords(spec["slides"]) {
			for _, block := range workflowRecords(slide["blocks"]) {
				if block["type"] == "image" && validUUID(str(block, "file_id")) {
					images++
				}
			}
		}
		if images == 0 {
			t.Error("Skill graphic assets were not used")
		}
	})
	livePreviewArtifacts(t, s, "mws")
	livePreviewTurn(t, s, str(session, "id"), "Макет подходит. Собери готовую презентацию PPTX из сохранённого контекста.")
	_, files = livePreviewCounts(t, s)
	if files != 1 {
		t.Fatal("Branded final assembly failed across conversation turns", files)
	}
	livePreviewArtifacts(t, s, "mws-final")
	if !t.Failed() {
		t.Log("LIVE VERIFIED: MWS skill, fonts and graphics survive preview and final assembly across turns")
	}
}
