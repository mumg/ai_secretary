package server

import (
	"context"
	"fmt"
	"testing"
)

func TestPluginDocumentSnapshotsPreservePartialScansAndIsolateSources(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	sources := map[string]M{}
	for _, id := range []string{"docs_a", "docs_b"} {
		sources[id] = M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": id, "label": "Synthetic documents", "permissions": []string{pluginDocumentWrite}}, 201).(map[string]any))
	}
	nonce := 0
	send := func(id, scan, action string, doc M, status int) M {
		t.Helper()
		nonce++
		return M(signedPluginPathCall(t, s, id, str(sources[id], "secret"), fmt.Sprintf("doc_sync_nonce_%08d", nonce), "documents:sync", M{"scan_id": scan, "action": action, "document": doc}, status))
	}
	doc := func(id, version, content string) M {
		return M{"id": id, "version": version, "title": "Synthetic guide", "content": content, "url": "https://wiki.example.test/pages/42", "updated_at": "2026-01-01T00:00:00Z"}
	}
	count := func(id string) int {
		t.Helper()
		var n int
		if err := s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM rag_documents WHERE kind='plugin' AND source_id=$1", sources[id]["source_id"]).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	first, second, third := newID(), newID(), newID()
	send("docs_a", first, "begin", nil, 200)
	send("docs_a", first, "put", doc("page:1", "1", "cobalt sample"), 200)
	send("docs_a", first, "put", doc("page:2", "1", "old sample"), 200)
	send("docs_a", first, "finish", nil, 200)
	send("docs_a", first, "finish", nil, 200)
	send("docs_b", second, "begin", nil, 200)
	send("docs_b", second, "put", doc("page:1", "1", "independent sample"), 200)
	send("docs_b", second, "finish", nil, 200)
	if count("docs_a") != 2 || count("docs_b") != 1 {
		t.Fatal("source ownership lost")
	}
	send("docs_a", third, "begin", nil, 200)
	if send("docs_a", third, "touch", M{"id": "page:1", "version": "1"}, 200)["unchanged"] != true {
		t.Fatal("unchanged document was not reused")
	}
	if count("docs_a") != 2 {
		t.Fatal("unfinished scan removed unseen data")
	}
	send("docs_a", third, "put", doc("page:1", "2", "amber revised sample"), 200)
	send("docs_a", first, "finish", nil, 409)
	send("docs_a", third, "finish", nil, 200)
	if count("docs_a") != 1 || count("docs_b") != 1 {
		t.Fatal("snapshot cleanup crossed source boundaries")
	}
	var content, state string
	if err := s.Pool.QueryRow(context.Background(), "SELECT content,state FROM rag_documents WHERE kind='plugin' AND origin_id='docs_a:page:1'").Scan(&content, &state); err != nil || content != "amber revised sample" || state != "PENDING" {
		t.Fatal(content, state, err)
	}
	current := newID()
	send("docs_a", current, "begin", nil, 200)
	if err := writePluginConfig(s.pluginSettingsPath("docs_a"), map[string]string{"scope": "changed"}); err != nil {
		t.Fatal(err)
	}
	send("docs_a", current, "finish", nil, 409)
	if count("docs_a") != 1 {
		t.Fatal("changed configuration deleted the index")
	}
	current = newID()
	send("docs_a", current, "begin", nil, 200)
	send("docs_a", current, "remove", M{"id": "page:1"}, 200)
	if count("docs_a") != 0 || count("docs_b") != 1 {
		t.Fatal("explicit removal crossed source boundaries")
	}
	call(t, s, "POST", "/api/v1/admin/plugins/docs_a/disable", M{}, 200)
	send("docs_a", current, "put", doc("page:9", "1", "blocked"), 403)
}

func TestPluginDocumentIndexUsesProjectScopeAndAdapterState(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	p := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "indexed_docs", "label": "Synthetic wiki", "permissions": []string{pluginDocumentWrite}}, 201).(map[string]any))
	tag := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic project"}, 201).(map[string]any)
	call(t, s, "PUT", "/api/v1/admin/plugins/indexed_docs/projects", M{"tag_ids": []any{tag["id"]}}, 200)
	scan := newID()
	signedPluginPathCall(t, s, "indexed_docs", str(p, "secret"), "index_doc_nonce_0001", "documents:sync", M{"scan_id": scan, "action": "begin"}, 200)
	signedPluginPathCall(t, s, "indexed_docs", str(p, "secret"), "index_doc_nonce_0002", "documents:sync", M{"scan_id": scan, "action": "put", "document": M{"id": "42", "version": "1", "title": "Synthetic document", "content": "cobalt knowledge sample", "url": "https://wiki.example.test/pages/42", "updated_at": "2026-01-01T00:00:00Z", "source_id": "forged"}}, 200)
	if !s.processRAG(context.Background()) {
		t.Fatal("document was not indexed")
	}
	search := func(tags []any) int {
		return len(call(t, s, "POST", "/api/v1/rag/search", M{"query": "cobalt", "project_ids": tags}, 200).(map[string]any)["items"].([]any))
	}
	if search([]any{}) != 0 || search([]any{tag["id"]}) != 1 {
		t.Fatal("project scope lost")
	}
	a := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "doc_adapter", "label": "Synthetic adapter", "permissions": []string{"resources.read"}}, 201).(map[string]any)
	_, err := s.Pool.Exec(context.Background(), "UPDATE plugin_installations SET is_adapter=true,enabled=false WHERE id=$1", a["id"])
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Pool.Exec(context.Background(), "UPDATE plugin_installations SET adapter_id=$1 WHERE id='indexed_docs'", a["id"])
	if err != nil {
		t.Fatal(err)
	}
	if search([]any{tag["id"]}) != 0 {
		t.Fatal("disabled adapter remains searchable")
	}
	signedPluginPathCall(t, s, "doc_adapter", str(a, "secret"), "index_doc_nonce_0003", "documents:sync", M{"scan_id": newID(), "action": "begin"}, 403)
}
