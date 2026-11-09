package server

import (
	"context"
	"strings"
	"testing"
)

func TestChatCapabilitiesInventoryIsFreshPagedAndPublic(t *testing.T) {
	s := testServer(t)
	plugin := M(call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_capabilities", "label": "Synthetic capability provider", "permissions": []string{pluginWorkflowExecute}}, 201).(map[string]any))
	tool := pluginTool{ID: "lookup", Name: "Synthetic lookup", Instructions: "Read a synthetic record", Version: 1, InputSchema: toolObject(M{}), OutputSchema: toolObject(M{}), Idempotent: true}
	policySQL(t, s, `UPDATE plugin_installations SET package_manifest=$1,package_sha256=$2 WHERE id='synthetic_capabilities'`, workflowJSON(M{"tools": []pluginTool{tool}}), strings.Repeat("b", 64))
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_capabilities/enable", M{}, 200)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-capability-style"), "secretary.json": []byte(`{"tools":[{"package_id":"missing_provider","tool_id":"create_file"}]}`)}), "", 201)
	ragJob(t, s, func(q *request) {
		first := q.chatCapabilities("tools", 0, 2)
		second := q.chatCapabilities("tools", int(num(first, "next_offset")), 2)
		if !boolean(first, "has_more") || len(workflowRecords(second["items"])) != 2 || hash(first["items"]) == hash(second["items"]) {
			t.Fatal("tool pagination lost its cursor", first, second)
		}
		last := q.chatCapabilities("tools", 100000, 2)
		if boolean(last, "has_more") || last["next_offset"] != nil || len(workflowRecords(last["items"])) != 0 {
			t.Fatal("end of catalog is ambiguous", last)
		}
		plugins := q.chatCapabilities("plugins", 0, 20)
		installed := workflowRecords(plugins["items"])[0]
		if num(installed, "available_tool_count") != 1 {
			t.Fatal("installed plugin tool missing", plugins)
		}
		if boolean(installed, "configuration_required") || !boolean(installed, "configured") {
			t.Fatal("plugin without setup was reported as unconfigured", installed)
		}
		skills := workflowRecords(q.chatCapabilities("skills", 0, 20)["items"])
		if len(skills) != 1 || !boolean(skills[0], "enabled") || boolean(skills[0], "tools_available") || len(workflowRecords(skills[0]["missing_tools"])) != 1 {
			t.Fatal("skill confused with executable capability", skills)
		}
		serialized := string(workflowJSON([]M{plugins, {"items": skills}, q.chatCapabilities("sources", 0, 20)}))
		for _, forbidden := range []string{str(plugin, "secret"), "credential_encrypted", "settings", "instructions", "Use the theme"} {
			if forbidden != "" && strings.Contains(serialized, forbidden) {
				t.Errorf("capability inventory exposed private data: %s", forbidden)
			}
		}
		// A reduced catalog keeps discovery; the reader itself stays read-only
		// and is found by core.tools.search inside the program.
		catalog := q.toolCatalog()
		reader := chatCatalogTool(catalog, "core.application.capabilities")
		if reader == nil || boolean(reader, "side_effects") || !boolean(reader, "idempotent") {
			t.Fatal("capability reader is missing or not read-only", reader)
		}
		catalog = append(catalog, M{"id": "synthetic.large", "description": strings.Repeat("Synthetic unrelated text. ", 5000)})
		if chatCatalogTool(chatAvailableTools(catalog, nil), "core.tools.search") == nil {
			t.Fatal("capability reader cannot be discovered from a reduced catalog")
		}
	})
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_capabilities/disable", M{}, 200)
	call(t, s, "PATCH", "/api/v1/admin/skills/synthetic-capability-style", M{"enabled": false}, 200)
	ragJob(t, s, func(q *request) {
		plugin := workflowRecords(q.chatCapabilities("plugins", 0, 20)["items"])[0]
		skill := workflowRecords(q.chatCapabilities("skills", 0, 20)["items"])[0]
		if boolean(plugin, "enabled") || num(plugin, "available_tool_count") != 0 || boolean(skill, "enabled") {
			t.Fatal("disabled capabilities remained available", plugin, skill)
		}
	})
}

func TestChatCapabilitiesQuestionUsesLiveCatalogWithoutArchive(t *testing.T) {
	s := testServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-overview-style")}), "", 201)
	calls := 0
	chatWorkflowModel(t, s, func(input M) any {
		if obj(input, "application_info")["name"] != "AI Секретарь" {
			t.Error("model did not receive application description")
		}
		if boolean(input, "classification_only") {
			return M{"category": "tools"}
		}
		if input["candidates"] != nil || input["workflow_inventory"] != nil {
			t.Error("capability question searched archive or attempted configuration")
		}
		calls++
		if calls == 1 {
			return M{"action": "call", "tool_id": "core.application.capabilities", "arguments": M{"section": "skills", "limit": 20}}
		}
		observations := workflowRecords(input["observations"])
		if len(observations) != 1 || observations[0]["tool_id"] != "core.application.capabilities" || workflowRecords(obj(observations[0], "result")["items"])[0]["id"] != "synthetic-overview-style" {
			t.Error("answer lacks current installed skill metadata", observations)
		}
		return M{"action": "answer", "answer": "Доступен навык synthetic-overview-style; это методика, не отдельный инструмент."}
	})
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Что ты умеешь и какие навыки доступны?"}, 202).(map[string]any))
	s.processChat(context.Background())
	pumpToolWorkflow(t, s, 20)
	row := M(call(t, s, "GET", "/api/v1/chat/requests/"+str(turn, "id"), nil, 200).(map[string]any))
	if row["status"] != "COMPLETED" || calls != 2 || !strings.Contains(str(row, "answer"), "synthetic-overview-style") || len(workflowRecords(row["references"])) != 0 {
		t.Fatal("capability response did not finish from live metadata", row["status"], row["error"], calls)
	}
}

func TestChatClarificationReceivesCapabilitiesAndResumesReview(t *testing.T) {
	s := testServer(t)
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": "Забудь."}, 202).(map[string]any))
	policySQL(t, s, "UPDATE chat_requests SET status='PROCESSING' WHERE id=$1", turn["id"])
	g := workflowLinear([]string{"core.trigger", "core.review", "core.finish"})
	g.Nodes[1].Parameters = M{"title": "Что именно забыть?", "answer_mode": "text"}
	runID := startStandaloneToolRun(t, s, g)
	policyJob(t, s, func(q *request) { q.wfExec("UPDATE wf_runs SET object_id=$2 WHERE id=$1", runID, turn["id"]) })
	s.drainWorkflow(t.Context(), runID)
	policyJob(t, s, func(q *request) { q.chatWaitingMessage(turn["id"]) })
	query := "Очисти всю общую память, сохранив знания проектов."
	chatWorkflowModel(t, s, func(input M) any {
		if !boolean(input, "execution_control") || obj(input, "application_info")["name"] != "AI Секретарь" || !strings.Contains(string(workflowJSON(obj(input, "application_info"))), "очистка всей общей памяти") {
			t.Fatal("Controller lost the application's actual capabilities", input)
		}
		reviews := workflowRecords(input["reviews"])
		if len(reviews) != 1 || !boolean(reviews[0], "presented") {
			t.Fatal("Controller did not receive the question shown to the user", reviews)
		}
		return M{"action": "review", "review_id": reviews[0]["id"], "revision": reviews[0]["revision"], "status": "APPROVED", "text": query, "reply": "Уточнение получено, выполняю."}
	})
	call(t, s, "POST", "/api/v1/chat/requests", M{"session_id": session["id"], "query": query}, 202)
	if !s.processChatControls(t.Context()) {
		t.Fatal("User's clarification did not reach execution control")
	}
	policyJob(t, s, func(q *request) {
		review := q.wfOne("SELECT state,answer FROM wf_reviews WHERE run_id=$1", runID)
		if review["state"] != "APPROVED" || obj(review, "answer")["text"] != query {
			t.Fatal("Clarification was not delivered to the pending action", review)
		}
	})
}

func TestChatCapabilitiesSeparatePackagesFromConnections(t *testing.T) {
	s := testServer(t)
	for _, id := range []string{"synthetic_package", "synthetic_connection", "synthetic_unused_package"} {
		call(t, s, "POST", "/api/v1/admin/plugins", M{"id": id, "label": "Демонстрационный сервис", "permissions": []string{pluginTaskWrite}}, 201)
	}
	policySQL(t, s, `UPDATE plugin_installations SET package_id='synthetic_package',is_template=(id='synthetic_package'),enabled=false WHERE id IN ('synthetic_package','synthetic_connection')`)
	policySQL(t, s, `UPDATE plugin_installations SET package_id=id,is_template=true,enabled=false WHERE id='synthetic_unused_package'`)
	policySQL(t, s, `UPDATE communication_sources SET enabled=false WHERE id IN (SELECT source_id FROM plugin_installations)`)
	for _, enabled := range []bool{false, true} {
		policySQL(t, s, `UPDATE plugin_installations SET enabled=$1 WHERE id='synthetic_connection'`, enabled)
		policySQL(t, s, `UPDATE communication_sources SET enabled=$1 WHERE id=(SELECT source_id FROM plugin_installations WHERE id='synthetic_connection')`, enabled)
		ragJob(t, s, func(q *request) {
			page := q.chatCapabilities("plugins", 0, 20)
			rows := map[string]M{}
			for _, row := range workflowRecords(page["items"]) {
				rows[str(row, "id")] = row
			}
			pkg, connection := rows["synthetic_package"], rows["synthetic_connection"]
			if pkg["record_type"] != "package" || num(pkg, "connection_count") != 1 || boolean(pkg, "has_source") {
				t.Fatal("package counted as a connection", pkg)
			}
			if _, exists := pkg["enabled"]; exists {
				t.Fatal("template exposes meaningless enabled state", pkg)
			}
			if _, exists := pkg["configured"]; exists {
				t.Fatal("template exposes connection setup state", pkg)
			}
			if connection["record_type"] != "connection" || boolean(connection, "enabled") != enabled || boolean(connection, "source_enabled") != enabled {
				t.Fatal("connection state lost", connection)
			}
			want := 0.
			if enabled {
				want = 1
			}
			if num(pkg, "enabled_connection_count") != want || num(rows["synthetic_unused_package"], "connection_count") != 0 {
				t.Fatal("wrong package connection totals", page)
			}
			sources := workflowRecords(q.chatCapabilities("sources", 0, 20)["items"])
			if len(sources) != 1 || num(sources[0], "configured_count") != 1 || num(sources[0], "enabled_count") != want {
				t.Fatal("source inventory includes template placeholders", sources)
			}
			// Counts describe the whole package even when the connection is on another page.
			for offset := 0; offset < len(rows); offset++ {
				item := workflowRecords(q.chatCapabilities("plugins", offset, 1)["items"])[0]
				if item["id"] == "synthetic_package" && num(item, "connection_count") != 1 {
					t.Fatal("pagination changed connection count", item)
				}
			}
		})
	}
}
