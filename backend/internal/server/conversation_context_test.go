package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestConversationContextPreservesParticipantsWithoutRepeatedEnvelope(t *testing.T) {
	people := []M{}
	for i := 0; i < 22; i++ {
		people = append(people, M{"name": "Вымышленный Участник", "external_id": fmt.Sprintf("synthetic-person-%d", i), "numeric_id": json.Number("9007199254740993"), "role": "to", "matched_person": M{"name": strings.Repeat("Вымышленный участник ", 40), "email": fmt.Sprintf("person-%d@example.test", i)}})
	}
	sender := copyMap(people[0])
	sender["role"] = "from"
	people = append(people, sender)
	records := []M{}
	for i := 0; i < 251; i++ {
		records = append(records, M{"message_id": fmt.Sprintf("synthetic-message-%d", i), "sender": sender, "body": fmt.Sprintf("Нейтральное сообщение %d.", i), "participants": people})
	}
	input := M{"messages": records[:200], "context_messages": records[200:]}
	original := string(workflowJSON(input))
	compact := compactConversationParticipants(input)
	if len(workflowJSON(compact))*10 >= len(original) {
		t.Fatal("repeated membership still dominates input")
	}
	if string(workflowJSON(input)) != original {
		t.Fatal("archive input mutated")
	}
	directory := obj(compact, "participants_by_ref")
	if !strings.Contains(string(workflowJSON(directory)), "9007199254740993") {
		t.Fatal("large participant identifier was rounded")
	}
	if len(directory) != 23 {
		t.Fatal("namesakes or roles were merged", len(directory))
	}
	for _, field := range []string{"messages", "context_messages"} {
		before, after := input[field].([]M), compact[field].([]M)
		if len(before) != len(after) {
			t.Fatal("messages lost")
		}
		for i, message := range after {
			reconstructed := copyMap(message)
			restored := []M{}
			for _, ref := range stringsArray(message["participant_refs"]) {
				restored = append(restored, obj(directory, ref))
			}
			delete(reconstructed, "participant_refs")
			reconstructed["participants"] = restored
			if string(workflowJSON(reconstructed)) != string(workflowJSON(before[i])) {
				t.Fatal("source data, identity, role or participant order changed", field, i)
			}
		}
	}
	if string(workflowJSON(compactConversationParticipants(input))) != string(workflowJSON(compact)) {
		t.Fatal("unstable references invalidate retry checkpoints")
	}
}

// Exercise the real worker -> provider refusal -> adaptive document pipeline ->
// saved whole-chat result, including a decision on opposite ends of the chat.
func TestConversationContextOverflowSplitsAndResolvesAcrossMessages(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "synthetic_context_chat", "label": "Synthetic context chat", "source_type": "imap", "enabled": false}, 201)
	const proposal = "Предлагаю выполнить вымышленный запуск."
	const cancellation = "Вымышленный запуск отменён; прежнее предложение отклонено."
	bodies := []string{}
	people := []M{}
	for i := 0; i < 22; i++ {
		people = append(people, M{"name": strings.Repeat("Вымышленный участник ", 30), "external_id": fmt.Sprintf("synthetic-person-%d", i), "role": "to"})
	}
	policyJob(t, s, func(q *request) {
		for i := 0; i < 8; i++ {
			body := strings.Repeat("Нейтральные детали обсуждения. ", 350)
			if i == 0 {
				body = proposal + "\n" + body
			}
			if i == 7 {
				body += "\n" + cancellation
			}
			bodies = append(bodies, body)
			event := q.createEvent(M{"source_id": "synthetic_context_chat", "source_type": "plugin", "event_type": "message", "external_id": fmt.Sprintf("synthetic-message-%d", i), "thread_external_id": "synthetic-context-thread", "subject": "Synthetic context discussion", "author": "Вымышленный Автор", "participants": people, "body": body, "occurred_at": time.Now().Add(time.Duration(i-20) * time.Minute), "content_hash": hash(body)})
			q.rebuildThread(event, M{})
		}
	})
	covered := make([][]bool, len(bodies))
	for i, body := range bodies {
		covered[i] = make([]bool, len([]rune(body)))
	}
	originals, overflows, facts, verifications, finals := 0, 0, 0, 0, 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload, input M
		check(json.NewDecoder(r.Body).Decode(&payload))
		transport := workflowRecords(payload["messages"])
		prompt := str(transport[0], "content")
		raw := str(transport[len(transport)-1], "content")
		check(json.Unmarshal([]byte(raw), &input))
		if obj(payload, "options")["num_ctx"] != nil {
			t.Error("client changed server context")
		}
		isFacts := strings.HasPrefix(prompt, documentFactsPrompt)
		if len(raw) > 60000 || (isFacts && len([]rune(str(obj(input, "fragment"), "text"))) > 2200) {
			if !isFacts {
				originals++
			}
			overflows++
			writeJSON(w, 400, M{"error": "request (100000 tokens) exceeds the available context size (20000 tokens), try increasing it"})
			return
		}
		result := M{}
		switch {
		case isFacts:
			facts++
			metadata := obj(input, "metadata")
			if len(obj(metadata, "participants_by_ref")) != 22 {
				t.Error("participant directory missing from fragment")
			}
			path := str(input, "path")
			var index int
			if _, err := fmt.Sscanf(path, "/messages/%d/body", &index); err != nil || index >= len(bodies) {
				t.Error("message source path lost", path)
				return
			}
			message := workflowRecords(metadata["messages"])[index]
			if str(message, "message_id") != fmt.Sprintf("synthetic-message-%d", index) || str(obj(message, "sender"), "name") != "Вымышленный Автор" {
				t.Error("source ID/sender lost")
			}
			fragment := str(obj(input, "fragment"), "text")
			start := int(num(input, "start"))
			for i := range []rune(fragment) {
				covered[index][start+i] = true
			}
			extracted := []M{}
			for _, quote := range []string{proposal, cancellation} {
				if strings.Contains(fragment, quote) {
					extracted = append(extracted, M{"text": quote, "quotes": []string{quote}, "uncertain": false})
				}
			}
			result = M{"facts": extracted}
		case strings.HasPrefix(prompt, documentGroupsPrompt):
			result = documentTestGroup(t, input)
		case strings.HasPrefix(prompt, documentVerifyPrompt):
			verifications++
			excerpts := string(workflowJSON(input["excerpts"]))
			if !strings.Contains(excerpts, proposal) || !strings.Contains(excerpts, cancellation) {
				t.Error("distant proposal and cancellation not checked together")
			}
			result = M{"supported": true, "text": "Вымышленный запуск отменён, задач нет."}
		case strings.HasPrefix(prompt, documentFinalPrompt):
			finals++
			metadata := obj(input, "metadata")
			if len(workflowRecords(metadata["messages"])) != 8 || !boolean(input, "complete_document_scanned") || !strings.Contains(string(workflowJSON(input["findings"])), cancellation) {
				t.Error("final lost complete chat or evidence")
			}
			result = M{"summary": "Вымышленный запуск отменён, задач нет.", "tasks": []M{}, "delegations": []M{}}
		default:
			t.Error("overflow bypassed document pipeline")
			result = M{"summary": "Wrong direct answer"}
		}
		writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(result))}, "done": true})
	}))
	defer upstream.Close()
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"provider": "ollama", "base_url": upstream.URL, "model": "synthetic-context"}}}, 200)
	if !s.processThreadTopics(t.Context()) {
		t.Fatal("chat not claimed")
	}
	if originals != 1 || overflows < 2 || facts < 16 || verifications != 1 || finals != 1 {
		t.Fatal("adaptive recovery did not complete", originals, overflows, facts, verifications, finals)
	}
	for source, positions := range covered {
		for offset, seen := range positions {
			if !seen {
				t.Fatalf("original message %d rune %d was not scanned", source, offset)
			}
		}
	}
	policyJob(t, s, func(q *request) {
		thread := q.one("SELECT topic_summary_status,summary FROM conversation_threads WHERE source_id='synthetic_context_chat'")
		if thread["topic_summary_status"] != "READY" || thread["summary"] != "Вымышленный запуск отменён, задач нет." {
			t.Fatal("whole-chat result not saved", thread)
		}
		if len(q.rows("SELECT id FROM communication_events WHERE source_id='synthetic_context_chat' AND analysis_state<>'COMPLETED'")) > 0 || len(q.rows("SELECT id FROM tasks")) > 0 {
			t.Fatal("messages stuck or rejected proposal became task")
		}
	})
	if s.processThreadTopics(t.Context()) {
		t.Fatal("completed chat retried")
	}
}
