package server

import "encoding/json"

func (q *request) saveMTSChatProjects(source, value string) {
	projects := map[string]string{}
	if json.Unmarshal([]byte(value), &projects) != nil || projects == nil || len(projects) > 50 {
		fail(422, "Выберите пространства не более чем для 50 чатов МТС Линк")
	}
	personal := map[string]bool{}
	for _, plugin := range q.rows("SELECT id FROM plugin_installations WHERE source_id=$1 AND package_id='mts_link_meetings'", source) {
		for thread := range q.mtsPersonalChats(str(plugin, "id")) {
			personal[thread] = true
		}
	}
	for chat, project := range projects {
		if !mtsChannelID.MatchString(chat) || project == "" {
			fail(422, "Некорректная привязка чата к пространству")
		}
		if personal["mts-chat:"+chat] {
			fail(422, "Личные чаты не привязываются к пространствам")
		}
		if project != "root" {
			q.memoryProject(project)
		}
	}
	q.exec("UPDATE communication_thread_projects SET tracked=false WHERE source_id=$1 AND tracked", source)
	for chat, project := range projects {
		var scope any = project
		if project == "root" {
			scope = nil
		}
		q.exec(`INSERT INTO communication_thread_projects(source_id,thread_external_id,project_id,tracked) VALUES($1,$2,$3,true)
   ON CONFLICT(source_id,thread_external_id) DO UPDATE SET project_id=excluded.project_id,tracked=true`, source, "mts-chat:"+chat, scope)
	}
	for _, doc := range q.rows("SELECT * FROM rag_documents WHERE source_id=$1 AND kind IN ('thread','result')", source) {
		q.ragRememberAnalysis(doc)
	}
}

func (q *request) mtsPersonalChatScopes(source string, catalog []M) {
	for _, chat := range catalog {
		if str(chat, "kind") != "personal" || !mtsChannelID.MatchString(str(chat, "id")) {
			continue
		}
		changed, err := q.db.Exec(q.Context, `INSERT INTO communication_thread_projects(source_id,thread_external_id,project_id,tracked) VALUES($1,$2,NULL,false)
   ON CONFLICT(source_id,thread_external_id) DO UPDATE SET project_id=NULL,tracked=false
   WHERE communication_thread_projects.project_id IS NOT NULL OR communication_thread_projects.tracked`, source, "mts-chat:"+str(chat, "id"))
		check(err)
		if changed.RowsAffected() > 0 {
			for _, doc := range q.rows("SELECT d.* FROM rag_documents d JOIN conversation_threads t ON t.id::text=d.origin_id WHERE d.kind='thread' AND t.source_id=$1 AND t.thread_external_id=$2", source, "mts-chat:"+str(chat, "id")) {
				q.ragRememberAnalysis(doc)
			}
		}
	}
}

func (q *request) mtsPersonalChats(id string) map[string]bool {
	personal := map[string]bool{}
	for _, row := range q.rows("SELECT value_cipher FROM plugin_context_entries WHERE plugin_id=$1 AND key LIKE 'mts_channel_catalog_%' AND key<>'mts_channel_catalog_count'", id) {
		plain := must(q.server.Config.Decrypt(str(row, "value_cipher")))
		var catalog []M
		if json.Unmarshal([]byte(plain), &catalog) != nil {
			continue
		}
		for _, chat := range catalog {
			if str(chat, "kind") == "personal" {
				personal["mts-chat:"+str(chat, "id")] = true
			}
		}
	}
	return personal
}
