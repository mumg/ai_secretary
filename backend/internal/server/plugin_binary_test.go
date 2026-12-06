package server

import (
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func binaryToolFixture(t *testing.T) (*Server, M) {
	t.Helper()
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	raw := rewritePluginManifest(t, syntheticToolsPackage(t, "1.0.0", false), func(m M) {
		m["file_transport"] = "binary"
		m["permissions"] = []string{pluginWorkflowExecute}
		m["tools"] = []pluginTool{
			{ID: "create", Name: "Synthetic generator", Instructions: "Create bytes", Version: 1, InputSchema: toolObject(M{"filename": M{"type": "string"}, "project_id": M{"type": "string", "format": "uuid"}, "destination": M{"type": "string"}}, "filename"), OutputSchema: M{"type": "object"}, SideEffects: true, Idempotent: true, BinaryOutput: true},
			syntheticReaderTool(),
		}
		m["file_readers"] = []pluginFileReader{syntheticReader()}
	})
	p := uploadSourcePluginPackage(t, s, raw, 201)
	return s, p
}
func binaryClaim(t *testing.T, s *Server, p M, tool string, args M) M {
	t.Helper()
	g := workflowLinear([]string{"core.trigger", str(p, "id") + ":" + tool, "core.finish"})
	g.Nodes[1].Parameters = args
	run := startStandaloneToolRun(t, s, g)
	s.drainWorkflow(context.Background(), run)
	return obj(ragReaderInvoke(t, s, p, "workflow:component-claim", M{}, 200), "step")
}
func binaryCompletion(step M, data string) M {
	return M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{}, "binary_output": M{"data_base64": base64.StdEncoding.EncodeToString([]byte(data))}}
}
func TestBinaryToolTemporaryDraftsSurviveRevisions(t *testing.T) {
	s, p := binaryToolFixture(t)
	ids := []string{}
	for _, content := range []string{"Synthetic first draft", "Synthetic corrected draft"} {
		step := binaryClaim(t, s, p, "create", M{"filename": "overview.pptx", "destination": "temporary"})
		ragReaderInvoke(t, s, p, "workflow:component-complete", binaryCompletion(step, content), 200)
		ragJob(t, s, func(q *request) {
			file := q.one("SELECT * FROM plugin_files WHERE operation_id=$1", step["id"])
			if file["storage_kind"] != "temporary" || str(file, "project_id") != "" || string(q.pluginFileReadBytes(file)) != content {
				t.Fatal("Draft was not saved in core temporary storage", file)
			}
			ids = append(ids, str(file, "id"))
		})
	}
	if ids[0] == ids[1] {
		t.Fatal("Revision overwrote the first draft")
	}
	for _, id := range ids {
		metadata := M(call(t, s, "GET", "/api/v1/files/"+id, nil, 200).(map[string]any))
		if metadata["id"] != id || metadata["filename"] != "overview.pptx" || metadata["sha256"] == nil || metadata["storage_key"] != nil {
			t.Fatal("Native opening metadata missing or discloses local path", metadata)
		}
	}
	call(t, s, "DELETE", "/api/v1/admin/plugin-files/"+str(p, "id")+"/"+ids[0], nil, 200)
	call(t, s, "GET", "/api/v1/files/"+ids[0], nil, 404)
	call(t, s, "GET", "/api/v1/files/"+ids[1], nil, 200)
}
func TestBinaryToolHostOwnsFilesAndCompletionReplay(t *testing.T) {
	s, p := binaryToolFixture(t)
	project := M(call(t, s, "POST", "/api/v1/admin/tags", M{"name": "Synthetic output project"}, 201).(map[string]any))
	step := binaryClaim(t, s, p, "create", M{"filename": "output.docx", "destination": "project", "project_id": project["id"]})
	if len(step) == 0 || step["input"] != nil || obj(step, "parameters")["project_id"] != nil || obj(step, "parameters")["destination"] != nil {
		t.Fatal("Host routing/envelope leaked to converter", step)
	}
	for _, action := range []string{"list", "read", "write"} {
		ragReaderInvoke(t, s, p, "files:"+action, M{}, 403)
	}
	call(t, s, "PUT", "/api/v1/admin/plugin-files/"+str(p, "id")+"/storage", M{"project_ids": []string{str(project, "id")}}, 409)
	body := binaryCompletion(step, "Synthetic binary document")
	ragReaderInvoke(t, s, p, "workflow:component-complete", body, 200)
	ragReaderInvoke(t, s, p, "workflow:component-complete", body, 200)
	ragReaderInvoke(t, s, p, "workflow:component-complete", binaryCompletion(step, "Changed binary document"), 409)
	var fileID string
	ragJob(t, s, func(q *request) {
		file := q.one("SELECT * FROM plugin_files WHERE operation_id=$1", step["id"])
		fileID = str(file, "id")
		if file["storage_kind"] != "project" || file["project_id"] != project["id"] {
			t.Fatal(file)
		}
		output := q.one("SELECT output FROM wf_steps WHERE id=$1", step["id"])["output"]
		if strings.Contains(string(workflowJSON(output)), "data_base64") || strings.Contains(string(workflowJSON(output)), "Synthetic binary") {
			t.Fatal("Bytes persisted in workflow")
		}
		if num(q.one("SELECT count(*) AS n FROM plugin_files"), "n") != 1 {
			t.Fatal("Duplicate file")
		}
		if len(workflowRecords(q.hostFileList(M{"project_id": project["id"]})["items"])) != 1 {
			t.Fatal("Host file inventory missing")
		}
	})
	read := binaryClaim(t, s, p, "read_file", M{"file_id": fileID})
	if str(obj(obj(read, "binary_inputs"), fileID), "data_base64") != base64.StdEncoding.EncodeToString([]byte("Synthetic binary document")) {
		t.Fatal("Input bytes missing")
	}
	call(t, s, "DELETE", "/api/v1/admin/plugin-files/"+str(p, "id")+"/"+fileID, nil, 200)
	ragReaderInvoke(t, s, p, "workflow:component-complete", body, 409)
}
func TestBinaryToolRejectsCancelledExpiredAndUndeclaredOutput(t *testing.T) {
	for _, scenario := range []string{"cancelled", "expired", "wrong-token", "routing-injection", "read-only"} {
		t.Run(scenario, func(t *testing.T) {
			s, p := binaryToolFixture(t)
			tool, args := "create", M{"filename": "output.docx"}
			if scenario == "read-only" {
				var id string
				ragJob(t, s, func(q *request) {
					id = str(q.saveToolFile(p, M{"filename": "input.docx"}, []byte("Input bytes"), nil, true), "id")
				})
				tool, args = "read_file", M{"file_id": id}
			}
			step := binaryClaim(t, s, p, tool, args)
			body := binaryCompletion(step, "Output bytes")
			status := 409
			switch scenario {
			case "cancelled":
				ragJob(t, s, func(q *request) { q.workflowCancel(q.wfOne("SELECT * FROM wf_runs WHERE id=$1", step["run_id"]), true) })
			case "expired":
				policySQL(t, s, "UPDATE wf_steps SET lease_until=now()-interval '1 second' WHERE id=$1", step["id"])
			case "wrong-token":
				body["lease_token"] = newID()
			case "routing-injection":
				obj(body, "binary_output")["filename"] = "other.docx"
				status = 422
			case "read-only":
				status = 422
				body["result"] = M{"text": "Converted", "truncated": false}
			}
			ragReaderInvoke(t, s, p, "workflow:component-complete", body, status)
			ragJob(t, s, func(q *request) {
				if num(q.one("SELECT count(*) AS n FROM plugin_files WHERE operation_id=$1", step["id"]), "n") != 0 {
					t.Fatal("Unauthorized output saved")
				}
			})
		})
	}
}
func TestBinaryToolCannotReadOrWriteHostFilesystem(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	directory, err := filepath.EvalSymlinks(t.TempDir())
	check(err)
	secret := filepath.Join(t.TempDir(), "source.docx")
	check(os.WriteFile(secret, []byte("Synthetic private bytes"), 0600))
	entry := filepath.Join(directory, "processor.cjs")
	script := `const fs=require('node:fs');for(const action of [()=>fs.readFileSync(process.env.INPUT),()=>fs.writeFileSync('output.docx','x'),()=>fs.readFileSync('runtime-config.json')]){try{action();process.exit(2)}catch(e){if(e.code!=='ERR_ACCESS_DENIED')process.exit(3)}}`
	check(os.WriteFile(entry, []byte(script), 0600))
	check(os.WriteFile(filepath.Join(directory, "runtime-config.json"), []byte("{}"), 0600))
	command := exec.Command(node, pluginNodeArgs(node, directory, "processor.cjs", "", nil)...)
	command.Dir = directory
	command.Env = append(os.Environ(), "INPUT="+secret)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Binary processor filesystem isolation: %v %s", err, output)
	}
}

func TestBinaryToolManifestRejectsFilesystemPermissionsAndConfiguration(t *testing.T) {
	for _, scenario := range []string{"files.read", "files.write", "configuration", "undeclared-output"} {
		t.Run(scenario, func(t *testing.T) {
			raw := rewritePluginManifest(t, syntheticToolsPackage(t, "1.0.0", false), func(m M) {
				m["file_transport"] = "binary"
				m["permissions"] = []string{pluginWorkflowExecute}
				switch scenario {
				case "configuration":
					m["settings_fields"] = []M{{"id": "folder", "label": "Folder"}}
				case "undeclared-output":
					delete(m, "file_transport")
					tools := []pluginTool{{ID: "create", Name: "Create", Version: 1, Instructions: "Create", InputSchema: toolObject(M{}), OutputSchema: toolObject(M{}), SideEffects: true, Idempotent: true, BinaryOutput: true}}
					m["tools"] = tools
				default:
					m["permissions"] = []string{pluginWorkflowExecute, scenario}
				}
			})
			if _, _, err := inspectPluginPackage(raw); err == nil {
				t.Fatal("Unsafe binary manifest accepted")
			}
		})
	}
}
func TestBinaryToolUpgradeRemovesFileGrantsWithoutDisabling(t *testing.T) {
	s := testServer(t)
	uploadSourcePluginPackage(t, s, syntheticToolsPackage(t, "1.0.0", false), 201)
	raw := rewritePluginManifest(t, syntheticToolsPackage(t, "1.0.1", false), func(m M) { m["file_transport"] = "binary"; m["permissions"] = []string{pluginWorkflowExecute} })
	p := uploadSourcePluginPackage(t, s, raw, 200)
	if !boolean(p, "enabled") {
		t.Fatal("Permission reduction disabled converter")
	}
	ragJob(t, s, func(q *request) {
		row := q.one("SELECT permissions FROM plugin_installations WHERE id=$1", p["id"])
		if len(stringsArray(row["permissions"])) != 1 {
			t.Fatal(row)
		}
	})
}

func TestChatStopCancelsOwnedPluginLeaseAndNestedContext(t *testing.T) {
	s, plugin := binaryToolFixture(t)
	start := func() (string, M) {
		turn := M(call(t, s, "POST", "/api/v1/chat/requests", M{"query": "Synthetic ownership check"}, 202).(map[string]any))
		var childID string
		policyJob(t, s, func(q *request) {
			q.workflowSeed()
			def := q.workflowDefinition("builtin.chat")
			env := M{"date": q.now(), "source": M{}, "sender": nil, "participants": []any{}, "title": "Synthetic workflow", "original": M{}, "context": M{}}
			rootGraph := workflowLinear([]string{"core.trigger", "core.finish"})
			root := q.workflowStart(def, rootGraph, rootGraph.Nodes[0].ID, env, newID(), "live", "chat", str(turn, "id"), "", nil)
			graph := workflowLinear([]string{"core.trigger", str(plugin, "id") + ":create", "core.finish"})
			graph.Nodes[1].Parameters = M{"filename": "synthetic.txt"}
			child := q.workflowStart(def, graph, graph.Nodes[0].ID, env, newID(), "live", "event", newID(), "", root["id"])
			childID = str(child, "id")
			if q.workflowChatRequestID(child) != str(turn, "id") {
				t.Fatal("child did not inherit chat ownership")
			}
		})
		s.drainWorkflow(t.Context(), childID)
		step := obj(ragReaderInvoke(t, s, plugin, "workflow:component-claim", M{}, 200), "step")
		if step["run_id"] != childID || step["watch_cancel"] != true {
			t.Fatal("missing cancellation scope", step)
		}
		return str(turn, "id"), M{"step_id": step["id"], "lease_token": step["lease_token"]}
	}
	first, firstLease := start()
	second, secondLease := start()
	firstCtx, endFirst := s.chatCancellationContext(t.Context(), first)
	defer endFirst()
	secondCtx, endSecond := s.chatCancellationContext(t.Context(), second)
	defer endSecond()
	active := func(lease M) bool {
		return boolean(ragReaderInvoke(t, s, plugin, "workflow:component-status", lease, 200), "active")
	}
	if !active(firstLease) || !active(secondLease) {
		t.Fatal("new leases inactive")
	}
	listed := M(call(t, s, "GET", "/api/v1/chat/requests/"+first+"/execution", nil, 200).(map[string]any))
	visible := false
	for _, step := range workflowRecords(listed["active"]) {
		if step["id"] == firstLease["step_id"] {
			visible = true
		}
	}
	if !visible {
		t.Fatal("nested plugin operation missing from chat execution")
	}
	stopped := M(call(t, s, "POST", "/api/v1/chat/requests/"+first+"/control", M{"action": "cancel"}, 200).(map[string]any))
	if len(workflowRecords(stopped["active"])) != 0 {
		t.Fatal("cancelled steps still active")
	}
	select {
	case <-firstCtx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("chat execution survived Stop")
	}
	if active(firstLease) || !active(secondLease) || secondCtx.Err() != nil {
		t.Fatal("Stop crossed chat ownership boundary")
	}
}
