//go:build live_llm

package server

import (
	"context"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// livePackagesServer is a connected test server with the current builds of
// the named plugins installed and their processes supervised.
func livePackagesServer(t *testing.T, names ...string) *Server {
	t.Helper()
	s := liveConnectionServer(t)
	for _, name := range names {
		archive := filepath.Join(t.TempDir(), name+".secretary-plugin")
		if out, err := exec.CommandContext(t.Context(), "npm", "run", "build", "--prefix", "../../../plugins/"+name).CombinedOutput(); err != nil {
			t.Fatal("Cannot build current plugin", name, err, string(out))
		}
		if out, err := exec.CommandContext(t.Context(), "python3", "../../../plugins/"+name+"/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
			t.Fatal("Cannot package test plugin", name, err, string(out))
		}
		uploadSourcePluginPackage(t, s, must(os.ReadFile(archive)), 201)
	}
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

const liveLazurStack = "# Учебный продукт «Лазурь»: технологический стек\n\n" +
	"Код проекта: LAZ-411. Документ учебный, описывает вымышленный продукт.\n\n" +
	"- Язык серверной части: Python 3.12\n- База данных: PostgreSQL 16\n- Очередь сообщений: Kafka\n- Клиентская часть: React 19\n- Развёртывание: Kubernetes\n"

const liveYantarStack = "# Учебный продукт «Янтарь»: технологический стек\n\n" +
	"Код проекта: YAN-722. Документ учебный, описывает вымышленный продукт.\n\n" +
	"- Язык серверной части: Go 1.22\n- База данных: ClickHouse 24\n- Очередь сообщений: RabbitMQ\n- Клиентская часть: Vue 3\n- Развёртывание: Docker Compose\n"

const liveMeetingProtocol = "# Протокол совещания по архитектуре учебного проекта «Кварц»\n\n" +
	"Код протокола: QRC-303. Совещание учебное, участники и система вымышленные.\n\n" +
	"## Решения\n\n" +
	"1. Внешний трафик принимает API-шлюз.\n" +
	"2. API-шлюз обращается к сервису заказов и к сервису платежей.\n" +
	"3. Сервис заказов записывает события в очередь сообщений; сервис уведомлений читает их.\n" +
	"4. Сервис заказов хранит данные в базе данных заказов, сервис платежей — в базе данных платежей.\n" +
	"5. Сервис уведомлений отправляет письма через почтовый шлюз.\n\n" +
	"## Открытый вопрос\n\n- Выбор кэша отложен до следующей встречи.\n"

// The plan the request ended with, as the journal holds it.
func liveJourneyPlan(t *testing.T, s *Server, turn M) []M {
	t.Helper()
	var steps []M
	policyJob(t, s, func(q *request) {
		plans := q.rows("SELECT details FROM chat_activity WHERE request_id=$1 AND kind='execution_plan_created' ORDER BY created_at DESC LIMIT 1", turn["id"])
		if len(plans) == 0 {
			t.Fatal("the request has no plan in its journal")
		}
		steps = workflowRecords(obj(plans[0], "details")["steps"])
	})
	return steps
}

func liveJourneyTools(t *testing.T, s *Server, turn M) []string {
	t.Helper()
	ids := []string{}
	policyJob(t, s, func(q *request) {
		for _, row := range q.rows("SELECT DISTINCT details->>'tool_id' AS id FROM chat_activity WHERE request_id=$1 AND kind='tool' ORDER BY id", turn["id"]) {
			ids = append(ids, str(row, "id"))
		}
	})
	return ids
}

// The artifact is the result the user asked for: its content is checked in
// the arguments of the call that created it, while the chat answer may be a
// short confirmation.
func liveJourneyArtifactFacts(t *testing.T, s *Server, turn M, toolID string, facts ...string) {
	t.Helper()
	policyJob(t, s, func(q *request) {
		text, saved := "", false
		for _, row := range q.rows("SELECT kind, details FROM chat_activity WHERE request_id=$1 AND details->>'tool_id'=$2 ORDER BY created_at", turn["id"], toolID) {
			details := obj(row, "details")
			if row["kind"] == "tool" {
				text += strings.ToLower(string(workflowJSON(obj(details, "arguments"))))
			} else if row["kind"] == "result" && str(details, "state") == "COMPLETED" {
				saved = true
			}
		}
		for _, fact := range facts {
			if !strings.Contains(text, strings.ToLower(fact)) {
				t.Errorf("the created artifact lost the fact %q", fact)
			}
		}
		if !saved {
			t.Error("the artifact was not created")
		}
	})
}

func liveJourneyPreviews(t *testing.T, s *Server, turn M) int {
	t.Helper()
	count := 0
	policyJob(t, s, func(q *request) {
		for _, preview := range q.rows("SELECT * FROM chat_previews WHERE request_id=$1", turn["id"]) {
			public := q.previewPublic(preview)
			if public["format"] == "text" || public["format"] == "download" || len(workflowRecords(public["pages"])) > 0 {
				count++
			}
		}
	})
	return count
}

func liveJourneyHasAgent(steps []M, tool string) bool {
	for _, step := range steps {
		definition := obj(step, "agent")
		if len(definition) > 0 && strings.Contains(","+strings.Join(stringsArray(definition["tool_ids"]), ",")+",", ","+tool+",") {
			return true
		}
	}
	return false
}

// Work outside presentations through the real pipeline: the planning, the
// assignments and the answer on synthetic materials. The model chooses the
// plan itself; the checks name the outcome, not one decomposition.
func TestLiveChatGeneralJourneys(t *testing.T) {
	s := livePackagesServer(t, "office", "drawio")
	liveLLMWireTrace(t, s)
	journeyParser(t, s)
	run := func(name string, fn func(*testing.T)) {
		t.Run(name, func(t *testing.T) {
			start := time.Now()
			defer func() { t.Logf("journey %s took %.0fs", name, time.Since(start).Seconds()) }()
			fn(t)
		})
	}
	run("tech_stacks_report", func(t *testing.T) {
		session := journeySession(t, s)
		lazur := uploadChatFixture(t, s, session, "lazur-stack.md", liveLazurStack)
		yantar := uploadChatFixture(t, s, session, "yantar-stack.md", liveYantarStack)
		// A document file: the office plugin creates .docx, and plain text
		// files come only from the artifact route that needs no attachments.
		row := journeyTurnWithin(t, s, session, "Проанализируй технологические стеки продуктов Лазурь и Янтарь по приложенным документам, сравни их и сохрани сравнительный отчёт документом Word. Ничего не отправляй, задачи и встречи не создавай.", 20*time.Minute, lazur, yantar)
		liveJourneyArtifactFacts(t, s, row, "office:create_document", "PostgreSQL", "ClickHouse", "Kafka", "RabbitMQ", "LAZ-411", "YAN-722")
		steps := liveJourneyPlan(t, s, row)
		if len(steps) == 0 || !liveJourneyHasAgent(steps, "core.files.read_text") && !liveJourneyHasAgent(steps, "office:read_document") && !liveJourneyHasAgent(steps, "office:extract_text") {
			t.Fatalf("the documents were not read by an assignment: %s", workflowJSON(steps))
		}
		tools := liveJourneyTools(t, s, row)
		// A saved document reaches the user as its download link, in a preview
		// row or in the answer; the name is the model's own.
		if !slices.Contains(tools, "office:create_document") || liveJourneyPreviews(t, s, row) == 0 && !strings.Contains(str(row, "answer"), "/download)") {
			t.Fatalf("the report was not created and shown: tools=%v", tools)
		}
	})
	run("architecture_from_meeting", func(t *testing.T) {
		session := journeySession(t, s)
		protocol := uploadChatFixture(t, s, session, "meeting-protocol.md", liveMeetingProtocol)
		row := journeyTurnWithin(t, s, session, "По результатам приложенного протокола совещания нарисуй архитектуру учебного проекта «Кварц» в виде схемы и покажи её. Ничего не отправляй, задачи и встречи не создавай.", 20*time.Minute, protocol)
		// The reading, the drawing and the showing may be split between the
		// parent and assignments as the model sees fit: the outcome counts.
		liveJourneyArtifactFacts(t, s, row, "drawio:create_drawio", "API-шлюз", "сервис заказов", "сервис платежей", "уведомлений")
		steps := liveJourneyPlan(t, s, row)
		if len(steps) == 0 {
			t.Fatal("the request has no plan")
		}
		tools := liveJourneyTools(t, s, row)
		if !slices.Contains(tools, "drawio:create_drawio") || liveJourneyPreviews(t, s, row) == 0 {
			t.Fatalf("the diagram was not created and shown: tools=%v", tools)
		}
	})
}
