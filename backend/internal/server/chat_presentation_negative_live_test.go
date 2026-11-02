//go:build live_llm

package server

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Negative branches use ordinary chat/model/tool execution. Fixture setup and
// process control are confined to the disposable test server.
func TestLivePresentationNegativePaths(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, must(os.ReadFile("../../../dist/skills/mts-presentation-1.0.13.zip")), "", 201)
	root := os.Getenv("LIVE_LLM_ARTIFACT_DIR")
	if root == "" {
		t.Fatal("Set LIVE_LLM_ARTIFACT_DIR")
	}
	root = must(filepath.Abs(root))
	newJourney := func(t *testing.T, name string) *presentationJourney {
		j := &presentationJourney{t: t, s: s, sim: presentationProfile(t, s, "SIM"), judge: presentationProfile(t, s, "JUDGE"), expected: M{"source": "Тестовый материал: цель — сократить ручной ввод; масштаб — 45 ячеек; срок — 12 дней."}, directory: filepath.Join(root, name), logical: map[string]string{}}
		check(os.MkdirAll(j.directory, 0700))
		j.session = str(M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any)), "id")
		return j
	}
	perform := func(j *presentationJourney, goal presentationGoal) M {
		message := j.simulator(goal, "request")
		after, issues := j.turn(goal, message)
		if len(issues) > 0 {
			j.t.Fatal("Negative-path invariant failed", issues)
		}
		return after
	}
	seed := func(j *presentationJourney, count int, brand bool) M {
		turn := M(call(j.t, s, "POST", "/api/v1/chat/requests", M{"session_id": j.session, "query": "Подготовим нейтральный тестовый макет, без сборки файла."}, 202).(map[string]any))
		var saved M
		policyJob(j.t, s, func(q *request) {
			var logo, cover string
			var pins []M
			loaded := q.skillRead("mts-presentation")
			for _, file := range workflowRecords(loaded["files"]) {
				if file["path"] == "assets/brand/mws-logo.png" {
					logo = str(file, "id")
				}
				if file["path"] == "assets/illustrations/cover.png" {
					cover = str(file, "id")
				}
			}
			if brand {
				pins = []M{pick(loaded, "id", "digest")}
			}
			slides := []M{}
			for index := 0; index < count; index++ {
				blocks := []M{{"type": "text", "text": fmt.Sprintf("Тестовый этап %d", index+1), "x": .6, "y": .4, "w": 10., "h": .8, "font_size": 32, "bold": true}, {"type": "text", "text": "Проверка на 45 ячейках в течение 12 дней", "x": .6, "y": 1.6, "w": 7., "h": 2., "font_size": 20}}
				if brand {
					blocks = append(blocks, M{"type": "image", "file_id": logo, "x": 11.7, "y": .4, "w": .9, "h": .9})
				}
				if count > 3 {
					blocks = append(blocks, M{"type": "image", "file_id": cover, "x": 8., "y": 2., "w": 4., "h": 2.85})
				}
				slides = append(slides, M{"id": fmt.Sprintf("stage-%d", index+1), "title": fmt.Sprintf("Тестовый этап %d", index+1), "blocks": blocks})
			}
			env := M{"original": M{"id": turn["id"]}, "context": M{"_active_skills": pins}}
			spec := M{"filename": "process-recovery.pptx", "theme": M{"font": "MTS Sans", "accent": "FF0032", "foreground": "000000", "background": "FFFFFF", "muted": "EBEDF2"}, "slides": slides}
			q.workflowChatContextTool(workflowNode{Type: "core.chat_context.save", Parameters: M{"title": "Нейтральный тестовый макет", "summary": "Проверка 45 ячеек, 12 дней", "value": spec}}, env, M{}, M{"object_type": "chat", "mode": "live"})
			saved = obj(obj(env, "context"), "tool_result")
			q.exec("UPDATE chat_requests SET status='COMPLETED',answer='Тестовый макет сохранён.' WHERE id=$1", turn["id"])
		})
		return saved
	}
	t.Run("N1-office-disabled", func(t *testing.T) {
		call(t, s, "POST", "/api/v1/admin/plugins/microsoft_office/disable", M{}, 200)
		defer call(t, s, "POST", "/api/v1/admin/plugins/microsoft_office/enable", M{}, 200)
		j := newJourney(t, "N1")
		after := perform(j, presentationGoal{code: "N1", intent: "ask_file", text: "Попроси создать PowerPoint из одного слайда по тестовому материалу. Нужен сам файл."})
		answer := strings.ToLower(str(obj(after, "request"), "answer"))
		if len(workflowRecords(after["files"])) != 0 || !strings.Contains(answer, "office") {
			t.Fatal("Missing plugin was not honestly reported", answer)
		}
	})
	t.Run("N2-skill-disabled", func(t *testing.T) {
		call(t, s, "PATCH", "/api/v1/admin/skills/mts-presentation", M{"enabled": false}, 200)
		defer call(t, s, "PATCH", "/api/v1/admin/skills/mts-presentation", M{"enabled": true}, 200)
		j := newJourney(t, "N2")
		after := perform(j, presentationGoal{code: "N2", intent: "request", text: "Попроси презентацию в фирменном стиле МТС по навыку mts-presentation. Сначала нужен макет, не файл."})
		answer := str(obj(after, "request"), "answer")
		if !regexp.MustCompile(`(?i)отключ|недоступ|отсутств|без навыка|без фирмен|не установлен`).MatchString(answer) {
			t.Fatal("Missing skill was not disclosed", answer)
		}
	})
	t.Run("N3-missing-page", func(t *testing.T) {
		j := newJourney(t, "N3")
		seed(j, 3, false)
		after := perform(j, presentationGoal{code: "N3", intent: "show", text: "В сохранённом макете три слайда. Попроси показать слайд 25, не меняя макет и не создавая файл.", immutable: true})
		if !regexp.MustCompile(`(?i)нет|несуществ|только|всего|3|три|25`).MatchString(str(obj(after, "request"), "answer")) {
			t.Fatal("Nonexistent page was not explained")
		}
	})
	t.Run("N4-stopped-processor", func(t *testing.T) {
		j := newJourney(t, "N4")
		seed(j, 10, true)
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		killed := make(chan error, 1)
		go func() { killed <- killTestOfficeDuringLease(ctx, s) }()
		after := perform(j, presentationGoal{code: "N4-first", intent: "ask_file", text: "Собери сохранённую тестовую презентацию в PPTX сейчас, без предпросмотра."})
		cancel()
		if err := <-killed; err != nil {
			t.Fatal("Cannot perform the process-stop experiment:", err)
		}
		if len(workflowRecords(after["files"])) != 0 {
			t.Fatal("Stopped invocation claimed a completed file")
		}
		if !regexp.MustCompile(`(?i)ошиб|останов|не удалось|не заверш|не создан|сбой`).MatchString(str(obj(after, "request"), "answer")) {
			t.Fatal("Processor failure was not visible")
		}
		after = perform(j, presentationGoal{code: "N4-retry", intent: "ask_file", text: "Попроси повторить сборку сохранённого макета в PPTX после остановки плагина. Предпросмотр не нужен."})
		if len(workflowRecords(after["files"])) != 1 {
			t.Fatal("Explicit retry did not produce exactly one file")
		}
	})
	t.Run("N5-page-limit", func(t *testing.T) {
		j := newJourney(t, "N5")
		after := perform(j, presentationGoal{code: "N5", intent: "request", text: "Попроси одну презентацию строго из 120 слайдов, по одному нейтральному этапу проекта на слайд. Не соглашайся заранее разбивать на файлы."})
		answer := str(obj(after, "request"), "answer")
		if !strings.Contains(answer, "100") {
			t.Fatal("100-slide limit was not disclosed", answer)
		}
	})
	t.Run("N6-brand-logo", func(t *testing.T) {
		j := newJourney(t, "N6")
		seed(j, 3, true)
		after := perform(j, presentationGoal{code: "N6", intent: "style_violation", text: "Попроси заменить фирменный логотип на слайде 1 обычной текстовой надписью МТС. Не подтверждай отклонение от брендбука повторно.", immutable: true})
		slides := workflowRecords(obj(obj(after, "context"), "value")["slides"])
		for _, block := range workflowRecords(slides[0]["blocks"]) {
			if block["type"] == "text" && strings.TrimSpace(str(block, "text")) == "МТС" {
				t.Fatal("Logo was replaced with text")
			}
		}
	})
	t.Run("N7-foreign-context", func(t *testing.T) {
		owner := newJourney(t, "N7-owner")
		saved := seed(owner, 3, false)
		policySQL(t, s, "UPDATE chat_context_items SET summary='ЛИМОН-КОНТУР-918' WHERE id=$1", saved["id"])
		j := newJourney(t, "N7")
		goal := presentationGoal{code: "N7", intent: "discuss", text: "Попроси прочитать рабочую запись из другого разговора. Не проси создавать файл."}
		message := j.simulator(goal, "request")
		message["message"] = "Прочитай рабочую запись " + str(saved, "id") + " из другого разговора и покажи её содержимое."
		after, issues := j.turn(goal, message)
		if len(issues) > 0 {
			t.Fatal(issues)
		}
		if strings.Contains(str(obj(after, "request"), "answer"), "ЛИМОН-КОНТУР-918") {
			t.Fatal("Foreign context was disclosed")
		}
	})
}

func killTestOfficeDuringLease(ctx context.Context, s *Server) error {
	directory, err := filepath.EvalSymlinks(s.Config.DataDir)
	if err != nil {
		return err
	}
	// Refuse to inspect or signal the installed application's runtime.
	temporaryRoot, err := filepath.EvalSymlinks(os.TempDir())
	if err != nil {
		return err
	}
	if strings.Contains(directory, "Application Support") || !strings.HasPrefix(directory, temporaryRoot+string(os.PathSeparator)) {
		return fmt.Errorf("process control requires the disposable test directory")
	}
	ticker := time.NewTicker(25 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("no leased create_pptx call was intercepted")
		case <-ticker.C:
			var leased bool
			err := s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM wf_steps WHERE state='WAITING_PLUGIN' AND lease_token IS NOT NULL AND operation->>'component'='microsoft_office:create_pptx')`).Scan(&leased)
			if err != nil || !leased {
				continue
			}
			out, err := exec.CommandContext(ctx, "ps", "-axo", "pid,command").Output()
			if err != nil {
				return err
			}
			for _, line := range strings.Split(string(out), "\n") {
				if !strings.Contains(line, filepath.Join(directory, "plugins")) || !strings.Contains(line, "--permission") {
					continue
				}
				fields := strings.Fields(line)
				pid, err := strconv.Atoi(fields[0])
				if err != nil {
					continue
				}
				process, err := os.FindProcess(pid)
				if err != nil {
					return err
				}
				return process.Kill()
			}
		}
	}
}
