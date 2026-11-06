package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestConversationBatchesKeepSendersAndAllTaskAssignmentSources(t *testing.T) {
	for _, provider := range []string{"generic", "mts_link_meetings"} {
		t.Run(provider, func(t *testing.T) {
			s := testServer(t)
			plugin := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_batch_provider", "label": "Synthetic chats", "permissions": []string{"conversations.write"}}, 201).(map[string]any))
			id, source, secret := str(plugin, "id"), str(plugin, "source_id"), str(plugin, "secret")
			const chat = "11111111-1111-4111-8111-111111111111"
			thread := "mts-chat:" + chat
			added := time.Date(2026, 10, 20, 12, 0, 0, 0, time.UTC)
			policyJob(t, s, func(q *request) {
				q.exec("UPDATE communication_sources SET created_at=$2,settings=$3 WHERE id=$1", source, added, workflowJSON(M{"username": "owner@example.test", "initial_assignment_days": 30}))
				if provider != "generic" {
					q.exec("UPDATE plugin_installations SET package_id=$2 WHERE id=$1", id, provider)
				}
			})
			if provider != "generic" {
				signedPluginPathCall(t, s, id, secret, "synthetic_batch_catalog_01", "context:put", M{"key": "mts_channel_catalog_0", "value": []M{{"id": chat, "name": "Synthetic dialog", "kind": "personal"}}}, 200)
			}
			status := func(nonce, state string) {
				signedPluginPathCall(t, s, id, secret, nonce, "status", M{"status": state}, 200)
			}
			bodies := []string{"Вымышленный Пользователь, подготовьте нейтральный отчёт.", "Отчёт должен содержать вымышленные показатели.", "Вымышленный Исполнитель, подготовьте сводку.", "Сводка должна содержать вымышленные итоги."}
			messages := []M{}
			for i, body := range bodies {
				sender := M{"name": "Вымышленный Руководитель", "external_id": "peer-account", "login": "synthetic.peer", "address": "peer@example.test"}
				direction := "INCOMING"
				if i >= 2 {
					sender = M{"name": "Вымышленный Пользователь", "external_id": "owner-account", "login": "synthetic.owner", "address": "owner@example.test"}
					direction = "INTERNAL"
				}
				messages = append(messages, M{"external_id": []string{"m1", "m2", "m3", "m4"}[i], "thread_external_id": thread, "subject": "Synthetic batch conversation", "sender": sender, "participants": []M{{"name": "Вымышленный Пользователь", "address": "owner@example.test", "role": "to"}, {"name": "Вымышленный Исполнитель", "address": "report@example.test"}}, "direction": direction, "body": body, "occurred_at": added.Add(time.Duration(i-10) * time.Minute).Format(time.RFC3339)})
			}
			calls := 0
			up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload, input M
				check(json.NewDecoder(r.Body).Decode(&payload))
				if answerSyntheticTaskReview(w, payload) {
					return
				}
				transport := workflowRecords(payload["messages"])
				check(json.Unmarshal([]byte(str(transport[1], "content")), &input))
				batch := workflowRecords(input["messages"])
				calls++
				candidate := M{"title": "Подготовить нейтральный отчёт", "description": "Подготовить отчёт с вымышленными показателями.", "assignee": "user", "assignee_address": "owner@example.test", "confidence": 0.99, "priority": "NORMAL"}
				if calls == 1 {
					if len(batch) != 4 || str(obj(batch[0], "sender"), "external_id") != "peer-account" || str(obj(batch[2], "sender"), "external_id") != "owner-account" || !boolean(obj(batch[2], "sender"), "is_user") || str(batch[2], "direction") != "OUTGOING" {
						t.Error("provider senders lost", batch)
					}
					evidence := func(ids ...string) []M {
						out := []M{}
						for _, messageID := range ids {
							index := map[string]int{"m1": 0, "m2": 1, "m3": 2, "m4": 3}[messageID]
							out = append(out, M{"message_id": messageID, "quote": bodies[index]})
						}
						return out
					}
					invalid := copyMap(candidate)
					invalid["title"] = "Не принимать неизвестный ID источника"
					assignment := M{"delegation_id": "", "title": "Подготовить сводку", "description": "Сводка с вымышленными итогами.", "expected_result": "Нейтральная сводка", "assignee_name": "Вымышленный Исполнитель", "assignee_email": "report@example.test", "evidence": bodies[2], "is_new": true, "status": "ASSIGNED", "due_at": nil, "confidence": 0.99}
					writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"summary": "Общее резюме вымышленной переписки.", "tasks": []M{{"message_ids": []string{"m1", "m2"}, "evidence": evidence("m1", "m2"), "task": candidate}, {"message_ids": []string{"m1", "foreign-id"}, "evidence": evidence("m1"), "task": invalid}}, "delegations": []M{{"message_ids": []string{"m3", "m4"}, "evidence": evidence("m3", "m4"), "delegation": assignment}}}))}})
				} else {
					if len(batch) != 1 || str(batch[0], "message_id") != "m5" || len(workflowRecords(input["context_messages"])) != 4 {
						t.Error("new batch mixed with old context", input)
					}
					// A source from old context cannot be used for a new result in this batch.
					candidate["title"] = "Не принимать старый контекст как новый источник"
					writeJSON(w, 200, M{"message": M{"content": string(workflowJSON(M{"summary": "Резюме с новым комментарием.", "tasks": []M{{"message_ids": []string{"m1"}, "evidence": []M{{"message_id": "m1", "quote": bodies[0]}}, "task": candidate}}}))}})
				}
			}))
			defer up.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{"base_url": up.URL, "model": "synthetic-batches"}, "identity": M{"names": []string{"Вымышленный Пользователь"}}}}, 200)
			status("synthetic_batch_busy_01", "BUSY")
			signedPluginCall(t, s, id, secret, "synthetic_batch_messages_01", M{"messages": messages}, 202)
			status("synthetic_batch_done_01", "OK")
			if !s.processThreadTopics(t.Context()) || calls != 1 {
				t.Fatal("batch not processed once", calls)
			}
			policyJob(t, s, func(q *request) {
				original := q.one("SELECT direction,participants FROM communication_events WHERE source_id=$1 AND external_id='m3'", source)
				if original["direction"] != "INTERNAL" || str(conversationSender("", workflowRecords(original["participants"])), "external_id") != "owner-account" {
					t.Fatal("source sender or direction overwritten")
				}
				tasks := q.rows("SELECT * FROM tasks")
				assignments := q.rows("SELECT * FROM delegations")
				if len(tasks) != 1 || len(assignments) != 1 {
					t.Fatal("wrong extracted actions", len(tasks), len(assignments))
				}
				detail := call(t, s, "GET", "/api/v1/tasks/"+str(tasks[0], "id"), nil, 200).(map[string]any)
				refs := workflowRecords(M(detail["task"].(map[string]any))["source_messages"])
				if len(refs) != 2 || str(refs[0], "message_id") != "m1" || str(refs[1], "message_id") != "m2" {
					t.Fatal("task lost source-message IDs", refs)
				}
				assignment := M(call(t, s, "GET", "/api/v1/delegations/"+str(assignments[0], "id"), nil, 200).(map[string]any))
				refs = workflowRecords(assignment["source_messages"])
				if len(refs) != 2 || str(refs[0], "message_id") != "m3" || str(refs[1], "message_id") != "m4" {
					t.Fatal("assignment lost source-message IDs", refs)
				}
			})
			message := M{"external_id": "m5", "thread_external_id": thread, "sender": M{"name": "Вымышленный Руководитель", "external_id": "peer-account"}, "body": "Новый вымышленный комментарий.", "occurred_at": added.Add(time.Minute).Format(time.RFC3339)}
			status("synthetic_batch_busy_02", "BUSY")
			signedPluginCall(t, s, id, secret, "synthetic_batch_messages_02", M{"messages": []M{message}}, 202)
			status("synthetic_batch_done_02", "OK")
			if !s.processThreadTopics(t.Context()) || calls != 2 || s.processThreadTopics(t.Context()) {
				t.Fatal("new batch did not use same mechanism", calls)
			}
			message["body"] = "Изменённый вымышленный комментарий."
			status("synthetic_batch_busy_03", "BUSY")
			signedPluginCall(t, s, id, secret, "synthetic_batch_messages_03", M{"messages": []M{message}}, 202)
			status("synthetic_batch_done_03", "OK")
			if !s.processThreadTopics(t.Context()) || calls != 3 || s.processThreadTopics(t.Context()) {
				t.Fatal("changed message batch was dropped or replayed", calls)
			}

			policyJob(t, s, func(q *request) {
				if len(q.rows("SELECT * FROM tasks")) != 1 || len(q.rows("SELECT * FROM delegations")) != 1 || len(q.rows("SELECT * FROM conversation_action_sources")) != 4 {
					t.Fatal("old context or unknown ID created new provenance")
				}
			})
		})
	}
}

func TestConversationSenderUsesSourceIdentityWithoutMergingNamesakes(t *testing.T) {
	message := M{"author": "Original source label", "sender": M{"name": "Вымышленный Участник", "external_id": "actual-peer"}, "participants": []M{{"name": "Вымышленный Участник", "external_id": "other-peer", "role": "from"}, {"name": "Вымышленный Получатель", "external_id": "recipient", "role": "to"}}}
	normalizeConversationSender(message)
	people := workflowRecords(message["participants"])
	sender := conversationSender(str(message, "author"), people)
	if str(sender, "external_id") != "actual-peer" || message["author"] != "Original source label" {
		t.Fatal("sender was guessed or original author changed", sender)
	}
	found := false
	for _, person := range people {
		if str(person, "external_id") == "other-peer" {
			found = true
			if str(person, "role") == "from" {
				t.Fatal("namesake was made sender")
			}
		}
	}
	if !found {
		t.Fatal("namesake identity lost")
	}
	ambiguous := conversationSender("Original ambiguous label", []M{{"name": "One", "role": "from"}, {"name": "Two", "role": "from"}})
	if !boolean(ambiguous, "ambiguous") {
		t.Fatal("ambiguous legacy senders guessed")
	}
}
