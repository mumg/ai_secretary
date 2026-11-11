package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRAGFolderWatchScopeAndDebounce(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	w := &ragFolderWatch{folders: []M{{"id": "parent", "root": root, "excludes": []string{"ignored"}}, {"id": "child", "root": filepath.Join(root, "nested")}}}
	w.event(filepath.Join(root+"-outside", "guide.md"), now)
	w.event(filepath.Join(root, ".git", "index"), now)
	w.event(filepath.Join(root, "ignored", "guide.md"), now)
	if len(w.pending) != 0 {
		t.Fatal("excluded or sibling path scheduled")
	}
	w.event(filepath.Join(root, "nested", "guide.md"), now)
	if len(w.pending) != 2 {
		t.Fatal("overlapping roots were not both scheduled")
	}
	w.event(filepath.Join(root, "nested", "guide.md"), now.Add(time.Second))
	if len(w.due(now.Add(2*time.Second))) != 0 || len(w.due(now.Add(3*time.Second))) != 2 {
		t.Fatal("save burst was not debounced")
	}
	for i := 2; i <= 10; i++ {
		w.event(filepath.Join(root, "nested", "guide.md"), now.Add(time.Duration(i)*time.Second))
	}
	if len(w.due(now.Add(10*time.Second))) != 2 {
		t.Fatal("continuous writes can starve scans")
	}
	w.configure([]M{}, now)
	if len(w.pending) != 0 {
		t.Fatal("disabled folders retain pending events")
	}
}

func TestRAGFolderWatchSchedulesWithoutLosingLockedChanges(t *testing.T) {
	s := testServer(t)
	folder := M(call(t, s, "POST", "/api/v1/rag/folders", M{"label": "Synthetic watch", "root": t.TempDir()}, 201).(map[string]any))
	id := str(folder, "id")
	ctx := context.Background()
	tx := must(s.Pool.Begin(ctx))
	defer tx.Rollback(ctx)
	_, err := tx.Exec(ctx, "SELECT id FROM rag_folders WHERE id=$1 FOR UPDATE", id)
	if err != nil {
		t.Fatal(err)
	}
	ids, err := s.scheduleRAGFolderChanges(ctx, []string{id})
	if err != nil || len(ids) != 0 {
		t.Fatal("locked scan must leave change pending", ids, err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	ids, err = s.scheduleRAGFolderChanges(ctx, []string{id})
	if err != nil || len(ids) != 1 {
		t.Fatal("pending change was not scheduled after scan", ids, err)
	}
	call(t, s, "PATCH", "/api/v1/rag/folders/"+id, M{"enabled": false}, 200)
	ids, err = s.scheduleRAGFolderChanges(ctx, []string{id})
	if err != nil || len(ids) != 0 {
		t.Fatal("disabled folder was scheduled", ids, err)
	}
}

// Uses real OS events and the production debounce loop; no /scan request or
// artificial next_scan_at wake is allowed after a filesystem change.
func TestRAGFolderWatchAutomaticallyReindexesChanges(t *testing.T) {
	s := testServer(t)
	root := t.TempDir()
	folder := M(call(t, s, "POST", "/api/v1/rag/folders", M{"label": "Synthetic watch", "root": root}, 201).(map[string]any))
	id := str(folder, "id")
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	wait := func(predicate func(*request) bool) {
		t.Helper()
		deadline := time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			var ready bool
			ragJob(t, s, func(q *request) { ready = predicate(q) })
			if ready {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
		t.Fatal("filesystem change did not trigger automatic indexing")
	}
	// Consume the startup scan and ensure a full polling cycle is far away.
	s.processRAGFolder(ctx)
	policySQL(t, s, "UPDATE rag_folders SET next_scan_at=now()+interval '1 day' WHERE id=$1", id)
	go func() { defer close(done); s.maintainRAGFolderWatch(ctx) }()
	t.Cleanup(func() { cancel(); <-done })
	wait(func(q *request) bool {
		return boolean(q.one("SELECT next_scan_at<=now() AS due FROM rag_folders WHERE id=$1", id), "due")
	})
	s.processRAGFolder(ctx)
	scanChange := func(change func(), path, text string) M {
		t.Helper()
		policySQL(t, s, "UPDATE rag_folders SET next_scan_at=now()+interval '1 day' WHERE id=$1", id)
		change()
		wait(func(q *request) bool {
			return boolean(q.one("SELECT next_scan_at<=now() AS due FROM rag_folders WHERE id=$1", id), "due")
		})
		if !s.processRAGFolder(ctx) {
			t.Fatal("scheduled scan did not run")
		}
		var doc M
		ragJob(t, s, func(q *request) {
			rows := q.rows("SELECT * FROM rag_documents WHERE folder_id=$1", id)
			if text == "" {
				if len(rows) != 0 {
					t.Fatal("deleted file remained indexed")
				}
				return
			}
			if len(rows) != 1 || str(obj(rows[0], "metadata"), "path") != path || str(rows[0], "content") != text {
				t.Fatal("index does not match filesystem", rows)
			}
			doc = rows[0]
		})
		return doc
	}
	file := filepath.Join(root, "nested", "guide.md")
	first := scanChange(func() {
		check(os.Mkdir(filepath.Dir(file), 0700))
		check(os.WriteFile(file, []byte("Initial documentation"), 0600))
	}, "nested/guide.md", "Initial documentation")
	second := scanChange(func() { check(os.WriteFile(file, []byte("Updated documentation"), 0600)) }, "nested/guide.md", "Updated documentation")
	if first["id"] != second["id"] || first["version"] == second["version"] {
		t.Fatal("changed content did not update existing document")
	}
	unchanged := scanChange(func() { check(os.WriteFile(file, []byte("Updated documentation"), 0600)) }, "nested/guide.md", "Updated documentation")
	if second["version"] != unchanged["version"] || second["updated_at"] != unchanged["updated_at"] {
		t.Fatal("unchanged content reindexed")
	}
	scanChange(func() {
		temp := filepath.Join(root, "nested", ".save.tmp")
		check(os.WriteFile(temp, []byte("Atomic replacement"), 0600))
		check(os.Rename(temp, file))
	}, "nested/guide.md", "Atomic replacement")
	renamed := filepath.Join(root, "nested", "renamed.md")
	scanChange(func() { check(os.Rename(file, renamed)) }, "nested/renamed.md", "Atomic replacement")
	scanChange(func() { check(os.Remove(renamed)) }, "", "")
}
