package server

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func uploadChatFixture(t *testing.T, s *Server, session, name, content string) M {
	t.Helper()
	r := httptest.NewRequest("POST", "/api/v1/chat/sessions/"+session+"/files?filename="+name, bytes.NewBufferString(content))
	r.Header.Set("Content-Type", "application/octet-stream")
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var result M
	check(json.Unmarshal(w.Body.Bytes(), &result))
	return result
}

func TestStructuredTextAttachmentsAreReadAsLiteralUTF8(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	for _, name := range []string{"model.yaml", "model.YML", "schema.json"} {
		// Tags and invalid document syntax remain literal data, not executable input.
		text := "имя: !custom значение\nключ: [незавершённый"
		file := uploadChatFixture(t, s, str(session, "id"), name, text)
		if readers := stringsArray(file["read_tools"]); len(readers) != 1 || readers[0] != "core.files.read_text" {
			t.Fatal("Missing text reader", name, readers)
		}
		policyJob(t, s, func(q *request) {
			page := q.hostFileReadText(M{"file_id": file["id"], "limit": 7})
			if page["text"] != string([]rune(text)[:7]) || page["next_offset"] != 7 {
				t.Fatal("Incorrect Unicode page", name, page)
			}
			rest := q.hostFileReadText(M{"file_id": file["id"], "offset": 7})
			if str(page, "text")+str(rest, "text") != text || rest["next_offset"] != nil || boolean(rest, "truncated") {
				t.Fatal("Text changed or truncated", name, rest)
			}
		})
	}
}

func TestChatAttachmentsStayInSessionAndReachToolAgent(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	other := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	file := uploadChatFixture(t, s, str(session, "id"), "overview.txt", "Synthetic source: status is pending.")
	if file["storage_kind"] != "temporary" || file["storage_key"] != nil || len(stringsArray(file["read_tools"])) != 1 {
		t.Fatal(file)
	}
	call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай файл", "session_id": other["id"], "file_ids": []any{file["id"]}}, 404)
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Прочитай файл", "session_id": session["id"], "file_ids": []any{file["id"]}}, 202).(map[string]any))
	if len(workflowRecords(turn["attachments"])) != 1 {
		t.Fatal("Attachment missing from request", turn)
	}
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		files := workflowRecords(input["attached_files"])
		if len(files) != 1 || !strings.HasPrefix(str(files[0], "id"), "ref_") || files[0]["filename"] != file["filename"] || files[0]["download_url"] != file["download_url"] {
			t.Error("File metadata missing from model", input["attached_files"])
		}
		obs := workflowRecords(input["observations"])
		if len(obs) == 0 {
			return M{"action": "call", "tool_id": "core.files.read_text", "arguments": M{"file_id": files[0]["id"]}}
		}
		if str(obj(obs[len(obs)-1], "result"), "text") != "Synthetic source: status is pending." {
			t.Error("File was not actually read", obs)
		}
		return M{"action": "answer", "answer": "Статус ожидает выполнения."}
	})
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 15)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" {
		t.Fatal(row["status"], row["error"])
	}
	followup := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Уточни статус в этом документе", "session_id": session["id"]}, 202).(map[string]any))
	s.processChat(t.Context())
	pumpToolWorkflow(t, s, 15)
	if got := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(followup, "id"), nil, 200).(map[string]any)); got["status"] != "COMPLETED" {
		t.Fatal("Follow-up lost file context", got["status"])
	}
	policyJob(t, s, func(q *request) {
		history := q.chatSessionHistory(M{"session_id": session["id"], "created_at": q.now().AddDate(0, 0, 1), "id": newID()})
		if len(history) == 0 || !bytes.Contains(workflowJSON(history), []byte(str(file, "id"))) {
			t.Error("File reference lost in follow-up history")
		}
	})
}

func TestDesktopFileTransferUsesOnlyLocalCapabilities(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	token := newID()
	dir := filepath.Join(t.TempDir(), "AI-Secretary-transfer-"+token)
	check(os.Mkdir(dir, 0700))
	check(os.WriteFile(filepath.Join(dir, "grant.json"), workflowJSON(M{"token": token}), 0600))
	check(os.WriteFile(filepath.Join(dir, "payload"), []byte("Synthetic local data"), 0600))
	body := M{"directory": dir, "token": token, "filename": "local.txt"}
	invoke := func(route string, body M, remote, origin, site string, status int) M {
		t.Helper()
		r := httptest.NewRequest("POST", "http://127.0.0.1:18000"+route, bytes.NewReader(workflowJSON(body)))
		r.RemoteAddr = remote
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("X-Secretary-Desktop", "files-v1")
		r.Header.Set("Origin", origin)
		r.Header.Set("Sec-Fetch-Site", site)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatal(w.Code, w.Body.String())
		}
		var result M
		check(json.Unmarshal(w.Body.Bytes(), &result))
		return result
	}
	route := "/api/v1/chat/sessions/" + str(session, "id") + "/files"
	invoke(route, body, "192.0.2.4:1234", "", "", 403)
	invoke(route, body, "127.0.0.1:1234", "http://127.0.0.1:18000", "same-origin", 403)
	bad := workflowClone(body)
	bad["token"] = newID()
	invoke(route, bad, "127.0.0.1:1234", "", "", 422)
	file := invoke(route, body, "127.0.0.1:1234", "", "", 201)
	outputToken := newID()
	output := filepath.Join(t.TempDir(), "AI-Secretary-transfer-"+outputToken)
	check(os.Mkdir(output, 0700))
	check(os.WriteFile(filepath.Join(output, "grant.json"), workflowJSON(M{"token": outputToken}), 0600))
	result := invoke("/api/v1/files/"+str(file, "id")+"/open-local", M{"directory": output, "token": outputToken}, "127.0.0.1:1234", "", "", 200)
	data := must(os.ReadFile(filepath.Join(output, str(result, "filename"))))
	if string(data) != "Synthetic local data" || result["storage_key"] != nil {
		t.Fatal("Local open changed bytes or leaked path")
	}
}

func TestChatRetainsSavedFilesAfterContextInvalidation(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	first := chatContextFixture(t, s, "", "Создай учебную схему", true)
	session := str(first, "session_id")
	foreign := chatContextFixture(t, s, "", "Соседний разговор", true)
	var kept M
	policyJob(t, s, func(q *request) {
		kept = q.saveToolFile(M{}, M{"filename": "lesson.txt"}, []byte("local synthetic artifact"), nil, true)
		other := q.saveToolFile(M{}, M{"filename": "other.txt"}, []byte("foreign fixture"), nil, true)
		q.exec("INSERT INTO chat_session_files(session_id,file_id) VALUES($1,$2),($3,$4)", session, kept["id"], foreign["session_id"], other["id"])
		q.exec("UPDATE chat_requests SET context_valid=false,answer='Устаревший вывод из источника' WHERE id=$1", first["id"])
	})
	current := chatContextFixture(t, s, session, "Исправь существующую схему", false)
	policyJob(t, s, func(q *request) {
		if len(q.chatSessionHistory(current)) != 0 {
			t.Fatal("obsolete dialogue was reused")
		}
		files := q.chatSessionSavedFiles(current)
		if len(files) != 1 || files[0]["id"] != kept["id"] {
			t.Fatalf("expected only the file saved in this session: %v", files)
		}
	})
}
