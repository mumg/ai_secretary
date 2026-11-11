package server

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func workspaceFixture(t *testing.T) (*Server, M) {
	t.Helper()
	s, plugin := binaryToolFixture(t)
	policySQL(t, s, `UPDATE plugin_installations SET package_manifest=jsonb_set(package_manifest::jsonb,'{workspace_files}','true') WHERE id=$1`, plugin["id"])
	return s, plugin
}

func TestPluginWorkspaceAcceptsTwoGiBAndCoreOwnsSnapshot(t *testing.T) {
	s, plugin := workspaceFixture(t)
	step := binaryClaim(t, s, plugin, "create", M{"filename": "large.pptx"})
	workspace := obj(step, "workspace")
	if step["binary_inputs"] != nil || num(workspace, "max_file_bytes") != 2<<30 {
		t.Fatal("workspace transport fell back to inline bytes", workspace)
	}
	relative := str(workspace, "output_directory") + "/large.pptx"
	output := filepath.Join(str(workspace, "root"), filepath.FromSlash(relative))
	file := must(os.Create(output))
	check(file.Truncate(2 << 30)) // A real boundary transfer without a 2 GiB heap allocation.
	check(file.Close())
	body := M{"step_id": step["id"], "lease_token": step["lease_token"], "result": M{}, "file_output": M{"path": relative}}
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", body, 200)
	var saved M
	ragJob(t, s, func(q *request) {
		saved = q.one("SELECT * FROM plugin_files WHERE operation_id=$1", step["id"])
		if num(saved, "size_bytes") != 2<<30 {
			t.Fatal("2 GiB result was not fully saved", saved)
		}
	})
	check(os.WriteFile(output, []byte("Changed plugin working file"), 0600))
	ragJob(t, s, func(q *request) {
		root := q.pluginFileRoot()
		defer root.Close()
		info := must(root.Stat(str(saved, "storage_key")))
		if info.Size() != 2<<30 {
			t.Fatal("plugin changed a file already accepted by the core")
		}
	})
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", body, 409)
}

func TestPluginWorkspaceCopiesInputAndRejectsForeignOutput(t *testing.T) {
	s, plugin := workspaceFixture(t)
	var input M
	ragJob(t, s, func(q *request) {
		input = q.saveToolFile(M{}, M{"filename": "input.docx"}, []byte("Synthetic immutable input"), nil, true)
	})
	step := binaryClaim(t, s, plugin, "read_file", M{"file_id": input["id"]})
	workspace := obj(step, "workspace")
	copy := obj(obj(workspace, "inputs"), str(input, "id"))
	filename := filepath.Join(str(workspace, "root"), filepath.FromSlash(str(copy, "path")))
	if string(must(os.ReadFile(filename))) != "Synthetic immutable input" {
		t.Fatal("input was not materialized before claim")
	}
	check(os.WriteFile(filename, []byte("Modified private copy"), 0600))
	ragJob(t, s, func(q *request) {
		if string(q.pluginFileReadBytes(q.one("SELECT * FROM plugin_files WHERE id=$1", input["id"]))) != "Synthetic immutable input" {
			t.Fatal("plugin modified the original")
		}
	})
	create := binaryClaim(t, s, plugin, "create", M{"filename": "out.pptx"})
	for _, path := range []string{"../outside.pptx", str(copy, "path"), "calls/00000000-0000-4000-8000-000000000001/outputs/file.pptx"} {
		ragReaderInvoke(t, s, plugin, "workflow:component-complete", M{"step_id": create["id"], "lease_token": create["lease_token"], "result": M{}, "file_output": M{"path": path}}, 422)
	}
}

func TestPluginWorkspaceNodeIsolationAndPersistentCache(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js unavailable")
	}
	base := t.TempDir()
	first := must(pluginWorkspaceDirectory(base, "synthetic_first"))
	second := must(pluginWorkspaceDirectory(base, "synthetic_second"))
	check(os.WriteFile(filepath.Join(second, "private.txt"), []byte("Synthetic other plugin"), 0600))
	code := `const fs=require('node:fs'),path=require('node:path');fs.writeFileSync(path.join(process.env.SECRETARY_PLUGIN_WORKSPACE,'cache','item'),'cached');for(const op of [()=>fs.readFileSync(process.argv[2]),()=>fs.symlinkSync(process.argv[2],process.argv[3]),()=>fs.linkSync(process.argv[2],process.argv[3])]){try{op();process.exitCode=9}catch(e){if(e.code!=='ERR_ACCESS_DENIED')throw e;}}`
	packageDir := must(filepath.EvalSymlinks(t.TempDir()))
	check(os.WriteFile(filepath.Join(packageDir, "plugin.cjs"), []byte(code), 0600))
	check(os.Symlink(filepath.Join(second, "private.txt"), filepath.Join(first, "escape")))
	if preparePluginWorkspaceRuntime(packageDir, first) == nil {
		t.Fatal("workspace with a pre-existing link was accepted")
	}
	check(os.Remove(filepath.Join(first, "escape")))
	check(preparePluginWorkspaceRuntime(packageDir, first))
	command := exec.CommandContext(t.Context(), node, append(pluginNodeArgs(node, packageDir, "plugin.cjs", "", nil, first), filepath.Join(second, "private.txt"), filepath.Join(first, "escape"))...)
	command.Env = append(os.Environ(), "SECRETARY_PLUGIN_WORKSPACE="+first)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("sandbox did not isolate plugin directories: %v %s", err, output)
	}
	if string(must(os.ReadFile(filepath.Join(must(pluginWorkspaceDirectory(base, "synthetic_first")), "cache/item")))) != "cached" {
		t.Fatal("cache did not survive workspace reopening")
	}
}

func TestPluginFileCleanupRetainsSessionsAndReleasesOrphans(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	session := M(call(t, s, "POST", "/api/v1/chat/sessions", M{}, 201).(map[string]any))
	var keep, unused M
	ragJob(t, s, func(q *request) {
		keep = q.saveToolFile(M{}, M{"filename": "kept.pptx"}, []byte("Synthetic retained file"), nil, true)
		unused = q.saveToolFile(M{}, M{"filename": "unused.pptx"}, []byte("Synthetic orphan"), nil, true)
		q.exec("INSERT INTO chat_session_files(session_id,file_id) VALUES($1,$2)", session["id"], keep["id"])
		q.exec("UPDATE plugin_files SET created_at=now()-interval '2 hours'")
		q.cleanupPluginFiles()
	})
	call(t, s, "GET", "/api/v1/files/"+str(keep, "id"), nil, 200)
	call(t, s, "GET", "/api/v1/files/"+str(unused, "id"), nil, 404)
	ragJob(t, s, func(q *request) {
		row := q.one("SELECT storage_key FROM plugin_files WHERE id=$1", unused["id"])
		root := q.pluginFileRoot()
		defer root.Close()
		if _, err := root.Stat(str(row, "storage_key")); !os.IsNotExist(err) {
			t.Fatal("orphan bytes were not removed after metadata commit", err)
		}
	})
	policySQL(t, s, "DELETE FROM chat_sessions WHERE id=$1", session["id"])
	ragJob(t, s, func(q *request) { q.cleanupPluginFiles() })
	call(t, s, "GET", "/api/v1/files/"+str(keep, "id"), nil, 404)
}

func TestBinaryToolCompletionAboveOldJSONLimit(t *testing.T) {
	s, plugin := binaryToolFixture(t)
	step := binaryClaim(t, s, plugin, "create", M{"filename": "synthetic.pptx"})
	body := binaryCompletion(step, strings.Repeat("s", 4<<20))
	ragReaderInvoke(t, s, plugin, "workflow:component-complete", body, 200)
	s.drainWorkflow(context.Background(), str(step, "run_id"))
}

func TestStoppedFilePluginMakesLeasedCallFailWithoutWaitingForExpiry(t *testing.T) {
	s, plugin := workspaceFixture(t)
	step := binaryClaim(t, s, plugin, "create", M{"filename": "stopped.pptx"})
	ragJob(t, s, func(q *request) {
		digest := str(q.one("SELECT package_sha256 FROM plugin_installations WHERE id=$1", plugin["id"]), "package_sha256")
		q.failStoppedPluginFileCalls(str(plugin, "id"), digest)
		row := q.one("SELECT state,error,lease_token FROM wf_steps WHERE id=$1", step["id"])
		if row["state"] != "FAILED" || row["lease_token"] != nil || !strings.Contains(str(row, "error"), "не приняло файл") {
			t.Fatal("dead processor left its chat waiting", row)
		}
	})
}
