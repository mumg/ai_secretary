package server

import (
	"context"
	"os"
	"path/filepath"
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

func TestFolderKnowledgeAspectsAndObjectListing(t *testing.T) {
	var embeddings atomic.Int64
	encoder := syntheticConceptEmbeddings(t, &embeddings)
	t.Setenv("RAG_EMBEDDING_MANAGED_URL", "")
	t.Setenv("RAG_EMBEDDING_URL", encoder.URL+"/v1/embeddings")
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": []byte(`---
name: synthetic-architecture
description: Synthetic architecture models
metadata:
  secretary:
    knowledge_aspects:
      - id: tech_stack
        title: Технологический стек
        description: Technologies with versions
---
# Synthetic architecture
Describe objects, links and aspects.
`)}), "", 201)
	root := t.TempDir()
	check(os.MkdirAll(filepath.Join(root, "systems"), 0700))
	check(os.WriteFile(filepath.Join(root, "p1.yaml"), []byte("id: P1\ntech: Java 17\n"), 0600))
	check(os.WriteFile(filepath.Join(root, "p2.yaml"), []byte("id: P2\ntech: Go 1.22\n"), 0600))
	check(os.WriteFile(filepath.Join(root, "systems", "a-sub.yaml"), []byte("id: S1.sub\nowner: S1\ntech: PostgreSQL 15.4\n"), 0600))
	check(os.WriteFile(filepath.Join(root, "systems", "b-sys.yaml"), []byte("id: S1\nowner: P1\ntech: Kafka 3.5.0\n"), 0600))
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "knowledge_aspects", "label": "Synthetic aspects", "source_type": "folder", "settings": M{"root": root, "analyze_documents": true}}, 201)
	var dictionary atomic.Value
	chatWorkflowModel(t, s, func(input M) any {
		if input["skills"] != nil {
			return M{"skill_ids": []string{"synthetic-architecture"}, "reason": "Synthetic"}
		}
		dictionary.Store(len(workflowRecords(input["aspects"])))
		objects, references := knowledgeTestLinks(input)
		id := str(objects[0], "id")
		tech := ""
		for _, line := range strings.Split(str(input, "content"), "\n") {
			if strings.HasPrefix(line, "tech: ") {
				tech = line
			}
		}
		return M{"action": "finish", "resource_ids": []string{}, "summary": "Разобран файл", "objects": objects, "references": references, "limitations": []string{},
			"notes": []M{{"key": id + ".stack", "title": "Технологии " + id, "content": tech, "object_id": id, "aspects": []string{"tech_stack", "invented"}, "evidence": knowledgeTestEvidence(input, tech)}}}
	})
	if !s.processRAGFolder(context.Background()) {
		t.Fatal("Folder was not scanned")
	}
	for i := 0; i < 40 && s.processRAG(context.Background()); i++ {
	}
	if got, _ := dictionary.Load().(int); got != 1 {
		t.Fatal("Analysis did not receive the skill's aspect dictionary", got)
	}
	ragJob(t, s, func(q *request) {
		tool := func(id string, parameters M) M {
			env := M{"original": M{"tag_ids": []any{}}, "context": M{}}
			if id == "core.knowledge.objects" {
				q.workflowKnowledgeObjects(workflowNode{Type: id, Parameters: parameters}, env)
			} else {
				q.workflowMemoryTool(workflowNode{Type: id, Parameters: parameters}, env, M{}, M{})
			}
			return obj(obj(env, "context"), "tool_result")
		}
		products := tool("core.knowledge.objects", M{"level": "продукт"})
		if num(products, "total") != 2 || num(obj(products, "levels"), "система") != 2 {
			t.Fatal("Objects of a level are not listed from the analysis", products)
		}
		tree := tool("core.knowledge.objects", M{"within": "P1", "aspect": "tech_stack"})
		texts := []string{}
		for _, item := range workflowRecords(tree["items"]) {
			for _, card := range workflowRecords(item["cards"]) {
				texts = append(texts, str(card, "text"))
			}
		}
		all := strings.Join(texts, "\n")
		if num(tree, "total") != 3 || !strings.Contains(all, "PostgreSQL 15.4") || !strings.Contains(all, "Kafka 3.5.0") || strings.Contains(all, "Go 1.22") {
			t.Fatal("Subtree cards of an aspect were not returned", tree)
		}
		if !strings.Contains(all, "Аспект: Технологический стек; объект: S1.sub (система), входит в S1 → P1") {
			t.Fatal("Card does not start with its interpretation and owners", all)
		}
		search := tool("core.memory.search", M{"within": "P1", "aspect": "tech_stack"})
		if num(search, "total") != 3 || len(workflowRecords(workflowRecords(search["items"])[0]["cards"])) != 1 {
			t.Fatal("Memory search does not filter by aspect and subtree", search)
		}
		doc := q.one("SELECT metadata FROM rag_documents WHERE title='p2.yaml'")
		if !strings.Contains(strings.Join(stringsArray(obj(obj(doc, "metadata"), "knowledge_analysis")["rejected_links"]), " "), `аспект "invented"`) {
			t.Fatal("An aspect outside the skill's dictionary was kept", obj(doc, "metadata"))
		}
	})
}

// Interfaces and databases written inside a container stayed without owners
// when the model did not name the nesting as a link.
func TestKnowledgeLinksDeriveNestingFromLineRanges(t *testing.T) {
	content := "containers:\n  - id: DEMO.api\n    systemId: DEMO\n    interfaces:\n      - id: DEMO.api.INT1\n        name: Menu\n    databases:\n      - id: DEMO.db\n        name: Store\n  - id: DEMO.web\n    systemId: DEMO\n"
	result := M{"objects": []M{
		{"id": "DEMO.api", "name": "api", "level": "container", "start_line": 2, "end_line": 9},
		{"id": "DEMO.api.INT1", "name": "Menu", "level": "Интерфейс", "start_line": 5, "end_line": 6},
		{"id": "DEMO.db", "name": "Store", "level": "база данных", "start_line": 8, "end_line": 9},
		{"id": "DEMO.web", "name": "web", "level": "контейнер", "start_line": 10, "end_line": 11},
	}, "references": []M{
		{"from": "DEMO.api", "to": "DEMO", "relation": "part_of", "kind": "systemId", "start_line": 3, "end_line": 3},
		{"from": "DEMO.web", "to": "DEMO", "relation": "part_of", "kind": "systemId", "start_line": 11, "end_line": 11},
	}}
	if !strings.Contains(folderKnowledgePrompt, "весь блок определения объекта") || !strings.Contains(folderKnowledgePrompt, "Каждый вложенный объект с собственным ID") {
		t.Fatal("the prompt asks only for the ID lines of an object, so nesting cannot be derived")
	}
	objects, references, rejected := knowledgeLinks(result, content)
	if len(rejected) != 0 {
		t.Fatal("valid objects rejected", rejected)
	}
	owners := map[string]string{}
	for _, reference := range references {
		if reference["relation"] == knowledgePartOf {
			owners[str(reference, "from")] = str(reference, "to")
		}
	}
	if owners["DEMO.api.INT1"] != "DEMO.api" || owners["DEMO.db"] != "DEMO.api" || owners["DEMO.api"] != "DEMO" || owners["DEMO.web"] != "DEMO" || len(owners) != 4 {
		t.Fatal("nested objects did not get their enclosing owner", owners)
	}
	knowledgeNormalizeLevels(objects, []M{{"id": "container", "title": "контейнер"}, {"id": "interface", "title": "интерфейс"}})
	levels := map[string]string{}
	for _, object := range objects {
		levels[str(object, "id")] = str(object, "level")
	}
	if levels["DEMO.api"] != "контейнер" || levels["DEMO.api.INT1"] != "интерфейс" || levels["DEMO.db"] != "база данных" {
		t.Fatal("levels were not normalized to the skill vocabulary", levels)
	}
}
