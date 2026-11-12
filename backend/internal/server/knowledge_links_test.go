package server

import (
	"strings"
	"sync/atomic"
	"testing"
)

// knowledgeLinkedDocument stores a folder document whose current analysis
// was produced by the given skill.
func knowledgeLinkedDocument(t *testing.T, s *Server, source string, project any, skill string) M {
	t.Helper()
	created := M(call(t, s, "POST", "/api/v1/admin/sources", M{"id": source, "label": "Демонстрационные модели", "source_type": "folder", "settings": M{"root": t.TempDir()}}, 201).(map[string]any))
	folderID := str(obj(created, "folder"), "id")
	var doc M
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE rag_folders SET project_id=$2,analyze_documents=true WHERE id=$1", folderID, project)
		if project != nil {
			q.exec("INSERT INTO communication_source_tags(source_id,tag_id) VALUES($1,$2)", source, project)
		}
		q.ragPutDocument("file", source+":systems/sub.yaml", source, folderID, "systems/sub.yaml", "id: S1.sub\nowner: S1\n", M{"kind": "document", "path": "systems/sub.yaml"})
		q.exec(`UPDATE rag_documents SET state='READY',metadata=jsonb_set(metadata,'{knowledge_analysis}',jsonb_build_object('version',version,'method',$2::text,'skill_ids',jsonb_build_array($3::text))) WHERE source_id=$1`, source, folderKnowledgeRevision, skill)
		doc = q.one("SELECT * FROM rag_documents WHERE source_id=$1", source)
	})
	return doc
}

func TestChatOffersSkillThatProducedScopeKnowledge(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-architecture")}), "", 201)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-letters")}), "", 201)
	knowledgeLinkedDocument(t, s, "knowledge_skill_source", nil, "synthetic-architecture")
	var annotated atomic.Value
	chatWorkflowModel(t, s, func(input M) any { return M{} }, nil, nil, nil, nil, nil, func(input M) any {
		marked := []string{}
		for _, candidate := range workflowRecords(input["candidates"]) {
			if num(candidate, "knowledge_documents") > 0 {
				marked = append(marked, str(candidate, "id"))
			}
		}
		annotated.Store(strings.Join(marked, ","))
		return M{"skill_ids": marked}
	})
	ragJob(t, s, func(q *request) {
		// The question names neither the format nor the skill.
		ids := q.chatTaskSkillIDs(M{"id": newID(), "query": "Сведи стеки продуктов в таблицу", "tag_ids": []any{}})
		if strings.Join(ids, ",") != "synthetic-architecture" {
			t.Fatal("Skill that produced the scope's knowledge was not selected", ids)
		}
	})
	if got, _ := annotated.Load().(string); got != "synthetic-architecture" {
		t.Fatal("Only the knowledge-producing skill must be marked", got)
	}
}

func TestMemorySearchNamesSpaceAndSourceSkill(t *testing.T) {
	s := testServer(t)
	space := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Демонстрационный продукт - P1"}, 201).(map[string]any))
	doc := knowledgeLinkedDocument(t, s, "knowledge_memory_source", space["id"], "synthetic-architecture")
	ragJob(t, s, func(q *request) {
		q.exec(`INSERT INTO memory_entries(project_id,title,content,kind,status,origin_document_id,origin_version)
 VALUES($1,'Подсистема S1.sub','Объекты документа и связи:
- S1.sub (подсистема); входит в: S1 (система) → P1 (продукт)','summary','ACTIVE',$2,$3)`, space["id"], doc["id"], doc["version"])
		env := M{"original": M{"tag_ids": []any{}}, "context": M{}}
		q.workflowMemoryTool(workflowNode{Type: "core.memory.search", Parameters: M{"query": "P1"}}, env, M{}, M{})
		result := obj(obj(env, "context"), "tool_result")
		items := workflowRecords(result["items"])
		if len(items) != 1 || items[0]["space"] != "Демонстрационный продукт - P1" || strings.Join(stringsArray(items[0]["source_skills"]), ",") != "synthetic-architecture" {
			t.Fatal("Search result does not name the space and source skill", items)
		}
		if !strings.Contains(str(result, "instruction"), "synthetic-architecture") {
			t.Fatal("Search result does not point to the source skill's rules", result["instruction"])
		}
		read := M{"original": M{"tag_ids": []any{}}, "context": M{}}
		q.workflowMemoryTool(workflowNode{Type: "core.memory.read", Parameters: M{"id": items[0]["id"]}}, read, M{}, M{})
		if got := obj(obj(read, "context"), "tool_result"); got["space"] != "Демонстрационный продукт - P1" || got["source_skills"] == nil {
			t.Fatal("Read result does not name the space and source skill", got)
		}
	})
}

func TestKnowledgeReanalyzeFolderKeepsMemoryUntilReplaced(t *testing.T) {
	s := testServer(t)
	doc := knowledgeLinkedDocument(t, s, "knowledge_reanalyze_folder", nil, "synthetic-architecture")
	ragJob(t, s, func(q *request) {
		q.exec(`UPDATE rag_documents SET metadata=jsonb_set(metadata,'{knowledge_analysis,method}','"folder-knowledge-v1"') WHERE id=$1`, doc["id"])
		q.exec(`INSERT INTO memory_entries(project_id,title,content,kind,status,origin_document_id,origin_version) VALUES(NULL,'Старая карточка','S1.sub','summary','ACTIVE',$1,$2)`, doc["id"], doc["version"])
		env := M{"original": M{"tag_ids": []any{}}, "context": M{}}
		q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.reanalyze_folder", Parameters: M{"folder_id": doc["folder_id"]}}, env)
		if got := obj(obj(env, "context"), "tool_result"); num(got, "queued") != 1 || got["completed"] != false {
			t.Fatal("Folder documents of an older method were not queued", got)
		}
		current := q.one("SELECT * FROM rag_documents WHERE id=$1", doc["id"])
		if current["state"] != "PENDING" || obj(obj(current, "metadata"), "knowledge_refresh")["pending"] != true {
			t.Fatal("Document not queued for knowledge analysis", current["state"], current["metadata"])
		}
		if n := num(q.one("SELECT count(*) AS n FROM memory_entries WHERE origin_document_id=$1 AND status='ACTIVE'", doc["id"]), "n"); n != 1 {
			t.Fatal("Memory was removed before the new analysis replaced it", n)
		}
		again := M{"original": M{"tag_ids": []any{}}, "context": M{}}
		q.workflowKnowledgeTool(workflowNode{Type: "core.knowledge.reanalyze_folder", Parameters: M{"folder_id": doc["folder_id"]}}, again)
		if num(obj(obj(again, "context"), "tool_result"), "queued") != 0 {
			t.Fatal("A document already waiting was queued twice")
		}
	})
}
