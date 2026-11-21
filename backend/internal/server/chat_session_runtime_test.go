package server

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
)

// Native session turns are supported for requests created before the pipeline
// switch. Exercise that compatibility route using its persisted checkpoint.
func admitPersistedNativeChat(t *testing.T, s *Server, turn M) {
	t.Helper()
	if !s.processChat(context.WithValue(t.Context(), workflowQueueKey{}, chatWorkflowQueue)) {
		t.Fatal("chat request was not admitted")
	}
	policyJob(t, s, func(q *request) {
		run := q.wfOne(`SELECT id FROM wf_runs WHERE object_type='chat' AND object_id=$1 AND parent_id IS NULL`, turn["id"])
		root := q.wfOne(`SELECT id FROM wf_steps WHERE run_id=$1 AND node_id='step-0'`, run["id"])
		if !validUUID(str(root, "id")) {
			t.Fatal("queued chat has no workflow trigger")
		}
		q.wfExec(`UPDATE wf_steps SET input=jsonb_set(input,'{context,session_turn}','{"round":0}'::jsonb) WHERE id=$1`, root["id"])
	})
}

func TestChatSessionResumesWithCommittedToolResult(t *testing.T) {
	testChatSessionNativeRounds(t, false)
}

func TestChatSessionEndsRepeatedSearchWithTextOnlyRound(t *testing.T) {
	testChatSessionNativeRounds(t, true)
}

func TestChatSessionRecoversFromInvalidNativeRound(t *testing.T) {
	for _, mode := range []string{"call-count", "argument-size", "final-markup"} {
		t.Run(mode, func(t *testing.T) {
			s := testServer(t)
			const answer = "Продолжил по сохранённым данным."
			name := chatToolWireName("core.chat_context.read")
			var rounds atomic.Int32
			model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var payload M
				if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
					t.Error(err)
					w.WriteHeader(http.StatusBadRequest)
					return
				}
				w.Header().Set("Content-Type", "text/event-stream")
				send := func(delta M, finish string) {
					fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": delta, "finish_reason": finish}}}))
				}
				tool := func(index int, arguments string) {
					send(M{"tool_calls": []M{{"index": index, "id": fmt.Sprintf("read_%d", index), "function": M{"name": name, "arguments": arguments}}}}, "")
				}
				round := rounds.Add(1)
				switch {
				case round == 1, mode == "final-markup" && round <= 3:
					if mode == "argument-size" {
						chunk := strings.Repeat("a", 1<<20)
						for range 9 {
							tool(0, chunk)
						}
					} else {
						for i := range 9 {
							tool(i, fmt.Sprintf(`{"id":"%s","path":"/items/%d","revision":1}`, newID(), i))
						}
					}
					send(M{}, "tool_calls")
				case mode == "final-markup":
					messages := workflowRecords(payload["messages"])
					if len(workflowRecords(payload["tools"])) != 0 || len(messages) != 2 || messages[1]["role"] != "user" {
						t.Error("repeated violations must end with a text-only round")
					}
					if round == 4 {
						send(M{"content": "<tool_ca"}, "")
						send(M{"content": "ll>\n<function=" + name + ">\n</function>\n</tool_call>"}, "stop")
					} else {
						send(M{"content": answer}, "stop")
					}
				default:
					messages := workflowRecords(payload["messages"])
					if got := str(messages[1], "content"); !strings.Contains(got, "invalid_call") || !strings.Contains(got, "не запущен") {
						t.Error("model did not receive a correction for the discarded round")
					}
					send(M{"content": answer}, "stop")
				}
				fmt.Fprint(w, "data: [DONE]\n\n")
			}))
			defer model.Close()
			call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{
				"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-native-tools",
			}}}, 200)
			session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
			turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Проверь учебную подборку."}, 202).(map[string]any))
			admitPersistedNativeChat(t, s, turn)
			pumpToolWorkflow(t, s, 16)
			result := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
			wantAnswer, wantRounds := answer, int32(2)
			if mode == "final-markup" {
				wantRounds = 5
			}
			if result["status"] != "COMPLETED" || result["answer"] != wantAnswer || rounds.Load() != wantRounds {
				t.Fatalf("expected completed turn in %d rounds, got %v after %d rounds, answer %q", wantRounds, result["status"], rounds.Load(), str(result, "answer"))
			}
			policyJob(t, s, func(q *request) {
				if row := q.wfOne(`SELECT count(*) AS n FROM wf_runs WHERE object_type='chat' AND object_id=$1 AND parent_id IS NOT NULL`, turn["id"]); num(row, "n") != 0 {
					t.Fatal("part of a rejected round was executed")
				}
			})
		})
	}
}

func TestChatModelKeepsRejectedWorkingData(t *testing.T) {
	rows := []M{
		{"tool_id": "core.chat_context.save", "status": "FAILED", "arguments": M{"value": M{"unexpected": "учебное поле"}}, "error": "unknown field"},
		{"tool_id": "core.chat_context.patch", "status": "invalid_call", "arguments": M{"operations": []M{{"op": "add", "path": "/x", "value": "учебная правка"}}}, "error": "missing revision"},
	}
	got := chatModelObservations(rows)
	for i, row := range got {
		if !strings.Contains(string(workflowJSON(row["arguments"])), "учебн") || obj(row, "arguments")["stored_in_context"] != nil || row["error"] != rows[i]["error"] {
			t.Errorf("rejected arguments were replaced with a saved reference: %v", row)
		}
	}
	rows[0]["arguments"] = M{"title": "Учебная запись", "value": M{"content": strings.Repeat("large draft ", 3000)}}
	large := chatModelObservations(rows, 8192)[0]
	if args := obj(large, "arguments"); args["value"] != nil || args["stored_in_context"] != nil || !boolean(large, "arguments_omitted") || args["title"] != "Учебная запись" {
		t.Fatal("oversized rejected input did not retain an honest summary")
	}
}

func TestChatModelKeepsWorkingListReferences(t *testing.T) {
	id := newID()
	items := []M{{"id": id, "title": "Учебный макет", "revision": 2,
		"overview": M{"primary_collection": "/pages", "pages_count": 10, "details": strings.Repeat("large detail ", 3000)}}}
	row := M{"tool_id": "core.chat_context.list", "status": "COMPLETED", "run_id": newID(), "result": M{"items": items, "next_offset": 25}}
	result := obj(chatModelObservations([]M{row}, 8192)[0], "result")
	refs := workflowRecords(result["items"])
	if len(refs) != 1 || refs[0]["id"] != id || num(refs[0], "revision") != 2 || num(result, "next_offset") != 25 ||
		str(obj(refs[0], "overview"), "primary_collection") != "/pages" || obj(refs[0], "overview")["details"] != nil {
		t.Fatal("compaction discarded working record references instead of redundant details", result)
	}
}

func testChatSessionNativeRounds(t *testing.T, repeatedSearch bool) {
	t.Helper()
	s := testServer(t)
	const query = "Проверь, какие навыки доступны Секретарю."
	const answer = "Проверил список доступных навыков."
	var modelCalls atomic.Int32
	model := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload M
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			http.Error(w, "invalid fixture payload", http.StatusBadRequest)
			return
		}
		const name = "skills_search"
		round := modelCalls.Add(1)
		id := fmt.Sprintf("fixture_call_%d", round)
		finalOnly := repeatedSearch && round == 4
		tools := workflowRecords(payload["tools"])
		if finalOnly && len(tools) != 0 {
			t.Error("the final round must have no callable tools")
		}
		if payload["response_format"] != nil || !boolean(payload, "stream") ||
			!finalOnly && !slices.ContainsFunc(tools, func(item M) bool {
				function := obj(item, "function")
				return str(function, "name") == name && slices.Contains(stringsArray(obj(function, "parameters")["required"]), "query")
			}) {
			t.Error("expected the actual function schema in the provider's tools field")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		send := func(delta M, finish string) {
			fmt.Fprintf(w, "data: %s\n\n", workflowJSON(M{"choices": []M{{"delta": delta, "finish_reason": finish}}}))
			w.(http.Flusher).Flush()
		}
		if finalOnly {
			messages := workflowRecords(payload["messages"])
			var context M
			last := messages[len(messages)-1]
			if last["role"] != "user" || json.Unmarshal([]byte(str(last, "content")), &context) != nil ||
				!slices.ContainsFunc(workflowRecords(context["observations"]), func(row M) bool {
					return row["tool_id"] == "core.skills.search" && row["status"] == "COMPLETED"
				}) {
				t.Error("the text-only round must receive the completed search as context")
			}
		} else if round > 1 {
			messages := workflowRecords(payload["messages"])
			last := messages[len(messages)-1]
			assistant := workflowRecords(messages[len(messages)-2]["tool_calls"])
			var result M
			previousID := fmt.Sprintf("fixture_call_%d", round-1)
			want := "COMPLETED"
			if round > 2 {
				want = "invalid_call"
			}
			if len(assistant) != 1 || assistant[0]["id"] != previousID || last["role"] != "tool" || last["tool_call_id"] != previousID ||
				json.Unmarshal([]byte(str(last, "content")), &result) != nil || result["status"] != want {
				t.Error("expected the durable tool result paired with its original call ID")
			}
		}
		if round == 1 || repeatedSearch && !finalOnly && round < 4 {
			send(M{"tool_calls": []M{{"index": 0, "id": id, "type": "function", "function": M{"name": name, "arguments": `{"query":`}}}}, "")
			send(M{"tool_calls": []M{{"index": 0, "function": M{"arguments": `"учебный навык"}`}}}}, "")
			send(M{}, "tool_calls")
		} else {
			send(M{"content": answer}, "stop")
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(model.Close)
	call(t, s, "PUT", "/api/v1/admin/settings", M{"settings": M{"llm": M{
		"provider": "openai_compatible", "base_url": model.URL, "model": "synthetic-native-tools", "context_length": 131072,
	}}}, 200)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": query}, 202).(map[string]any))
	admitPersistedNativeChat(t, s, turn)
	restarted := New(s.Pool, s.Config, s.Version)
	pumpToolWorkflow(t, restarted, 16)
	result := M(call(t, restarted, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	wantRounds := int32(2)
	if repeatedSearch {
		wantRounds = 4
		policyJob(t, restarted, func(q *request) {
			rows := q.wfOne(`SELECT count(*) AS n FROM wf_runs WHERE object_type='chat' AND object_id=$1 AND parent_id IS NOT NULL`, turn["id"])
			if num(rows, "n") != 1 {
				t.Fatal("an identical search started more than once")
			}
		})
	}
	if result["status"] != "COMPLETED" || result["answer"] != answer || modelCalls.Load() != wantRounds {
		t.Fatalf("expected completed turn in %d model calls, got %v, %q, %d", wantRounds, result["status"], str(result, "answer"), modelCalls.Load())
	}
}
