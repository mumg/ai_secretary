package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectTreeScopesAndMoves(t *testing.T) {
	s := testServer(t)
	create := func(name string, parent any) M {
		return M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": name, "parent_id": parent}, 201).(map[string]any))
	}
	root := create("Example tree", nil)
	other := create("Other tree", nil)
	child := create("Documents", root["id"])
	create("Documents", other["id"])
	call(t, s, "POST", "/api/v1/admin/tags", M{"name": "DOCUMENTS", "parent_id": root["id"]}, 409)
	leaf := child
	for i := 0; i < 70; i++ {
		leaf = create(fmt.Sprintf("Level %d", i), leaf["id"])
	}
	if num(leaf, "depth") != 71 || !strings.HasPrefix(str(leaf, "path"), "Example tree / Documents / ") {
		t.Fatal("tree depth/path", leaf)
	}
	call(t, s, "PUT", "/api/v1/admin/tags/"+str(root, "id"), M{"name": "Example tree", "parent_id": leaf["id"]}, 422)
	call(t, s, "PUT", "/api/v1/admin/tags/"+str(root, "id"), M{"name": "Example tree", "parent_id": root["id"]}, 422)
	call(t, s, "DELETE", "/api/v1/admin/tags/"+str(root, "id"), nil, 409)
	for _, project := range []any{leaf["id"], other["id"], nil} {
		call(t, s, "POST", "/api/v1/memory", M{"title": "Sample memory", "content": "cobalt reference", "project_id": project}, 201)
	}
	page := call(t, s, "GET", "/api/v1/memory?project_id="+str(root, "id"), nil, 200).(map[string]any)
	if len(page["items"].([]any)) != 1 || page["items"].([]any)[0].(map[string]any)["project_id"] != leaf["id"] {
		t.Fatal("memory leaked or missing", page)
	}
	ragJob(t, s, func(q *request) {
		if len(q.projectSubtree([]string{str(root, "id"), str(child, "id")})) != 72 {
			t.Fatal("subtree duplicate/depth")
		}
		if len(q.ragActiveMemory([]string{str(root, "id")}, false)) != 2 {
			t.Fatal("active memory scope")
		}
		// The AI tools must use the same deep scope, not just direct children.
		for _, scope := range []struct {
			args  M
			count int
		}{{M{"query": "cobalt"}, 2}, {M{"query": "cobalt", "scope": "common"}, 1}} {
			env := M{"original": M{"tag_ids": []any{root["id"]}}, "context": M{}}
			q.workflowMemoryTool(workflowNode{Type: "core.memory.search", Parameters: scope.args}, env, M{}, M{})
			result := obj(obj(env, "context"), "tool_result")
			items := workflowRecords(result["items"])
			if len(items) != scope.count {
				t.Fatal("chat memory recursive scope", result)
			}
			for _, item := range items {
				if item["project_id"] != nil && item["project_id"] != leaf["id"] {
					t.Fatal("unrelated branch leaked", item)
				}
			}
			described := obj(result, "scope")
			if scope.args["scope"] == "common" {
				if boolean(described, "includes_descendants") || len(stringsArray(described["project_ids"])) != 0 {
					t.Fatal("common-only scope misrepresented", described)
				}
			} else if !boolean(described, "includes_descendants") || len(stringsArray(described["project_ids"])) != 72 || len(stringsArray(described["selected_project_ids"])) != 1 {
				t.Fatal("recursive scope missing from tool result", described)
			}
		}
		for _, commonOnly := range []bool{false, true} {
			args := M{"query": "cobalt"}
			if commonOnly {
				args["scope"] = "common"
			}
			env := M{"original": M{"tag_ids": []any{}, "all_projects": false}, "context": M{}}
			q.workflowMemoryTool(workflowNode{Type: "core.memory.search", Parameters: args}, env, M{}, M{})
			result := obj(obj(env, "context"), "tool_result")
			expected := 3
			if commonOnly {
				expected = 1
			}
			if len(workflowRecords(result["items"])) != expected || boolean(obj(result, "scope"), "all_projects") == commonOnly {
				t.Fatal("root search/common-memory filter", result)
			}
		}
		q.ragReconcile()
		where, args := q.ragScope([]string{str(root, "id")}, false)
		rows := q.rows("SELECT d.* FROM rag_documents d WHERE "+where, args...)
		if len(rows) != 2 {
			t.Fatal("RAG scope", rows)
		}
	})
	chat := call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Example question", "tag_ids": []any{root["id"]}}, 202).(map[string]any)
	call(t, s, "PUT", "/api/v1/admin/tags/"+str(child, "id"), M{"name": "Moved documents", "parent_id": other["id"]}, 200)
	page = call(t, s, "GET", "/api/v1/memory?project_id="+str(root, "id"), nil, 200).(map[string]any)
	if len(page["items"].([]any)) != 0 {
		t.Fatal("memory stayed in old branch")
	}
	ragJob(t, s, func(q *request) {
		if boolean(q.get("chat_requests", chat["id"]), "context_valid") {
			t.Fatal("old chat context not invalidated")
		}
	})
}

func TestFolderSourcesBrowseIndexAndLifecycle(t *testing.T) {
	s := testServer(t)
	fakeRAGEmbed(t)
	dir := t.TempDir()
	a := filepath.Join(dir, "Sample A")
	b := filepath.Join(dir, "Sample B")
	for _, path := range []string{a, b, filepath.Join(dir, ".hidden")} {
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(a, "guide.md"), []byte("cobalt folder document"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(a, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	listing := call(t, s, "GET", "/api/v1/admin/folders/browse?path="+url.QueryEscape(dir), nil, 200).(map[string]any)
	if len(listing["items"].([]any)) != 2 {
		t.Fatal("directory listing", listing)
	}
	call(t, s, "GET", "/api/v1/admin/folders/browse?path=relative", nil, 422)
	root := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Example root"}, 201).(map[string]any)
	child := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Example child", "parent_id": root["id"]}, 201).(map[string]any)
	payload := M{"id": "folder_sample", "label": "Sample folder", "source_type": "folder", "settings": M{"root": a}, "tag_ids": []any{child["id"]}}
	source := call(t, s, "POST", "/api/v1/admin/sources", payload, 201).(map[string]any)
	folder := obj(source, "folder")
	if folder["project_id"] != child["id"] {
		t.Fatal("folder not linked", source)
	}
	duplicate := M{"id": "duplicate", "label": "Alias", "source_type": "folder", "settings": M{"root": filepath.Join(dir, "alias")}}
	call(t, s, "POST", "/api/v1/admin/sources", duplicate, 409)
	legacy := call(t, s, "POST", "/api/v1/rag/folders", M{"label": "Legacy folder", "root": b}, 201).(map[string]any)
	sources := call(t, s, "GET", "/api/v1/admin/sources", nil, 200).([]any)
	if len(sources) != 2 {
		t.Fatal("legacy folder not promoted to source", sources)
	}
	for i := 0; i < 2; i++ {
		s.processRAGFolder(context.Background())
	}
	ragJob(t, s, func(q *request) {
		doc := q.one("SELECT * FROM rag_documents WHERE folder_id=$1", folder["id"])
		if doc["source_id"] != "folder_sample" {
			t.Fatal("missing source provenance")
		}
		for _, scope := range []struct {
			ids   []string
			count int
		}{{[]string{str(root, "id")}, 1}, {nil, 0}} {
			where, args := q.ragScope(scope.ids, false)
			if len(q.rows("SELECT d.id FROM rag_documents d WHERE "+where, args...)) != scope.count {
				t.Fatal("folder scope")
			}
		}
	})
	payload["enabled"] = false
	call(t, s, "PUT", "/api/v1/admin/sources/folder_sample", payload, 200)
	ragJob(t, s, func(q *request) {
		if boolean(q.one("SELECT * FROM rag_folders WHERE id=$1", folder["id"]), "enabled") {
			t.Fatal("folder not paused")
		}
	})
	call(t, s, "PATCH", "/api/v1/rag/folders/"+str(folder, "id"), M{"enabled": true, "project_id": nil}, 200)
	sources = call(t, s, "GET", "/api/v1/admin/sources", nil, 200).([]any)
	for _, value := range sources {
		row := value.(map[string]any)
		if row["id"] == "folder_sample" && (!boolean(row, "enabled") || len(row["tags"].([]any)) != 0) {
			t.Fatal("legacy update did not sync source", row)
		}
	}
	call(t, s, "DELETE", "/api/v1/admin/sources/folder_sample", nil, 204)
	call(t, s, "DELETE", "/api/v1/rag/folders/"+str(legacy, "id"), nil, 204)
	if _, err := os.Stat(filepath.Join(a, "guide.md")); err != nil {
		t.Fatal("original file removed", err)
	}
	ragJob(t, s, func(q *request) {
		if len(q.rows("SELECT id FROM rag_documents"))+len(q.rows("SELECT id FROM rag_folders"))+len(q.rows("SELECT id FROM communication_sources")) != 0 {
			t.Fatal("orphan index/source")
		}
	})
}

func TestConcurrentProjectMovesCannotCreateCycle(t *testing.T) {
	s := testServer(t)
	first := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "First example"}, 201).(map[string]any)
	second := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Second example"}, 201).(map[string]any)
	start := make(chan struct{})
	codes := make(chan int, 2)
	for _, pair := range [][2]M{{first, second}, {second, first}} {
		go func(project, parent M) {
			<-start
			body, _ := json.Marshal(M{"name": project["name"], "parent_id": parent["id"]})
			req := httptest.NewRequest("PUT", "/api/v1/admin/tags/"+str(project, "id"), bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			s.ServeHTTP(response, req)
			codes <- response.Code
		}(pair[0], pair[1])
	}
	close(start)
	a, b := <-codes, <-codes
	if !((a == 200 && b == 422) || (a == 422 && b == 200)) {
		t.Fatalf("concurrent move statuses %d, %d", a, b)
	}
	rows := call(t, s, "GET", "/api/v1/admin/tags", nil, 200).([]any)
	if len(rows) != 2 {
		t.Fatal("projects disappeared from tree", rows)
	}
}
