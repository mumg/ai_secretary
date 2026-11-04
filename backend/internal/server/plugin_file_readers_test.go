package server

import "testing"

func syntheticReaderTool() pluginTool {
	return pluginTool{ID: "read_file", Name: "Synthetic reader", Instructions: "Read a synthetic host file", Version: 1, InputSchema: toolObject(M{"file_id": M{"type": "string", "format": "uuid"}}, "file_id"), OutputSchema: toolObject(M{"text": M{"type": "string"}, "truncated": M{"type": "boolean"}}, "text", "truncated"), Idempotent: true}
}
func syntheticReader() pluginFileReader {
	return pluginFileReader{ToolID: "read_file", Extensions: []string{".docx"}, MIMETypes: []string{"application/vnd.openxmlformats-officedocument.wordprocessingml.document"}, MaxFileBytes: 16 << 20}
}
func readerTestPackage(t *testing.T, version string, root bool, edit func(M)) []byte {
	return testSourcePluginPackage(t, version, func(m M) {
		permissions := []string{pluginWorkflowExecute, pluginFilesRead}
		m["permissions"] = permissions
		scope := M{"id": "files", "label": "Synthetic files", "direct_connection": true, "source_mode": "on_demand", "permissions": permissions, "tools": []pluginTool{syntheticReaderTool()}, "file_readers": []pluginFileReader{syntheticReader()}}
		if edit != nil {
			edit(scope)
		}
		if root {
			delete(m, "source_capabilities")
			for _, key := range []string{"tools", "file_readers", "permissions", "source_mode"} {
				m[key] = scope[key]
			}
		} else {
			m["source_capabilities"] = []M{scope}
		}
	})
}
func TestPluginFileReadersPackageValidation(t *testing.T) {
	for _, root := range []bool{false, true} {
		if _, _, err := inspectPluginPackage(readerTestPackage(t, "1.0.0", root, nil)); err != nil {
			t.Fatal("valid declaration rejected", err)
		}
		for name, change := range map[string]func(*pluginFileReader){
			"unknown tool":        func(r *pluginFileReader) { r.ToolID = "missing" },
			"empty extensions":    func(r *pluginFileReader) { r.Extensions = nil },
			"wildcard extension":  func(r *pluginFileReader) { r.Extensions = []string{".*"} },
			"path extension":      func(r *pluginFileReader) { r.Extensions = []string{"../docx"} },
			"uppercase extension": func(r *pluginFileReader) { r.Extensions = []string{".DOCX"} },
			"duplicate extension": func(r *pluginFileReader) { r.Extensions = []string{".docx", ".docx"} },
			"empty MIME":          func(r *pluginFileReader) { r.MIMETypes = nil },
			"wildcard MIME":       func(r *pluginFileReader) { r.MIMETypes = []string{"application/*"} },
			"MIME parameters":     func(r *pluginFileReader) { r.MIMETypes = []string{"text/plain; charset=utf-8"} },
			"duplicate MIME":      func(r *pluginFileReader) { r.MIMETypes = []string{"text/plain", "text/plain"} },
			"zero size":           func(r *pluginFileReader) { r.MaxFileBytes = 0 },
			"oversized":           func(r *pluginFileReader) { r.MaxFileBytes = maxPluginFileBytes + 1 },
		} {
			t.Run(name, func(t *testing.T) {
				raw := readerTestPackage(t, "1.0.0", root, func(m M) { r := syntheticReader(); change(&r); m["file_readers"] = []pluginFileReader{r} })
				if _, _, err := inspectPluginPackage(raw); err == nil {
					t.Fatal("invalid declaration accepted")
				}
			})
		}
		for name, edit := range map[string]func(M){
			"missing text output": func(m M) {
				tool := syntheticReaderTool()
				tool.OutputSchema = toolObject(M{})
				m["tools"] = []pluginTool{tool}
			},
			"optional truncation": func(m M) {
				tool := syntheticReaderTool()
				tool.OutputSchema = toolObject(M{"text": M{"type": "string"}, "truncated": M{"type": "boolean"}}, "text")
				m["tools"] = []pluginTool{tool}
			},
			"missing permission": func(m M) { m["permissions"] = []string{pluginWorkflowExecute} },
			"duplicate reader":   func(m M) { m["file_readers"] = []pluginFileReader{syntheticReader(), syntheticReader()} },
			"writing tool":       func(m M) { tool := syntheticReaderTool(); tool.SideEffects = true; m["tools"] = []pluginTool{tool} },
			"nonidempotent tool": func(m M) { tool := syntheticReaderTool(); tool.Idempotent = false; m["tools"] = []pluginTool{tool} },
			"missing file argument": func(m M) {
				tool := syntheticReaderTool()
				tool.InputSchema = toolObject(M{})
				m["tools"] = []pluginTool{tool}
			},
			"extra required argument": func(m M) {
				tool := syntheticReaderTool()
				tool.InputSchema = toolObject(M{"file_id": M{"type": "string"}, "password": M{"type": "string"}}, "file_id", "password")
				m["tools"] = []pluginTool{tool}
			},
			"unknown declaration key": func(m M) {
				m["file_readers"] = []M{{"tool_id": "read_file", "extensions": []string{".docx"}, "mime_types": []string{"text/plain"}, "max_file_bytes": 100, "command": "unexpected"}}
			},
		} {
			t.Run(name, func(t *testing.T) {
				if _, _, err := inspectPluginPackage(readerTestPackage(t, "1.0.0", root, edit)); err == nil {
					t.Fatal("invalid reader accepted")
				}
			})
		}
	}
	// A capability never acquires another source's file reader declarations.
	if sourcePluginManifest(M{"file_readers": []pluginFileReader{syntheticReader()}}, M{})["file_readers"] != nil {
		t.Fatal("package reader leaked into capability")
	}
}
func TestPluginFileReadersCatalogUpgradeAndDisable(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	uploadSourcePluginPackage(t, s, readerTestPackage(t, "1.0.0", false, func(m M) { delete(m, "file_readers") }), 201)
	source := M(call(t, s, "POST", "/api/v1/admin/plugins/sample_wiki/sources", M{"capability_id": "files", "label": "Synthetic reader"}, 201).(map[string]any))
	id := str(source, "id")
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/configure:complete", M{}, 200)
	catalog := func() []M {
		return workflowRecords(M(call(t, s, "GET", "/api/v1/tools", nil, 200).(map[string]any))["items"])
	}
	published := func() M {
		for _, tool := range catalog() {
			if tool["id"] == id+":read_file" {
				return tool
			}
		}
		return nil
	}
	if tool := published(); tool == nil || tool["file_reader"] != nil {
		t.Fatal("legacy reader changed", tool)
	}
	uploadSourcePluginPackage(t, s, readerTestPackage(t, "1.0.1", false, nil), 200)
	reader := obj(published(), "file_reader")
	if reader["tool_id"] != id+":read_file" || len(stringsArray(reader["extensions"])) != 1 || stringsArray(reader["extensions"])[0] != ".docx" {
		t.Fatal("reader metadata missing", reader)
	}
	list := M(call(t, s, "GET", "/api/v1/admin/plugins", nil, 200).(map[string]any))
	found := false
	for _, p := range workflowRecords(list["items"]) {
		if p["id"] == id {
			found = true
			if len(workflowRecords(p["file_readers"])) != 1 || !boolean(p, "configuration_complete") || !boolean(p, "enabled") {
				t.Fatal("upgrade reset configuration or lost metadata", p)
			}
		}
	}
	if !found {
		t.Fatal("source missing")
	}
	policySQL(t, s, "UPDATE plugin_installations SET permissions=$2 WHERE id=$1", id, workflowJSON([]string{pluginWorkflowExecute}))
	if len(obj(published(), "file_reader")) != 0 {
		t.Fatal("reader published after read permission was revoked")
	}
	policySQL(t, s, "UPDATE plugin_installations SET permissions=$2 WHERE id=$1", id, workflowJSON([]string{pluginWorkflowExecute, pluginFilesRead}))
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/disable", M{}, 200)
	if published() != nil {
		t.Fatal("disabled reader published")
	}
	call(t, s, "POST", "/api/v1/admin/plugins/"+id+"/enable", M{}, 200)
	uploadSourcePluginPackage(t, s, readerTestPackage(t, "1.0.2", false, func(m M) { delete(m, "file_readers") }), 200)
	if tool := published(); tool == nil || tool["file_reader"] != nil {
		t.Fatal("removed declaration remained in catalog", tool)
	}
}
