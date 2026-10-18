package server

import "encoding/json"

func (q *request) saveMTSChatProjects(source, value string) {
	projects := map[string]string{}
	if json.Unmarshal([]byte(value), &projects) != nil || projects == nil || len(projects) > 50 {
		fail(422, "Выберите проекты не более чем для 50 чатов МТС Линк")
	}
	for chat, project := range projects {
		if !mtsChannelID.MatchString(chat) || project == "" {
			fail(422, "Некорректная привязка чата к проекту")
		}
		q.memoryProject(project)
	}
	q.exec("UPDATE communication_thread_projects SET tracked=false WHERE source_id=$1 AND tracked", source)
	for chat, project := range projects {
		q.exec(`INSERT INTO communication_thread_projects(source_id,thread_external_id,project_id,tracked) VALUES($1,$2,$3,true)
   ON CONFLICT(source_id,thread_external_id) DO UPDATE SET project_id=excluded.project_id,tracked=true`, source, "mts-chat:"+chat, project)
	}
	for _, doc := range q.rows("SELECT * FROM rag_documents WHERE source_id=$1 AND kind IN ('thread','result')", source) {
		q.ragRememberAnalysis(doc)
	}
}
