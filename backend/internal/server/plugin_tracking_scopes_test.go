package server

import (
	"context"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func trackingSource(t *testing.T, s *Server, packageName, packageID, capability string) M {
	t.Helper()
	archive := filepath.Join(t.TempDir(), "synthetic.secretary-plugin")
	if output, err := exec.Command("python3", "../../../plugins/"+packageName+"/build_plugin.py", "--output", archive).CombinedOutput(); err != nil {
		t.Fatalf("package: %v %s", err, output)
	}
	raw := must(os.ReadFile(archive))
	uploadSourcePluginPackage(t, s, raw, 201)
	return M(call(t, s, "POST", "/api/v1/admin/plugins/"+packageID+"/sources", M{"label": "Synthetic tracked source", "capability_id": capability}, 201).(map[string]any))
}
func trackingSourceSecret(t *testing.T, s *Server, id string) string {
	t.Helper()
	var encrypted string
	check(s.Pool.QueryRow(context.Background(), `SELECT secret_encrypted FROM plugin_installations WHERE id=$1`, id).Scan(&encrypted))
	return must(s.Config.Decrypt(encrypted))
}
func TestConfluenceMultipleScopesEnforceDocumentProjects(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	projects := []string{}
	for i := 0; i < 3; i++ {
		tag := call(t, s, "POST", "/api/v1/admin/tags", M{"name": fmt.Sprintf("Synthetic project %d", i)}, 201).(map[string]any)
		projects = append(projects, str(tag, "id"))
	}
	source := trackingSource(t, s, "confluence", "confluence_resources", "pages")
	id, endpoint := str(source, "id"), "/api/v1/admin/plugins/"+str(source, "id")
	rows := []confluenceTrackingScope{{"page", "42", "Synthetic page", projects[0]}, {"space", "TEAM", "Synthetic section", projects[1]}}
	settings := M{"base_url": "https://wiki.example.test", "auth_type": "pat", "personal_token": "synthetic-token", "tracking_scopes": string(workflowJSON(rows)), "publish_space_key": "TEAM", "publish_allow_updates": "false"}
	call(t, s, "PUT", endpoint+"/settings", M{"values": settings}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	secret := trackingSourceSecret(t, s, id)
	nonce := 0
	send := func(action string, doc M, status int) {
		nonce++
		signedPluginPathCall(t, s, id, secret, fmt.Sprintf("tracking_document_nonce_%08d", nonce), "documents:sync", M{"scan_id": "11111111-1111-4111-8111-111111111111", "action": action, "document": doc}, status)
	}
	send("begin", nil, 200)
	doc := M{"id": "page:42", "version": "1", "title": "Synthetic document", "content": "Synthetic scoped content", "url": "https://wiki.example.test/pages/viewpage.action?pageId=42", "updated_at": "2026-01-01T00:00:00Z", "scope_ids": []string{"page:42", "space:TEAM"}, "project_ids": []string{projects[2]}}
	send("put", doc, 200)
	visible := func(selected []string, all bool) int {
		result := 0
		policyJob(t, s, func(q *request) {
			where, args := q.ragScope(selected, all)
			result = int(num(q.one("SELECT count(*) AS n FROM rag_documents d WHERE ("+where+") AND cardinality($1::text[])>=0", args...), "n"))
		})
		return result
	}
	if visible(nil, false) != 0 || visible(projects[:1], false) != 1 || visible(projects[1:2], false) != 1 || visible(projects[2:], false) != 0 {
		t.Fatal("document project scopes were not enforced")
	}

	policyJob(t, s, func(q *request) {
		q.ragPutDocument("plugin", "synthetic-legacy-document", str(source, "source_id"), "", "Synthetic legacy document", "Synthetic legacy content", M{})
	})
	rows[0].ProjectID, rows[1].ProjectID = projects[2], projects[2]
	call(t, s, "POST", endpoint+"/configure:start", M{}, 200)
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"tracking_scopes": string(workflowJSON(rows))}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)

	saved := must(readPluginConfig(s.pluginSettingsPath(id)))
	if saved["publish_space_key"] != "TEAM" || saved["publish_allow_updates"] != "false" {
		t.Fatal("legacy publication constraints were lost")
	}
	if visible(projects[:2], false) != 0 || visible(projects[2:], false) != 1 {
		t.Fatal("changing the mapping did not immediately rescope existing documents")
	}
	send("touch", M{"id": "page:42", "version": "1", "scope_ids": []string{"page:42", "space:TEAM"}}, 409)
	call(t, s, "POST", endpoint+"/configure:start", M{}, 200)
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"tracking_scopes": "[]"}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	if visible(nil, true) != 0 {
		t.Fatal("removed scopes exposed documents in common space")
	}
	call(t, s, "POST", endpoint+"/configure:start", M{}, 200)
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"tracking_scopes": "[{\"type\":\"page\",\"id\":\"\",\"project_id\":\"root\"}]"}}, 422)
}
func TestJiraProjectsMapTasksWithoutSourceProjectButton(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	a := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic first project"}, 201).(map[string]any)
	b := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic second project"}, 201).(map[string]any)
	source := trackingSource(t, s, "jira", "jira_resources", "data_center")
	id := str(source, "id")
	endpoint := "/api/v1/admin/plugins/" + id
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"base_url": "https://jira.example.test", "auth_type": "pat", "api_token": "synthetic-token", "project_mappings": string(workflowJSON(M{"TEAM": a["id"]}))}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	secret := trackingSourceSecret(t, s, id)
	body := M{"mode": "assigned_delta", "tasks": []M{{"external_id": "jira:42", "title": "Synthetic Jira task", "status": "NEW", "source_url": "https://jira.example.test/browse/TEAM-42", "source_updated_at": "2026-01-01T00:00:00Z"}}}
	signedPluginPathCall(t, s, id, secret, "jira_project_mapping_nonce_0001", "tasks:batch", body, 200)
	assertProject := func(project any) {
		policyJob(t, s, func(q *request) {
			rows := q.rows(`SELECT unnest(communication_projects($1,'jira:42')) AS id`, source["source_id"])
			if len(rows) != 1 || rows[0]["id"] != project {
				t.Fatal("Jira task mapping lost", rows)
			}
		})
	}
	assertProject(a["id"])
	call(t, s, "POST", endpoint+"/configure:start", M{}, 200)
	call(t, s, "PUT", endpoint+"/settings", M{"values": M{"project_mappings": string(workflowJSON(M{"TEAM": b["id"]}))}}, 200)
	call(t, s, "POST", endpoint+"/configure:complete", M{}, 200)
	signedPluginPathCall(t, s, id, secret, "jira_project_mapping_nonce_0002", "tasks:batch", body, 200)
	assertProject(b["id"])
	body["tasks"] = []M{{"external_id": "jira:99", "title": "Synthetic unselected task", "status": "NEW", "source_url": "https://jira.example.test/browse/OTHER-99"}}
	signedPluginPathCall(t, s, id, secret, "jira_project_mapping_nonce_0003", "tasks:batch", body, 409)
}

func TestSourceTrackingBrowserJourney(t *testing.T) {
	if os.Getenv("WORKFLOW_BROWSER_TEST") == "" {
		t.Skip("set WORKFLOW_BROWSER_TEST=1 for source tracking browser journey")
	}
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	project := call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic browser project"}, 201).(map[string]any)
	source := trackingSource(t, s, "confluence", "confluence_resources", "pages")
	id := str(source, "id")
	call(t, s, "PUT", "/api/v1/admin/plugins/"+id+"/settings", M{"values": M{"base_url": "https://wiki.example.test", "auth_type": "pat", "personal_token": "synthetic-token", "tracking_scopes": "[]"}}, 200)
	host := httptest.NewServer(s)
	defer host.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	script := must(filepath.Abs("../../../platforms/web/tests/source-tracking-browser.cjs"))
	output, err := exec.CommandContext(ctx, "node", script, host.URL, id, str(project, "id")).CombinedOutput()
	if err != nil {
		t.Fatalf("source tracking browser journey: %v\n%s", err, output)
	}
	t.Log(string(output))
	values := must(readPluginConfig(s.pluginSettingsPath(id)))
	rows, ok := decodeConfluenceScopes(values["tracking_scopes"])
	if !ok || len(rows) != 2 || rows[0].ID != "42" || rows[0].ProjectID != project["id"] || rows[1].Type != "space" || rows[1].ID != "TEAM" {
		t.Fatalf("browser mapping not persisted: %+v", rows)
	}
}
