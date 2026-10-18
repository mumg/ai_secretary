package server

import (
	"encoding/json"
	"reflect"
	"regexp"
)

var gitlabProjectID = regexp.MustCompile(`^[0-9]+$`)

// The verified GitLab plugin resolves selected groups before submitting a scope
// snapshot. Direct project choices must match; group-derived scopes must be one
// of the configured group choices. No credentials are part of this snapshot.
func (q *request) gitlabProjectScopes(plugin M, value []byte) {
	var scopes map[string]string
	if json.Unmarshal(value, &scopes) != nil || scopes == nil || len(scopes) > 500 {
		fail(422, "Invalid GitLab project mapping")
	}
	settings, err := q.server.effectivePluginSettings(q.Context, q.db, str(plugin, "id"))
	check(err)
	direct, groups := gitlabSelectionScopes(settings["project_ids"]), gitlabSelectionScopes(settings["group_ids"])
	allowed := map[string]bool{}
	for _, scope := range groups {
		allowed[scope] = true
	}
	source := str(plugin, "source_id")
	for external, scope := range scopes {
		if !gitlabProjectID.MatchString(external) || scope != "root" && !validUUID(scope) {
			fail(422, "Invalid GitLab project mapping")
		}
		if expected, ok := direct[external]; ok {
			if expected != scope {
				fail(409, "GitLab project selection changed")
			}
		} else if !allowed[scope] {
			fail(409, "GitLab group selection changed")
		}
		if scope != "root" {
			q.memoryProject(scope)
		}
	}
	current := map[string]string{}
	for _, row := range q.rows("SELECT thread_external_id, project_id FROM communication_thread_projects WHERE source_id=$1 AND thread_external_id ~ '^gitlab:[0-9]+$' AND tracked", source) {
		scope := str(row, "project_id")
		if scope == "" {
			scope = "root"
		}
		current[str(row, "thread_external_id")[7:]] = scope
	}
	if reflect.DeepEqual(current, scopes) {
		return
	}
	q.exec("UPDATE communication_thread_projects SET tracked=false WHERE source_id=$1 AND thread_external_id ~ '^gitlab:[0-9]+$' AND tracked", source)
	for external, scope := range scopes {
		var project any = scope
		if scope == "root" {
			project = nil
		}
		q.exec(`INSERT INTO communication_thread_projects(source_id,thread_external_id,project_id,tracked) VALUES($1,$2,$3,true)
   ON CONFLICT(source_id,thread_external_id) DO UPDATE SET project_id=excluded.project_id,tracked=true`, source, "gitlab:"+external, project)
	}
	for _, doc := range q.rows("SELECT * FROM rag_documents WHERE source_id=$1 AND kind IN ('thread','result')", source) {
		q.ragRememberAnalysis(doc)
	}
}

// Old checkbox configurations remain readable during migration to selectors.
func gitlabSelectionScopes(value string) map[string]string {
	result := map[string]string{}
	if json.Unmarshal([]byte(value), &result) == nil && result != nil {
		return result
	}
	result = map[string]string{}
	var ids []string
	if json.Unmarshal([]byte(value), &ids) == nil {
		for _, id := range ids {
			result[id] = "root"
		}
	}
	return result
}
