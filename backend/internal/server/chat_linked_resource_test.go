package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestChatConfluenceURLReadsPluginBeforeArchive(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	archive := filepath.Join(t.TempDir(), "confluence.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/confluence/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, output)
	}
	uploadSourcePluginPackage(t, s, must(os.ReadFile(archive)), 201)
	source := call(t, s, "POST", "/api/v1/admin/plugins/confluence_resources/sources", M{"capability_id": "pages", "label": "Synthetic wiki"}, 201).(map[string]any)
	id := str(source, "id")
	endpoint := "/api/v1/admin/plugins/" + id
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"base_url": "https://wiki.example.test", "auth_type": "pat", "personal_token": "synthetic-token"}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	url := "https://wiki.example.test/pages/viewpage.action?pageId=420042"
	query := "Проанализируй страницу " + url + ": нужно понять архитектуру учебной системы."
	toolID := id + ":read_page"
	policyJob(t, s, func(q *request) {
		catalog := q.toolCatalog()
		linked := q.chatLinkedResourceTools(query, catalog)
		if len(linked) != 1 || linked[0]["id"] != toolID || boolean(linked[0], "side_effects") {
			t.Fatal("configured connection has no matching read-only tool", linked)
		}
		if len(q.chatLinkedResourceTools("https://other.example.test/pages/viewpage.action?pageId=420042", catalog)) != 0 {
			t.Fatal("foreign URL selected connection")
		}
		catalog = append(catalog, M{"id": "synthetic.large", "description": strings.Repeat("Unrelated catalog entry. ", 10000)})
		found := false
		for _, tool := range chatAvailableTools(catalog, linked) {
			found = found || tool["id"] == toolID
		}
		if !found {
			t.Fatal("linked page reader hidden by large catalog")
		}
	})
	decisions := 0
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			// Reproduce the original wrong routing; the server must still use
			// the declared connection rather than an empty local archive.
			return M{"category": "search"}
		}
		if input["candidates"] != nil || input["workflow_inventory"] != nil {
			t.Error("page analysis entered archive search or changed workflows")
		}
		decisions++
		if decisions == 1 {
			found := false
			for _, tool := range workflowRecords(input["tools"]) {
				found = found || tool["id"] == toolID
			}
			if !found {
				t.Error("reader contract missing from model input")
			}
			return M{"action": "call", "tool_id": toolID, "arguments": M{"url": url}}
		}
		observations := workflowRecords(input["observations"])
		if len(observations) != 1 || observations[0]["tool_id"] != toolID || !strings.Contains(string(workflowJSON(observations)), "Компоненты связаны очередью") {
			t.Error("answer missing actual page content", observations)
		}
		return M{"action": "answer", "answer": "Компоненты связаны очередью. Источник: " + url}
	})
	turn := call(t, s, "POST", "/api/v1/chat/requests", M{"query": query}, 202).(map[string]any)
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 12)
	var encrypted string
	check(s.Pool.QueryRow(context.Background(), "SELECT secret_encrypted FROM plugin_installations WHERE id=$1", id).Scan(&encrypted))
	secret := must(s.Config.Decrypt(encrypted))
	claim := signedPluginPathCall(t, s, id, secret, "synthetic_page_claim_0001", "workflow:component-claim", M{}, 200)
	step := obj(claim, "step")
	if step["component"] != toolID || obj(step, "parameters")["url"] != url {
		t.Fatal("page read not dispatched to configured plugin", step)
	}
	output := workflowClone(obj(step, "input"))
	obj(output, "context")["tool_result"] = M{"status": "available", "url": url, "version": "7", "content": "Компоненты связаны очередью.", "has_more": false}
	signedPluginPathCall(t, s, id, secret, "synthetic_page_complete_0001", "workflow:component-complete", M{"step_id": step["id"], "lease_token": step["lease_token"], "output": output, "outputs": []int{0}}, 200)
	pumpToolWorkflow(t, s, 20)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || !strings.Contains(str(row, "answer"), "Компоненты связаны очередью") || decisions != 2 {
		t.Fatal("page analysis did not complete from plugin content", row["status"], row["error"], decisions)
	}
	call(t, s, "POST", endpoint+"/disable", M{}, 200)
	policyJob(t, s, func(q *request) {
		if len(q.chatLinkedResourceTools(query, q.toolCatalog())) != 0 {
			t.Fatal("disabled page reader still available")
		}
	})
}
