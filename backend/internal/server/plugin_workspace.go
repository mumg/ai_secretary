package server

import (
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"encoding/hex"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

//go:embed plugin_workspace_guard.cjs
var pluginWorkspaceGuard []byte

func preparePluginWorkspaceRuntime(directory, workspace string) error {
	if err := filepath.WalkDir(workspace, func(_ string, item os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if item.Type()&os.ModeSymlink != 0 {
			return os.ErrPermission
		}
		return nil
	}); err != nil {
		return err
	}
	file, err := os.OpenFile(filepath.Join(directory, ".secretary-workspace-guard.cjs"), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, err = file.Write(pluginWorkspaceGuard)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}

func pluginWorkspaceDirectory(data, id string) (string, error) {
	if !sourceID.MatchString(id) {
		return "", os.ErrPermission
	}
	base := filepath.Join(data, "plugin-workspaces")
	if err := os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	base, err := filepath.EvalSymlinks(base)
	if err != nil {
		return "", err
	}
	directory := filepath.Join(base, id)
	if err := os.MkdirAll(directory, 0700); err != nil {
		return "", err
	}
	info, err := os.Lstat(directory)
	if err != nil {
		return "", err
	}
	if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return "", os.ErrPermission
	}
	for _, name := range []string{"calls", "cache", "tmp"} {
		if err := os.MkdirAll(filepath.Join(directory, name), 0700); err != nil {
			return "", err
		}
	}
	return directory, nil
}

func (q *request) preparePluginWorkspace(plugin, step M) (workspace M, problem string) {
	defer func() {
		if caught := recover(); caught != nil {
			switch err := caught.(type) {
			case apiError:
				if err.Status >= 500 {
					panic(caught)
				}
				workspace, problem = nil, err.Detail
			case *os.PathError:
				workspace, problem = nil, "Не удалось подготовить файлы в рабочей папке плагина"
			default:
				panic(caught)
			}
		}
	}()
	return q.pluginWorkspaceClaim(plugin, step), ""
}

// The core copies snapshots into this installation's directory. No core store
// paths, credentials or another installation's directory are passed to it.
func (q *request) pluginWorkspaceClaim(plugin, step M) M {
	directory := must(pluginWorkspaceDirectory(q.server.Config.DataDir, str(plugin, "id")))
	root := must(os.OpenRoot(directory))
	defer root.Close()
	prefix := path.Join("calls", str(step, "id"))
	check(root.MkdirAll(prefix+"/inputs", 0700))
	check(root.MkdirAll(prefix+"/outputs", 0700))
	inputs := M{}
	for _, id := range q.pluginInputIDs(step) {
		var reader io.ReadCloser
		var file M
		if rows := q.rows("SELECT * FROM plugin_files WHERE id=$1 AND deleted_at IS NULL FOR UPDATE", id); len(rows) > 0 {
			q.referenceChatFile(id, step["id"])
			file = q.pluginFileMetadata(rows[0])
			store := q.pluginFileRoot()
			reader = must(store.Open(str(rows[0], "storage_key")))
			store.Close()
		} else {
			input := q.pluginSourceFileInput(plugin, step, id)
			if input == nil {
				input = q.pluginRAGFileInput(plugin, step, id)
			}
			if input == nil {
				input = q.pluginSkillFileInput(step, id)
			}
			if input == nil {
				fail(404, q.pluginInputFileProblem(step, id))
			}
			file = obj(input, "file")
			reader = io.NopCloser(base64.NewDecoder(base64.StdEncoding, strings.NewReader(str(input, "data_base64"))))
		}
		name := id + path.Ext(str(file, "filename"))
		relative := prefix + "/inputs/" + name
		target := must(root.OpenFile(relative+".partial", os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0600))
		hash := sha256.New()
		copied, err := io.Copy(io.MultiWriter(target, hash), io.LimitReader(reader, maxPluginFileBytes+1))
		reader.Close()
		closeErr := target.Close()
		if err != nil || closeErr != nil || copied < 1 || copied > maxPluginFileBytes {
			_ = root.Remove(relative + ".partial")
			check(err)
			check(closeErr)
			fail(413, "Input file exceeds 2 GiB")
		}
		if expected := str(file, "sha256"); expected != "" && expected != hex.EncodeToString(hash.Sum(nil)) {
			_ = root.Remove(relative + ".partial")
			fail(409, "Input file integrity check failed")
		}
		check(root.Rename(relative+".partial", relative))
		inputs[id] = M{"path": relative, "file": file}
	}
	scope := q.pluginWorkspaceScope(step)
	return M{"root": directory, "inputs": inputs, "output_directory": prefix + "/outputs",
		"cache_directory": "cache", "scope_directory": path.Join("cache", "work", hash(scope)), "max_file_bytes": maxPluginFileBytes}
}

// Related calls share private working data inside a single chat session, MCP
// workspace, or root workflow. The scope comes from the leased run, not arguments.
func (q *request) pluginWorkspaceScope(step M) string {
	run := q.wfOne(`SELECT object_type,object_id FROM wf_runs WHERE id=$1`, step["run_id"])
	if run["object_type"] == "chat" && validUUID(str(run, "object_id")) {
		rows := q.rows(`SELECT session_id FROM chat_requests WHERE id=$1`, run["object_id"])
		if len(rows) == 1 && validUUID(str(rows[0], "session_id")) {
			return "chat:" + str(rows[0], "session_id")
		}
	}
	root := q.wfOne(`WITH RECURSIVE lineage AS (
		SELECT id,parent_id FROM wf_runs WHERE id=$1
		UNION ALL
		SELECT parent.id,parent.parent_id FROM wf_runs parent JOIN lineage child ON parent.id=child.parent_id
	) SELECT id FROM lineage WHERE parent_id IS NULL`, step["run_id"])
	return "workflow:" + str(root, "id")
}

func (q *request) pluginWorkspaceOutput(plugin, step, descriptor M, parameters M) M {
	if !boolean(obj(plugin, "package_manifest"), "workspace_files") {
		fail(403, "Workspace file transport is not declared")
	}
	relative := str(descriptor, "path")
	prefix := path.Join("calls", str(step, "id"), "outputs") + "/"
	if !strings.HasPrefix(relative, prefix) || path.Clean(relative) != relative || strings.Contains(relative, "\\") {
		fail(422, "Output must be inside the current call's output directory")
	}
	directory := must(pluginWorkspaceDirectory(q.server.Config.DataDir, str(plugin, "id")))
	root := must(os.OpenRoot(directory))
	defer root.Close()
	file := must(root.Open(relative))
	defer file.Close()
	info := must(file.Stat())
	if !info.Mode().IsRegular() || info.Size() < 1 || info.Size() > maxPluginFileBytes {
		fail(413, "Output file must be between 1 byte and 2 GiB")
	}
	media := q.editorFileMedia(plugin, str(parameters, "filename"))
	return q.saveToolFileStream(plugin, pick(parameters, "filename", "destination", "project_id", "file_id"), file, info.Size(), step["id"], true, media)
}

func (q *request) retirePluginFileCalls(pluginID, digest string) {
	for _, step := range q.wfRows(`SELECT s.id,s.run_id,s.node_id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id
 WHERE s.state='WAITING_PLUGIN' AND s.operation->>'plugin_id'=$1 AND s.operation->>'digest'<>$2
 AND r.state NOT IN ('COMPLETED','FAILED','REJECTED','CANCELLED') FOR UPDATE OF s,r`, pluginID, digest) {
		message := "Файловый плагин обновлён до принятия результата. Сохранённые файлы не изменены; используйте текущий инструмент для продолжения."
		q.wfExec("UPDATE wf_steps SET state='FAILED',error=$2,lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1", step["id"], message)
		q.wfHistory(step["run_id"], step["id"], str(step, "node_id"), "component_error", M{"message": message, "outcome_unknown": false})
		q.workflowRunState(q.wfOne("SELECT * FROM wf_runs WHERE id=$1", step["run_id"]))
	}
}

func (q *request) failStoppedPluginFileCalls(pluginID, digest string) {
	plugins := q.rows("SELECT package_manifest FROM plugin_installations WHERE id=$1", pluginID)
	if len(plugins) == 0 || !pluginBinary(plugins[0]) {
		return
	}
	for _, step := range q.wfRows(`SELECT s.id,s.run_id,s.node_id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id
 WHERE s.state='WAITING_PLUGIN' AND s.lease_token IS NOT NULL AND s.operation->>'plugin_id'=$1 AND s.operation->>'digest'=$2
 AND r.state NOT IN ('COMPLETED','FAILED','REJECTED','CANCELLED') FOR UPDATE OF s,r`, pluginID, digest) {
		message := "Файловый плагин остановился до передачи результата. Ядро не приняло файл; выполненное создание не подтверждено."
		q.wfExec("UPDATE wf_steps SET state='FAILED',error=$2,lease_token=NULL,lease_until=NULL,updated_at=now() WHERE id=$1", step["id"], message)
		q.wfHistory(step["run_id"], step["id"], str(step, "node_id"), "component_error", M{"message": message, "outcome_unknown": false})
		q.workflowRunState(q.wfOne("SELECT * FROM wf_runs WHERE id=$1", step["run_id"]))
	}
}
