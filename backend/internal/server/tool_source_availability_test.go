package server

import "testing"

func TestToolCatalogRequiresConnectedSources(t *testing.T) {
	s := testServer(t)
	policyJob(t, s, func(q *request) {
		q.exec(`UPDATE communication_sources SET enabled=false WHERE source_type='exchange'`)
		previous := []M{}
		assertAvailable := func(want bool) {
			t.Helper()
			catalog := q.toolCatalog()
			input, _ := q.workflowPromptInput(M{"prompt": "Synthetic schedule"}, workflowLinear([]string{"core.trigger", "core.finish"}))
			views := [][]M{catalog, workflowRecords(input["components"])}
			if !want {
				views = append(views, chatAvailableTools(catalog, previous, 1000))
			}
			for _, items := range views {
				for _, id := range []string{"core.calendar.list", "core.calendar.availability", "core.calendar.event_create", "core.calendar.find_time", "core.calendar.common_slots"} {
					if got := chatCatalogTool(items, id) != nil; got != want {
						t.Errorf("%s available=%v, want %v", id, got, want)
					}
				}
			}
			if got := chatCatalogTool(workflowRecords(input["components"]), "core.send_mail") != nil; got != want {
				t.Error("mail component availability", got, want)
			}
			if chatCatalogTool(catalog, "core.memory.search") == nil || chatCatalogTool(catalog, "core.files.read_text") == nil {
				t.Error("local tools must remain available without external connections")
			}
			if chatCatalogTool(catalog, "core.chat_context.read") != nil {
				t.Error("private chat context must not be advertised as a tool")
			}
			previous = catalog
		}
		assertAvailable(false)
		q.insert("communication_sources", M{"id": "synthetic_catalog_mail", "label": "Synthetic mail", "source_type": "exchange", "enabled": true, "settings": M{}})
		assertAvailable(false)
		q.exec(`UPDATE communication_sources SET settings=$2 WHERE id=$1`, "synthetic_catalog_mail", workflowJSON(M{"ews_url": "https://mail.example.test/EWS/Exchange.asmx"}))
		assertAvailable(true)
		q.exec(`UPDATE communication_sources SET enabled=false WHERE id=$1`, "synthetic_catalog_mail")
		assertAvailable(false)
		q.exec(`UPDATE communication_sources SET enabled=true,configuration_deleted=true WHERE id=$1`, "synthetic_catalog_mail")
		assertAvailable(false)
	})
}

func TestToolCatalogStandaloneAndFunctionDependencies(t *testing.T) {
	s := testServer(t)
	call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_renderer", "label": "Synthetic renderer", "permissions": []string{pluginWorkflowExecute}}, 201)
	tool := pluginTool{ID: "render", Name: "Synthetic render", Instructions: "Render local synthetic data", Version: 1, InputSchema: toolObject(M{}), OutputSchema: toolObject(M{}), Idempotent: true}
	policySQL(t, s, `UPDATE plugin_installations SET source_id=NULL,enabled=true,package_manifest=$1 WHERE id='synthetic_renderer'`, workflowJSON(M{"kind": "tools", "tools": []pluginTool{tool}}))
	g := workflowLinear([]string{"core.trigger", "core.calendar.list", "core.finish"})
	id := workflowTestDefinition(t, s, g)
	policySQL(t, s, `INSERT INTO wf_versions(definition_id,version,graph) SELECT id,1,draft FROM wf_definitions WHERE id=$1`, id)
	policySQL(t, s, `UPDATE wf_definitions SET published_version=1,callable=true,input_schema='{"type":"object"}' WHERE id=$1`, id)
	nested := workflowTestDefinition(t, s, workflowLinear([]string{"core.trigger", "function:" + id, "core.finish"}))
	policySQL(t, s, `INSERT INTO wf_versions(definition_id,version,graph) SELECT id,1,draft FROM wf_definitions WHERE id=$1`, nested)
	policySQL(t, s, `UPDATE wf_definitions SET published_version=1,callable=true,input_schema='{"type":"object"}' WHERE id=$1`, nested)
	policyJob(t, s, func(q *request) {
		q.exec(`UPDATE communication_sources SET enabled=false WHERE source_type='exchange'`)
		assertAvailable := func(want bool) {
			t.Helper()
			catalog := q.toolCatalog()
			if chatCatalogTool(catalog, "synthetic_renderer:render") == nil {
				t.Fatal("standalone tools incorrectly require an external source")
			}
			for _, functionID := range []string{id, nested} {
				if got := chatCatalogTool(catalog, "function:"+functionID) != nil; got != want {
					t.Error("saved function exposed unavailable calendar dependency", got, want)
				}
			}
		}
		assertAvailable(false)
		q.insert("communication_sources", M{"id": "synthetic_function_calendar", "label": "Synthetic calendar", "source_type": "exchange", "enabled": true, "settings": M{"ews_url": "https://mail.example.test/EWS/Exchange.asmx"}})
		assertAvailable(true)
		q.exec(`UPDATE communication_sources SET configuration_deleted=true WHERE id='synthetic_function_calendar'`)
		assertAvailable(false)
	})
}
