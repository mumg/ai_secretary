package server

import (
	"context"
	"log/slog"
	"os"
	"path"
	"path/filepath"
	"time"
)

func (q *request) referenceChatFile(fileID string, operation any) {
	if operation != nil {
		q.exec(`INSERT INTO chat_session_files(session_id,file_id)
 SELECT c.session_id,$1 FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id JOIN chat_requests c ON r.object_type='chat' AND c.id::text=r.object_id
 WHERE s.id=$2 AND c.session_id IS NOT NULL ON CONFLICT DO NOTHING`, fileID, operation)
	} else if q.workflowRun != nil && q.workflowRun["object_type"] == "chat" {
		q.exec(`INSERT INTO chat_session_files(session_id,file_id) SELECT session_id,$1 FROM chat_requests WHERE id=$2 AND session_id IS NOT NULL ON CONFLICT DO NOTHING`, fileID, q.workflowRun["object_id"])
	}
}

func (q *request) cleanupPluginFiles() bool {
	if !boolean(q.one("SELECT pg_try_advisory_xact_lock(72694,17693) AS acquired"), "acquired") {
		return false
	}
	// A closed window does not destroy a chat. Paused/awaiting workflows and
	// existing sessions are roots; project files are explicitly retained.
	files := q.rows(`SELECT f.id,f.storage_key FROM plugin_files f
 WHERE f.deleted_at IS NULL AND f.storage_kind='temporary' AND f.created_at<now()-interval '1 hour'
 AND NOT EXISTS(SELECT 1 FROM chat_session_files c WHERE c.file_id=f.id)
 AND NOT EXISTS(SELECT 1 FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id LEFT JOIN chat_requests c ON r.object_type='chat' AND c.id::text=r.object_id
   WHERE (s.id=f.operation_id OR coalesce(s.operation->'parameters','{}')::text LIKE '%'||f.id::text||'%')
   AND (r.state NOT IN ('COMPLETED','FAILED','REJECTED','CANCELLED') OR c.session_id IS NOT NULL))
 ORDER BY f.created_at LIMIT 100 FOR UPDATE OF f SKIP LOCKED`)
	for _, file := range files {
		q.exec("UPDATE plugin_files SET deleted_at=now() WHERE id=$1", file["id"])
		key := str(file, "storage_key")
		q.fileFinalizers = append(q.fileFinalizers, func(committed bool) {
			if committed {
				root, err := os.OpenRoot(filepath.Join(q.server.Config.DataDir, "plugin-files"))
				if err == nil {
					defer root.Close()
					_ = root.Remove(key)
					_ = root.Remove(path.Dir(key))
				}
			}
		})
	}
	base := filepath.Join(q.server.Config.DataDir, "plugin-workspaces")
	plugins, err := os.ReadDir(base)
	if err != nil {
		return len(files) > 0
	}
	for _, plugin := range plugins {
		if !plugin.IsDir() || !sourceID.MatchString(plugin.Name()) {
			continue
		}
		id := plugin.Name()
		// Serialize staging with claims and package changes, without waiting on
		// a busy installation. Processes can keep their independent cache.
		rows := q.rows("SELECT runtime_state FROM plugin_installations WHERE id=$1 FOR UPDATE SKIP LOCKED", id)
		if len(rows) == 0 {
			continue
		}
		root, err := os.OpenRoot(filepath.Join(base, id))
		if err != nil {
			continue
		}
		calls, _ := os.ReadDir(filepath.Join(base, id, "calls"))
		for _, call := range calls {
			if !validUUID(call.Name()) || !call.IsDir() {
				continue
			}
			info, err := call.Info()
			if err != nil || time.Since(info.ModTime()) < time.Hour {
				continue
			}
			owners := q.rows(`SELECT s.id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id LEFT JOIN chat_requests c ON r.object_type='chat' AND c.id::text=r.object_id
 WHERE s.id=$1 AND (r.state NOT IN ('COMPLETED','FAILED','REJECTED','CANCELLED') OR c.session_id IS NOT NULL)`, call.Name())
			if len(owners) == 0 {
				_ = root.RemoveAll(path.Join("calls", call.Name()))
			}
		}
		if rows[0]["runtime_state"] != "RUNNING" && len(q.rows(`SELECT s.id FROM wf_steps s JOIN wf_runs r ON r.id=s.run_id LEFT JOIN chat_requests c ON r.object_type='chat' AND c.id::text=r.object_id
 WHERE s.operation->>'plugin_id'=$1 AND (r.state NOT IN ('COMPLETED','FAILED','REJECTED','CANCELLED') OR c.session_id IS NOT NULL) LIMIT 1`, id)) == 0 {
			for _, directory := range []string{"cache", "tmp"} {
				if info, err := root.Stat(directory); err == nil && time.Since(info.ModTime()) > 7*24*time.Hour {
					_ = root.RemoveAll(directory)
					_ = root.MkdirAll(directory, 0700)
				}
			}
		}
		root.Close()
	}
	return len(files) > 0
}

func (s *Server) maintainPluginFiles(ctx context.Context) {
	timer := time.NewTicker(5 * time.Minute)
	defer timer.Stop()
	for {
		if _, err := s.job(ctx, func(q *request) bool { return q.cleanupPluginFiles() }); err != nil && ctx.Err() == nil {
			slog.Warn("file cleanup failed", "error_type", "file_cleanup")
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}
