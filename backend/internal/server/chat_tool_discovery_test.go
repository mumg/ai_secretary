package server

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

func TestDynamicChatDiscoversAddressBookAfterInitialTools(t *testing.T) {
	s := testServer(t)
	var requests, calls atomic.Int32
	remote := addressBookEWS(t, "synthetic@example.test", "Лидия Примерная", &requests, false)
	defer remote.Close()
	addressBookSource(t, s, "synthetic_directory", remote.URL)
	g := workflowLinear([]string{"core.trigger", "core.finish"})
	id := workflowTestDefinition(t, s, g)
	policySQL(t, s, `INSERT INTO wf_versions(definition_id,version,graph) SELECT id,1,draft FROM wf_definitions WHERE id=$1`, id)
	policySQL(t, s, `UPDATE wf_definitions SET published_version=1,callable=true,input_schema='{"type":"object"}',description=$2 WHERE id=$1`, id, strings.Repeat("Synthetic unrelated function. ", 1200))
	chatWorkflowModel(t, s, func(input M) any {
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		switch calls.Add(1) {
		case 1:
			for _, id := range []string{chatToolSearchID, "core.skills.search", "core.skills.read"} {
				if !fixtureDeclaresChatTool(input, id) {
					t.Error("initial declaration missing", id)
				}
			}
			if fixtureDeclaresChatTool(input, "core.address_book.search") || fixtureDeclaresChatTool(input, "function:"+id) {
				t.Error("initial catalog exposed a subject or unrelated tool")
			}
			return M{"action": "search", "query": "address_book.search"}
		case 2:
			tool := chatCatalogTool(workflowRecords(input["tools"]), "core.address_book.search")
			if str(tool, "name") == "" || fixtureDeclaresChatTool(input, "function:"+id) {
				t.Error("discovery did not provide the requested planning contract")
			}
			return M{"action": "call", "tool_id": "core.address_book.search", "arguments": M{"query": "Лидия Примерная"}}
		default:
			return M{"action": "answer", "answer": "synthetic@example.test", "completion": M{"status": "achieved", "basis": "Адрес получен из результата адресной книги"}}
		}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Найди рабочий адрес Лидии Примерной"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 30)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || row["answer"] != "synthetic@example.test" || requests.Load() != 1 || calls.Load() != 3 {
		t.Fatal("address book was mistaken for an unavailable capability", row["status"], row["error"], calls.Load(), requests.Load())
	}
}

func TestProgramStepContractsOutrankUnrelatedSkillDependencies(t *testing.T) {
	catalog, loaded := []M{}, []M{}
	for i := 0; i < 20; i++ {
		tool := M{"id": fmt.Sprintf("jira:unrelated_%d", i), "name": "Jira method", "instructions": strings.Repeat("Synthetic Jira field metadata ", 1500)}
		catalog = append(catalog, tool)
		loaded = append(loaded, tool)
	}
	preview := M{"id": "drawio:preview_drawio", "name": "Показать draw.io", "description": "Предпросмотр диаграммы", "input_schema": M{"type": "object", "required": []string{"file_id"}, "properties": M{"file_id": M{"type": "string"}}}}
	catalog = append(catalog, preview)
	ranked := chatStepTools(catalog, loaded, M{"title": "Показать draw.io", "expected_result": "Диаграмма показана в чате"}, M{}, "исследуй связанные данные")
	available := chatAvailableTools(catalog, ranked)
	tool := chatCatalogTool(available, str(preview, "id"))
	if tool == nil || len(stringsArray(obj(tool, "input_schema")["required"])) != 1 {
		t.Fatal("step lost the preview contract behind Jira dependencies")
	}
}

func TestChatDiscoveryKeepsSearchedToolCallableBehindLargeSchemas(t *testing.T) {
	inspect := M{"id": "synthetic:inspect", "name": "Inspect layout", "instructions": strings.Repeat("Inspect synthetic layout before creating or previewing a presentation. ", 1500), "input_schema": toolObject(M{"context_id": M{"type": "string"}, "context_revision": M{"type": "integer"}}, "context_id", "context_revision")}
	create := M{"id": "synthetic:create", "name": "Create presentation", "instructions": strings.Repeat("Create synthetic presentation. ", 2000), "input_schema": inspect["input_schema"], "requires_inspection": M{"tool_id": inspect["id"]}}
	preview := M{"id": "synthetic:preview", "name": "Preview presentation", "instructions": strings.Repeat("Preview synthetic presentation. ", 2000), "input_schema": inspect["input_schema"], "requires_inspection": M{"tool_id": inspect["id"]}}
	catalog := []M{create, inspect, preview}
	ranked := []M{create, inspect, preview}
	// The latest explicit search returned preview first, while the accepted
	// step and its generic lexical ranking still prefer create and inspect.
	ranked = chatDiscoveredToolsFirst(catalog, ranked, []M{preview, create, inspect})
	available := chatInspectionTools(catalog, chatAvailableTools(catalog, ranked, 32768))
	if chatCatalogTool(available, str(preview, "id")) == nil || chatCatalogTool(available, str(inspect, "id")) == nil {
		t.Fatal("a searched preview disappears from the model's callable tools", len(available))
	}
	input := M{"pipeline_phase": "execution", "execution_step": M{"id": "current"}, "tools": available}
	var schema M
	check(json.Unmarshal(generationSchema("ChatStepPlan", input), &schema))
	decision := M{"action": "batch", "execution_step_id": "current", "calls": []M{{"tool_id": preview["id"], "arguments": M{"context_id": "synthetic-record", "context_revision": 1}}}, "finish": M{"action": "verify", "achievements": []string{"Preview is displayed"}}}
	if !workflowValidateSchema(schema, decision) {
		t.Fatal("the searched preview cannot be selected by the generated response grammar")
	}
	updated := chatDiscoveredToolsFirst(catalog, ranked, []M{{"id": "removed:tool"}, {"id": preview["id"], "instructions": "Obsolete contract"}})
	if updated[0]["id"] != preview["id"] || updated[0]["instructions"] != preview["instructions"] {
		t.Fatal("discovery reused a removed or obsolete contract")
	}
}

func TestProgramPreviewSelectionRetainsRequestedFormat(t *testing.T) {
	drawio := M{"id": "drawio:preview_drawio", "name": "Показать draw.io", "description": "Локальный PNG-предпросмотр текущей сохранённой диаграммы"}
	mermaid := M{"id": "mermaid:preview_mermaid", "name": "Предпросмотр схемы Mermaid", "description": "Показать актуальную схему и пояснения"}
	plantuml := M{"id": "plantuml:preview_plantuml", "name": "Предпросмотр схемы PlantUML", "description": "Показать актуальную схему и пояснения"}
	ranked := chatStepTools([]M{mermaid, plantuml, drawio}, nil, M{"title": "Показать предпросмотр схемы и пояснения", "expected_result": "В чате показан предпросмотр актуальной схемы"}, M{"scope": []string{"Схема сохранена как example.drawio"}}, "исследуй связанные данные и покажи архитектуру")
	if len(ranked) == 0 || ranked[0]["id"] != drawio["id"] {
		t.Fatal("another renderer displaced the requested format", ranked)
	}
}

func TestProgramInitialMethodReaderSurvivesGenericMatches(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-entry")}), "", 201)
	policyJob(t, s, func(q *request) {
		read := M{"id": "synthetic:read", "input_schema": toolObject(M{}), "side_effects": false}
		write := M{"id": "synthetic:write", "input_schema": toolObject(M{}), "side_effects": true}
		q.skillDependencyCatalog = map[string][]M{"synthetic:read": {read}, "synthetic:write": {write}}
		q.exec("UPDATE installed_skills SET requirements=$2 WHERE id=$1", "synthetic-entry", workflowJSON(M{"tools": []M{{"package_id": "synthetic", "tool_id": "write"}, {"package_id": "synthetic", "tool_id": "read"}}}))
		row := q.one("SELECT id,digest FROM installed_skills WHERE id=$1", "synthetic-entry")
		agent := M{"skills": []M{row}, "execution_plan": M{"cursor": 0}}
		readers := q.chatInitialSkillReaders(agent, []M{write, read}, nil)
		if len(readers) != 1 || readers[0]["id"] != read["id"] {
			t.Fatal("method entry reader missing", readers)
		}
		if len(q.chatInitialSkillReaders(agent, []M{write}, nil)) != 0 {
			t.Fatal("unavailable contract exposed")
		}
		active := q.chatActiveSkills(agent)
		if !strings.Contains(string(workflowJSON(active)), "tool_ids") {
			t.Fatal("method dependencies cannot be discovered", active)
		}
		obj(agent, "execution_plan")["cursor"] = 1
		if len(q.chatInitialSkillReaders(agent, []M{write, read}, nil)) != 0 {
			t.Fatal("entry reader displaced a later step")
		}
	})
}

func TestKnowledgeFindersBringResearchTool(t *testing.T) {
	catalog := []M{{"id": "core.knowledge.list"}, {"id": "core.knowledge.extract"}, {"id": "core.memory.search"}}
	tools := chatToolCompanions(catalog, []M{{"id": "core.knowledge.list"}, {"id": "core.memory.search"}})
	if chatCatalogTool(tools, "core.knowledge.extract") == nil || len(tools) != 3 {
		t.Fatal("Research tool not offered with knowledge finders", tools)
	}
	if again := chatToolCompanions(catalog, tools); len(again) != 3 {
		t.Fatal("Companion duplicated", again)
	}
}

func TestChatPlanningToolsIncludesActiveSkillDependencies(t *testing.T) {
	catalog := []M{
		{"id": "core.skills.read"},
		{"id": "drawio:inspect_drawio", "description": "Прочитать исходник"},
		{"id": "drawio:export_png", "side_effects": true, "description": "Экспортировать изображение"},
		{"id": "synthetic:unrelated"},
		{"id": "synthetic:old"},
	}
	skills := []M{
		{"status": "active", "tool_ids": []string{"drawio:inspect_drawio", "drawio:export_png", "drawio:inspect_drawio", "synthetic:missing"}},
		{"status": "changed", "tool_ids": []string{"synthetic:old"}},
	}
	first := chatSessionTools(catalog, nil)
	offered := chatPlanningTools(catalog, first, nil, skills)
	if len(offered) != len(first)+2 {
		t.Fatalf("expected exactly two available skill contracts in addition to the initial tools: %v", offered)
	}
	for _, id := range []string{"drawio:inspect_drawio", "drawio:export_png"} {
		tool := chatCatalogTool(offered, id)
		if tool == nil || chatToolSummary(tool)["description"] == "" {
			t.Errorf("missing usable planning contract for %s", id)
		}
	}
	if withoutSkill := chatPlanningTools(catalog, first, nil, nil); len(withoutSkill) != len(first) {
		t.Fatal("the initial tool list must stay small without an active skill")
	}
}

func TestChatFileInputsIncludesCurrentPreviewSource(t *testing.T) {
	const current = "00000000-0000-4000-8000-000000000021"
	const historical = "00000000-0000-4000-8000-000000000022"
	preview := M{"current_source_file": M{"id": current, "filename": "exercise.drawio"},
		"context_ref": M{"file_id": historical}}
	files := chatFileInputs(nil, nil, preview, preview)
	if len(files) != 1 || !slicesContainsFile(files, current) {
		t.Fatalf("expected only the current editable source once, got %v", files)
	}
}
