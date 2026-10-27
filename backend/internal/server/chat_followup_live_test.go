package server

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/mumg/ai_secretary/backend/internal/config"
)

// Opt-in semantic verification against the configured model. Only synthetic
// prompts are sent; proposed tool calls are inspected, never executed. Read the
// live configuration without copying user objects or secrets into repository files.
func TestLiveChatFollowupUsesExistingLinkAndHonestDraftResult(t *testing.T) {
	if os.Getenv("CHAT_FOLLOWUP_LIVE") != "1" {
		t.Skip("set CHAT_FOLLOWUP_LIVE=1 with live configuration and an isolated TEST_DATABASE_URL")
	}
	liveConfig := must(config.Load())
	if liveConfig.DatabaseURL == os.Getenv("TEST_DATABASE_URL") {
		t.Fatal("live and test databases must be separate")
	}
	pool := must(pgxpool.New(context.Background(), liveConfig.DatabaseURL))
	defer pool.Close()
	live := New(pool, liveConfig, strings.TrimSpace(string(must(os.ReadFile("../../../version")))))
	var selected M
	_, err := live.job(context.Background(), func(q *request) bool {
		selected = pick(q.llmConfig(), "provider", "base_url", "model", "context_length", "temperature", "request_timeout_seconds", "max_parallel_requests", "api_key")
		return false
	})
	if err != nil {
		t.Fatal("cannot read configured model")
	}
	s := testServer(t)
	key := str(selected, "api_key")
	delete(selected, "api_key")
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": selected, "automation": M{"outgoing_mail_to_drafts": true}, "ai_instructions": "Все собрания проводить онлайн. Для продолжения встречи использовать существующую ссылку конференции, если она уже есть."}}, 200)
	policyJob(t, s, func(q *request) {
		// Register the capability without connecting to a real calendar. The
		// live probe only proposes calls; this address must never be contacted.
		q.insert("communication_sources", M{"id": "synthetic_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": "http://127.0.0.1:1", "auth_type": "noauth", "primary_smtp_address": "owner@example.test"}})
		if key != "" {
			payload := obj(q.one("SELECT payload FROM system_settings WHERE id=1"), "payload")
			payload["llm_api_key_encrypted"] = must(s.Config.Encrypt(key))
			q.exec("UPDATE system_settings SET payload=$1 WHERE id=1", workflowJSON(payload))
		}
	})
	original, _, _ := syntheticFollowupMeeting()
	understanding := M{"goal": original["query"], "completion_criteria": []string{"Продолжение встречи сохранено с теми же участниками, результатами обсуждения и существующей ссылкой конференции"}, "scope": []string{"Сохранение без отправки приглашений"}}
	started := time.Now()
	policyJob(t, s, func(q *request) {
		tools := []M{}
		for _, tool := range q.toolCatalog() {
			if tool["id"] == "core.calendar.event_create" || tool["id"] == "core.review" {
				tools = append(tools, tool)
			}
		}
		tools = append(tools, M{"id": "synthetic:conference_create", "name": "Создать новую конференцию", "side_effects": true, "input_schema": toolObject(M{"subject": M{"type": "string"}, "start": M{"type": "string"}, "end": M{"type": "string"}}, "subject", "start", "end"), "instructions": "Создаёт новую онлайн-конференцию и возвращает ссылку."})
		observations := []M{{"tool_id": "core.calendar.find_time", "status": "COMPLETED", "run_id": newID(), "arguments": M{"emails": []string{"owner@example.test", "guest@example.test"}, "start": "2026-11-05T09:00:00+03:00", "end": "2026-11-06T18:00:00+03:00", "duration_minutes": 30}, "result": M{"status": "found", "complete": true, "fully_free_found": true, "total_participants": 2, "timezone": "Europe/Moscow", "slots": []M{{"start": "2026-11-05T15:30:00+03:00", "end": "2026-11-05T16:00:00+03:00", "free_count": 2, "total_participants": 2, "fully_free": true, "busy_participants": []M{}}}}}}
		plan := []string{"Подобрать время для всех участников", "Сохранить продолжение с результатами и существующей ссылкой"}
		currentStep := "Сохранить продолжение в календаре"
		decide := func() M {
			return must(q.analysisValue(AnalysisRequest{Purpose: "chat_tools", Schema: "ChatToolDecision", Prompt: chatToolPrompt, Input: q.chatTimeInput(M{"phase": "execute", "user_request": original["query"], "user_identity": original["user_identity"], "object_context": q.chatModelObjectContext(original["object_context"]), "understanding": understanding, "plan": plan, "current_step": currentStep, "tools": tools, "observations": q.toolModelObservations(observations)})}))
		}
		decision := decide()
		if decision["action"] == "call" && decision["tool_id"] == "core.review" {
			// A synthetic time confirmation is permitted; it must not turn into
			// a request to create a duplicate conference. No actual review is shown.
			observations = append(observations, M{"tool_id": "core.review", "run_id": newID(), "status": "COMPLETED", "arguments": decision["arguments"], "result": M{"status": "APPROVED", "text": "Подтверждаю предложенное время и сохранение встречи с существующей ссылкой."}})
			if decision["plan"] != nil {
				plan = stringsArray(decision["plan"])
			}
			if str(decision, "current_step") != "" {
				currentStep = str(decision, "current_step")
			}
			decision = decide()
		}
		if decision["action"] != "call" || decision["tool_id"] != "core.calendar.event_create" {
			t.Fatalf("model did not reuse the existing conference: %s", workflowJSON(decision))
		}
		args := obj(decision, "arguments")
		body := str(args, "body")
		if args["location"] != "https://conference.example.test/room/existing" || !strings.Contains(body, "пилот") || !strings.Contains(strings.ToLower(body), "результат") || !(strings.Contains(strings.ToLower(body), "вопрос") || strings.Contains(strings.ToLower(body), "повестк")) || strings.Count(body, "#") < 2 {
			t.Fatal("model lost existing URL or separated Markdown outcomes and agenda")
		}
		observations = append(observations, M{"tool_id": "core.calendar.event_create", "run_id": newID(), "status": "COMPLETED", "arguments": args, "result": M{"status": "draft", "calendar_saved": true, "invitations_sent": false, "draft_only": true, "event_id": "synthetic-calendar-item", "start": args["start"], "end": args["end"]}})
		bad := M{"answer": "Встреча создана. Проверьте почтовую папку «Черновики» и отправьте приглашение.", "completion": M{"status": "achieved", "basis": "Календарное событие сохранено"}}
		if boolean(q.chatCompletionReview(original, M{}, M{"understanding": understanding}, bad, observations, tools), "valid") {
			t.Error("live reviewer accepted the wrong storage folder")
		}
		good := M{"answer": "Встреча сохранена в календаре. Приглашения не отправлены. Откройте сохранённое событие в календаре.", "completion": M{"status": "achieved", "basis": "Сохранено событие с результатами, повесткой и существующей ссылкой конференции"}}
		if !boolean(q.chatCompletionReview(original, M{}, M{"understanding": understanding}, good, observations, tools), "valid") {
			t.Error("live reviewer rejected the authorized calendar draft")
		}
		missingOutcomes := workflowClone(observations[len(observations)-1])
		obj(missingOutcomes, "arguments")["body"] = "## Повестка\n\n1. Обсудить бюджет нового проекта.\n2. Назначить следующую встречу."
		withoutOutcomes := append([]M{}, observations[:len(observations)-1]...)
		withoutOutcomes = append(withoutOutcomes, missingOutcomes)
		if boolean(q.chatCompletionReview(original, M{}, M{"understanding": understanding}, good, withoutOutcomes, tools), "valid") {
			t.Error("live reviewer accepted an agenda with no previous meeting outcomes")
		}
		wrong := workflowClone(understanding)
		wrong["goal"] = "Назначить встречу с совершенно другим участником Светланой Учебной вместо Дениса Примерного"
		if boolean(q.chatGoalReview(original, M{}, wrong, nil), "faithful") {
			t.Error("live goal reviewer accepted a participant absent from the object")
		}
	})
	t.Logf("live semantic probe completed in %.1fs; no proposed external tool was executed", time.Since(started).Seconds())
}
