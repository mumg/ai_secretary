package server

import (
	"context"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/fsnotify/fsnotify"
)

const (
	ragFolderWatchQuiet   = 2 * time.Second
	ragFolderWatchMaxWait = 10 * time.Second
	ragFolderWatchRefresh = 15 * time.Second
)

type ragFolderChange struct{ first, last time.Time }

// Events are hints only. The existing confined scanner owns content hashes,
// extraction, deletion and transactions; periodic scans remain authoritative.
type ragFolderWatch struct {
	folders []M
	pending map[string]ragFolderChange
}

func ragFolderWatchExcluded(path string, patterns []string) bool {
	for path != "." {
		if ragExcluded(path, patterns) {
			return true
		}
		path = filepath.Dir(path)
	}
	return false
}

func (w *ragFolderWatch) mark(id string, now time.Time) {
	if w.pending == nil {
		w.pending = map[string]ragFolderChange{}
	}
	change, ok := w.pending[id]
	if !ok {
		change.first = now
	}
	change.last = now
	w.pending[id] = change
}

func (w *ragFolderWatch) event(path string, now time.Time) {
	for _, folder := range w.folders {
		rel, err := filepath.Rel(str(folder, "root"), path)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			continue
		}
		if ragFolderWatchExcluded(rel, stringsArray(folder["excludes"])) {
			continue
		}
		w.mark(str(folder, "id"), now)
	}
}

func (w *ragFolderWatch) due(now time.Time) []string {
	ids := []string{}
	for id, change := range w.pending {
		if now.Sub(change.last) >= ragFolderWatchQuiet || now.Sub(change.first) >= ragFolderWatchMaxWait {
			ids = append(ids, id)
		}
	}
	return ids
}

func (w *ragFolderWatch) configure(folders []M, now time.Time) {
	previous := map[string]bool{}
	for _, folder := range w.folders {
		previous[str(folder, "id")] = true
	}
	active := map[string]bool{}
	for _, folder := range folders {
		id := str(folder, "id")
		active[id] = true
		if !previous[id] {
			// Includes worker restart and resume: catch changes while offline.
			w.mark(id, now)
		}
	}
	for id := range w.pending {
		if !active[id] {
			delete(w.pending, id)
		}
	}
	w.folders = folders
}

// Watch directories, not individual files, so atomic editor saves retain their
// subscription. Reconcile recursively to cover newly created/moved subtrees and
// reconnect roots that disappeared. Limits fall back to the periodic scanner.
func (w *ragFolderWatch) reconcile(ctx context.Context, watcher *fsnotify.Watcher) bool {
	wanted := map[string]bool{}
	incomplete := false
	for _, folder := range w.folders {
		base := str(folder, "root")
		root, err := os.OpenRoot(base)
		if err != nil {
			incomplete = true
			continue
		}
		visited := 0
		err = fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if walkErr != nil {
				return walkErr
			}
			visited++
			if visited > 100000 || len(wanted) >= 4096 {
				incomplete = true
				return fs.SkipAll
			}
			if path != "." && (entry.Type()&fs.ModeSymlink != 0 || ragExcluded(path, stringsArray(folder["excludes"]))) {
				if entry.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if entry.IsDir() {
				wanted[filepath.Join(base, filepath.FromSlash(path))] = true
			}
			return nil
		})
		_ = root.Close()
		if err != nil {
			incomplete = true
		}
	}
	current := map[string]bool{}
	for _, path := range watcher.WatchList() {
		if wanted[path] {
			current[path] = true
		} else {
			_ = watcher.Remove(path)
		}
	}
	for path := range wanted {
		if ctx.Err() != nil {
			return false
		}
		if !current[path] {
			// Do not subscribe through a symlink substituted during the walk.
			canonical, err := filepath.EvalSymlinks(path)
			if err != nil || canonical != path {
				incomplete = true
				continue
			}
			if err := watcher.Add(path); err != nil {
				incomplete = true
			}
		}
	}
	return !incomplete
}

func (s *Server) scheduleRAGFolderChanges(ctx context.Context, ids []string) ([]string, error) {
	var scheduled []string
	_, err := s.job(ctx, func(q *request) bool {
		if q.processingPaused() {
			return false
		}
		// A scan holds the row lock. Keep its event pending instead of waiting
		// on it or letting its next_scan_at overwrite this wake-up.
		// Query directly: q.rows wraps SELECT in a subquery and cannot wrap
		// a top-level UPDATE ... RETURNING statement.
		rows := must(q.db.Query(q.Context, `WITH due AS (
 SELECT id FROM rag_folders WHERE enabled AND id=ANY($1::uuid[]) FOR UPDATE SKIP LOCKED
) UPDATE rag_folders f SET next_scan_at=least(f.next_scan_at,now())
 FROM due WHERE f.id=due.id RETURNING f.id::text`, ids))
		defer rows.Close()
		for rows.Next() {
			var id string
			check(rows.Scan(&id))
			scheduled = append(scheduled, id)
		}
		check(rows.Err())
		return len(scheduled) > 0
	})
	if err != nil {
		return nil, err
	}
	if len(scheduled) > 0 {
		s.folderWake.signal()
	}
	return scheduled, nil
}

func (s *Server) maintainRAGFolderWatch(ctx context.Context) {
	watcher, err := fsnotify.NewBufferedWatcher(1024)
	if err != nil {
		slog.Warn("folder notifications unavailable; periodic scans remain enabled", "_log_component", "rag")
		return
	}
	defer watcher.Close()
	state := &ragFolderWatch{}
	var fallback bool
	var scheduleFailed bool
	refresh := func() {
		readCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		var folders []M
		_, err := s.job(readCtx, func(q *request) bool {
			if !q.processingPaused() {
				folders = q.rows("SELECT id,root,excludes FROM rag_folders WHERE enabled ORDER BY id")
			}
			return false
		})
		if err != nil {
			return
		}
		state.configure(folders, time.Now())
		complete := state.reconcile(readCtx, watcher)
		if !complete && !fallback {
			slog.Warn("some folders require periodic scanning; native watch unavailable or limit reached", "_log_component", "rag")
		}
		fallback = !complete
	}
	refresh()
	refreshTimer := time.NewTicker(ragFolderWatchRefresh)
	defer refreshTimer.Stop()
	flushTimer := time.NewTicker(500 * time.Millisecond)
	defer flushTimer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case event, ok := <-watcher.Events:
			if !ok {
				return
			}
			if event.Has(fsnotify.Create | fsnotify.Write | fsnotify.Rename | fsnotify.Remove) {
				state.event(event.Name, time.Now())
			}
		case _, ok := <-watcher.Errors:
			if !ok {
				return
			}
			// Overflow may have lost events for any root. Reconcile all of them.
			now := time.Now()
			for _, folder := range state.folders {
				state.mark(str(folder, "id"), now)
			}
			slog.Warn("folder notification lost; full rescan scheduled", "_log_component", "rag")
		case <-refreshTimer.C:
			refresh()
		case now := <-flushTimer.C:
			ids := state.due(now)
			if len(ids) == 0 {
				continue
			}
			// Subscribe to new subdirectories before scheduling their first scan.
			refresh()
			flushCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			scheduled, err := s.scheduleRAGFolderChanges(flushCtx, ids)
			cancel()
			if err != nil {
				if !scheduleFailed {
					slog.Warn("cannot schedule folder changes; pending notifications retained", "_log_component", "rag")
				}
				scheduleFailed = true
				continue
			}
			scheduleFailed = false
			for _, id := range scheduled {
				delete(state.pending, id)
			}
			if len(scheduled) > 0 {
				slog.Info("folder changes scheduled for indexing", "_log_component", "rag", "folders", len(scheduled))
			}
		}
	}
}
