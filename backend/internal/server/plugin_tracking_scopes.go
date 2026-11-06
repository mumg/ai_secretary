package server

import (
	"context"
	"encoding/json"
	"github.com/mumg/ai_secretary/backend/internal/store"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

type confluenceTrackingScope struct {
	Type      string `json:"type"`
	ID        string `json:"id"`
	Name      string `json:"name"`
	ProjectID string `json:"project_id"`
}

var confluencePageID = regexp.MustCompile(`^[1-9][0-9]{0,19}$`)
var confluenceSpaceKey = regexp.MustCompile(`^[~a-zA-Z0-9_-]{1,100}$`)

func decodeConfluenceScopes(value string) ([]confluenceTrackingScope, bool) {
	var rows []confluenceTrackingScope
	if json.Unmarshal([]byte(value), &rows) != nil || rows == nil {
		return nil, false
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if r.Type != "page" && r.Type != "space" || r.Type == "page" && !confluencePageID.MatchString(r.ID) || r.Type == "space" && !confluenceSpaceKey.MatchString(r.ID) || len([]rune(r.Name)) > 500 || r.ProjectID != "root" && !validUUID(r.ProjectID) {
			return nil, false
		}
		key := r.Type + ":" + r.ID + ":" + r.ProjectID
		if seen[key] {
			return nil, false
		}
		seen[key] = true
	}
	return rows, true
}
func (q *request) validateConfluenceScopes(value string) {
	rows, ok := decodeConfluenceScopes(value)
	if !ok {
		fail(422, "Найдите каждую страницу или раздел и выберите пространство")
	}
	for _, row := range rows {
		if row.ProjectID != "root" {
			q.memoryProject(row.ProjectID)
		}
	}
}
func (s *Server) migrateConfluenceScopes(ctx context.Context, db store.DB) error {
	rows, err := store.Rows(ctx, db, `SELECT id,source_id FROM plugin_installations WHERE package_id='confluence_resources' AND NOT is_template`)
	if err != nil {
		return err
	}
	for _, row := range rows {
		values, err := readPluginConfig(s.pluginSettingsPath(str(row, "id")))
		if err != nil {
			return err
		}
		if _, ok := values["tracking_scopes"]; ok {
			continue
		}
		scopes := []confluenceTrackingScope{}
		projects, err := store.Rows(ctx, db, `SELECT tag_id FROM communication_source_tags WHERE source_id=$1 ORDER BY tag_id`, row["source_id"])
		if err != nil {
			return err
		}
		selected := []string{}
		for _, project := range projects {
			selected = append(selected, str(project, "tag_id"))
		}
		if len(selected) == 0 {
			selected = []string{"root"}
		}
		appendScope := func(kind, id string) {
			for _, project := range selected {
				scopes = append(scopes, confluenceTrackingScope{kind, id, id, project})
			}
		}
		if values["root_page_id"] != "" && values["scope_type"] != "space" {
			appendScope("page", values["root_page_id"])
		} else if values["space_keys"] != "" {
			var spaces []string
			if json.Unmarshal([]byte(values["space_keys"]), &spaces) != nil {
				continue
			}
			for _, key := range spaces {
				appendScope("space", key)
			}
		}
		if len(scopes) == 0 {
			continue
		}
		encoded := string(must(json.Marshal(scopes)))
		if _, ok := decodeConfluenceScopes(encoded); !ok {
			continue
		}
		values["tracking_scopes"] = encoded
		if err = writePluginConfig(s.pluginSettingsPath(str(row, "id")), values); err != nil {
			return err
		}
	}
	return nil
}
func (q *request) confluenceDocumentProjects(plugin, doc M, settings map[string]string) ([]string, bool) {
	if str(plugin, "package_id") != "confluence_resources" || settings["tracking_scopes"] == "" {
		return nil, false
	}
	rows, ok := decodeConfluenceScopes(settings["tracking_scopes"])
	if !ok {
		fail(409, "Области Confluence изменились; повторите настройку")
	}
	selected := map[string]bool{}
	for _, id := range stringsArray(doc["scope_ids"]) {
		selected[id] = true
	}
	if len(selected) == 0 {
		fail(422, "Укажите область страницы Confluence")
	}
	projects := map[string]bool{}
	matched := map[string]bool{}
	for _, row := range rows {
		key := row.Type + ":" + row.ID
		if selected[key] {
			projects[row.ProjectID] = true
			matched[key] = true
		}
	}
	if len(matched) != len(selected) {
		fail(409, "Страница больше не входит в выбранные области Confluence")
	}
	result := []string{}
	if !projects["root"] {
		for id := range projects {
			q.memoryProject(id)
			result = append(result, id)
		}
		sort.Strings(result)
	}
	return result, true
}
func (q *request) jiraTaskProjectScope(plugin M, body M) {
	if str(plugin, "package_id") != "jira_resources" {
		return
	}
	settings, err := q.server.effectivePluginSettings(q.Context, q.db, str(plugin, "id"))
	check(err)
	if settings["project_mappings"] == "" {
		return
	}
	mapping := gitlabSelectionScopes(settings["project_mappings"])
	var tasks []M
	if json.Unmarshal(workflowJSON(body["tasks"]), &tasks) != nil {
		fail(422, "Invalid task batch")
	}
	for _, raw := range tasks {
		reference, err := url.Parse(str(raw, "source_url"))
		base, baseErr := url.Parse(settings["base_url"])
		if err != nil || baseErr != nil || reference.Scheme != "https" || reference.Host != base.Host || reference.User != nil || !strings.HasPrefix(reference.Path, strings.TrimRight(base.Path, "/")+"/browse/") {
			fail(422, "Некорректная ссылка задачи Jira")
		}
		issue := strings.TrimPrefix(reference.Path, strings.TrimRight(base.Path, "/")+"/browse/")
		matched := regexp.MustCompile(`^([A-Za-z][A-Za-z0-9_]*)-[0-9]+$`).FindStringSubmatch(issue)
		if len(matched) != 2 {
			fail(422, "Некорректный ключ задачи Jira")
		}
		key := matched[1]
		project, ok := mapping[key]
		if !ok {
			fail(409, "Проект Jira больше не выбран для отслеживания")
		}
		var scope any = project
		if project == "root" {
			scope = nil
		} else {
			q.memoryProject(project)
		}
		q.exec(`INSERT INTO communication_thread_projects(source_id,thread_external_id,project_id,tracked) VALUES($1,$2,$3,true) ON CONFLICT(source_id,thread_external_id) DO UPDATE SET project_id=excluded.project_id,tracked=true`, plugin["source_id"], raw["external_id"], scope)
	}
}

func (q *request) confluenceRescopeDocuments(source, value string) {
	rows, ok := decodeConfluenceScopes(value)
	if !ok {
		return
	}
	available := map[string]map[string]bool{}
	for _, row := range rows {
		key := row.Type + ":" + row.ID
		if available[key] == nil {
			available[key] = map[string]bool{}
		}
		available[key][row.ProjectID] = true
	}
	for _, doc := range q.rows(`SELECT * FROM rag_documents WHERE source_id=$1 AND kind='plugin'`, source) {
		metadata := obj(doc, "metadata")
		ids := stringsArray(metadata["scope_ids"])
		projects := map[string]bool{}
		for _, id := range ids {
			for project := range available[id] {
				projects[project] = true
			}
		}
		selected := []string{}
		if !projects["root"] {
			for project := range projects {
				selected = append(selected, project)
			}
			sort.Strings(selected)
		}
		metadata["scope_active"] = len(projects) > 0
		metadata["project_ids"] = selected
		q.exec(`UPDATE rag_documents SET metadata=$2 WHERE id=$1`, doc["id"], workflowJSON(metadata))
	}
}
