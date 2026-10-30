package server

import (
	"testing"
)

func syntheticToolsPackage(t *testing.T, version string, legacy bool) []byte {
	return testSourcePluginPackage(t, version, func(m M) {
		m["id"] = "synthetic_tools"
		permissions := []string{pluginWorkflowExecute, pluginFilesRead, pluginFilesWrite}
		tools := []pluginTool{{ID: "parse", Name: "Synthetic parser", Instructions: "Read the provided file", Version: 1, InputSchema: toolObject(M{}), OutputSchema: toolObject(M{}), Idempotent: true}}
		m["permissions"] = permissions
		if legacy {
			m["source_capabilities"] = []M{{"id": "files", "label": "Synthetic files", "direct_connection": true, "source_mode": "on_demand", "permissions": permissions, "tools": tools}}
		} else {
			delete(m, "source_capabilities")
			m["kind"] = "tools"
			m["source_mode"] = "on_demand"
			m["tools"] = tools
		}
	})
}
func TestToolPackageHasNoSourceOrConnection(t *testing.T) {
	s := testServer(t)
	p := uploadSourcePluginPackage(t, s, syntheticToolsPackage(t, "1.0.0", false), 201)
	if p["source_id"] != nil || !boolean(p, "enabled") {
		t.Fatal("Tool package requires connection", p)
	}
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM communication_sources WHERE id LIKE 'plugin_%'"), "n") != 0 {
			t.Fatal("Tool package created a source")
		}
		found := false
		for _, tool := range q.toolCatalog() {
			if tool["id"] == "synthetic_tools:parse" {
				found = true
			}
		}
		if !found {
			t.Fatal("Tool missing from catalog")
		}
		target := q.workflowOptionalTarget(workflowNode{Parameters: M{"package_id": "synthetic_tools", "component_id": "parse"}})
		if target == nil || target["id"] != "synthetic_tools:parse" {
			t.Fatal("Tool package unavailable to optional workflow calls", target)
		}
	})
	result := signedPluginPathCall(t, s, "synthetic_tools", str(p, "secret"), "tools_without_source_nonce", "workflow:component-claim", M{}, 200)
	if result["step"] != nil {
		t.Fatal(result)
	}
	signedPluginPathCall(t, s, "synthetic_tools", str(p, "secret"), "tools_status_without_source", "status", M{"status": "OK"}, 200)
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_tools/disable", M{}, 200)
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_tools/enable", M{}, 200)
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_tools/sources", M{"capability_id": "files", "label": "Unused"}, 409)
}
func TestToolPackageUpgradePreservesFilesAndToolIdentity(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	uploadSourcePluginPackage(t, s, syntheticToolsPackage(t, "1.0.0", true), 201)
	p := M(call(t, s, "POST", "/api/v1/admin/plugins/synthetic_tools/sources", M{"capability_id": "files", "label": "Synthetic old entry"}, 201).(map[string]any))
	id := str(p, "id")
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/enable", M{}, 200)
	var fileID string
	ragJob(t, s, func(q *request) {
		q.exec("INSERT INTO plugin_file_settings(plugin_id,project_ids) VALUES($1,'[]')", id)
		fileID = str(q.pluginFileSave(M{"id": id}, M{"filename": "synthetic.docx"}, []byte("Synthetic file"), nil), "id")
	})
	updated := uploadSourcePluginPackage(t, s, syntheticToolsPackage(t, "1.0.1", false), 200)
	if len(stringsArray(updated["reconfigure_ids"])) != 0 {
		t.Fatal("Tool package still asks for connection", updated)
	}
	ragJob(t, s, func(q *request) {
		row := q.one("SELECT * FROM plugin_installations WHERE id=$1", id)
		if row["source_id"] != nil || row["capability_id"] != nil || !boolean(row, "enabled") || obj(row, "package_manifest")["kind"] != "tools" {
			t.Fatal("Legacy runtime was not detached", row["source_id"], row["enabled"])
		}
		if q.one("SELECT plugin_id FROM plugin_files WHERE id=$1", fileID)["plugin_id"] != id {
			t.Fatal("File ownership changed")
		}
		if num(q.one("SELECT count(*) AS n FROM plugin_file_settings WHERE plugin_id=$1", id), "n") != 1 {
			t.Fatal("File grants lost")
		}
		if num(q.one("SELECT count(*) AS n FROM communication_sources WHERE id=$1 AND enabled AND NOT configuration_deleted", p["source_id"]), "n") != 0 {
			t.Fatal("Old source still visible")
		}
		found := false
		for _, tool := range q.toolCatalog() {
			if tool["id"] == id+":parse" {
				found = true
			}
		}
		if !found {
			t.Fatal("Saved tool identifier changed")
		}
	})
	// Later package updates also target retained runtimes without recreating sources.
	uploadSourcePluginPackage(t, s, syntheticToolsPackage(t, "1.0.2", false), 200)
	ragJob(t, s, func(q *request) {
		if q.one("SELECT package_version FROM plugin_installations WHERE id=$1", id)["package_version"] != "1.0.2" {
			t.Fatal("Retained runtime did not update")
		}
	})
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_tools/sources", M{"capability_id": "files", "label": "Unused"}, 409)
	call(t, s, "DELETE", "/api/v1/admin/plugins/"+id, nil, 204)
	ragJob(t, s, func(q *request) {
		if num(q.one("SELECT count(*) AS n FROM plugin_installations WHERE package_id='synthetic_tools'"), "n") != 0 {
			t.Fatal("Last legacy runtime left an unusable package holder")
		}
	})
	uploadSourcePluginPackage(t, s, syntheticToolsPackage(t, "1.0.2", false), 201)
}
func TestToolPackageRejectsConnectionAndIngestionDeclarations(t *testing.T) {
	raw := syntheticToolsPackage(t, "1.0.0", false)
	for _, field := range []string{"source_capabilities", "settings_fields", "auth_flows", "permissions"} {
		t.Run(field, func(t *testing.T) {
			bad := rewritePluginManifest(t, raw, func(m M) {
				switch field {
				case "permissions":
					m[field] = []string{pluginWorkflowExecute, pluginDocumentWrite}
				case "settings_fields":
					m[field] = []M{{"id": "url", "label": "Connection"}}
				case "auth_flows":
					m[field] = []M{{"id": "login"}}
				default:
					m[field] = []M{{"id": "source", "label": "Source"}}
				}
			})
			if _, _, err := inspectPluginPackage(bad); err == nil {
				t.Fatal("Connection declaration accepted")
			}
		})
	}
}
