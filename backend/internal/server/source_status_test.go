package server

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mumg/ai_secretary/backend/internal/config"
)

func TestDeletedSourceStatus(t *testing.T) {
	for _, preconfigured := range []bool{false, true} {
		name := "user"
		if preconfigured {
			name = "preconfigured"
		}
		t.Run(name, func(t *testing.T) {
			s := testServer(t)
			ctx := context.Background()
			if preconfigured {
				s.Config.Preconfiguration = config.Preconfiguration{Sources: []config.SourceDefaults{{ID: "mail", Label: "Mail", SourceType: "imap", Settings: config.Object{}}}}
				if err := s.PreparePreconfiguration(ctx); err != nil {
					t.Fatal(err)
				}
			} else {
				call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
			}
			seed := func() {
				t.Helper()
				_, err := s.job(ctx, func(q *request) bool {
					q.component("source-mail", M{"label": "Mail", "component_type": "event_loader", "status": "ERROR", "metrics": M{}})
					q.component("external-check", M{"label": "External", "component_type": "external", "status": "OK", "metrics": M{}})
					return true
				})
				if err != nil {
					t.Fatal(err)
				}
			}
			check := func(want bool) {
				t.Helper()
				status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
				found, external := false, false
				for _, v := range status["components"].([]any) {
					c := v.(map[string]any)
					found = found || c["id"] == "source-mail"
					external = external || c["id"] == "external-check"
				}
				if found != want || !external {
					t.Fatalf("source present=%v want=%v; external present=%v", found, want, external)
				}
			}
			seed()
			check(true)
			call(t, s, "DELETE", "/api/v1/admin/sources/mail", nil, 204)
			var count int
			if err := s.Pool.QueryRow(ctx, "SELECT count(*) FROM component_statuses WHERE id='source-mail'").Scan(&count); err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatal("deleted source status remains in storage")
			}
			check(false)
			// Old installations and a concurrent worker can leave a late status behind.
			seed()
			check(false)
		})
	}
}

func TestAdminSourceCountMatchesVisibleSources(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "visible", "label": "Visible", "source_type": "imap", "enabled": false}, 201)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "deleted", "label": "Deleted", "source_type": "imap", "enabled": false}, 201)
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "template", "label": "Template", "source_type": "external_tasks", "enabled": false}, 201)
	if _, err := s.Pool.Exec(ctx, "UPDATE communication_sources SET configuration_deleted=true WHERE id='deleted'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `INSERT INTO plugin_installations (id,source_id,package_id,secret_encrypted,is_template)
		VALUES ('template-plugin','template','template-package','test-secret',true)`); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"count_adapter", "count_workflow"} {
		call(t, s, "POST", "/api/v1/admin/plugins", M{"id": id, "label": "Synthetic component", "permissions": []string{pluginTaskWrite}}, 201)
	}
	if _, err := s.Pool.Exec(ctx, "UPDATE plugin_installations SET is_adapter=true WHERE id='count_adapter'"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE plugin_installations SET package_manifest='{"kind":"workflow"}' WHERE id='count_workflow'`); err != nil {
		t.Fatal(err)
	}

	sources := call(t, s, "GET", "/api/v1/admin/sources", nil, 200).([]any)
	status := call(t, s, "GET", "/api/v1/admin/status", nil, 200).(map[string]any)
	if len(sources) != 2 || status["sources"] != float64(len(sources)) {
		t.Fatalf("visible sources=%d, overview count=%v", len(sources), status["sources"])
	}
	call(t, s, "DELETE", "/api/v1/admin/sources/visible", nil, 204)
	sources = call(t, s, "GET", "/api/v1/admin/sources", nil, 200).([]any)
	status = call(t, s, "GET", "/api/v1/admin/status", nil, 200).(map[string]any)
	if len(sources) != 1 || status["sources"] != float64(1) {
		t.Fatalf("empty list has %d sources but overview shows %v", len(sources), status["sources"])
	}
}

func TestEmptySourceStatusIsNeutral(t *testing.T) {
	if got := componentSeverity(M{"status": "UNKNOWN", "component_type": "event_loader"}); got != 0 {
		t.Fatalf("unpolled source severity = %d, want 0", got)
	}
	if got := componentSeverity(M{"status": "UNKNOWN", "component_type": "external_loader"}); got != 0 {
		t.Fatalf("empty external source severity = %d, want 0", got)
	}
	if got := componentSeverity(M{"status": "UNKNOWN", "component_type": "integration"}); got == 0 {
		t.Fatal("unknown non-source component must still need attention")
	}
	if got := componentSeverity(M{"status": "ERROR", "component_type": "event_loader"}); got == 0 {
		t.Fatal("source failure must still need attention")
	}
}

func TestUnpolledSourceDoesNotWarnAndDeletedSourceDisappears(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	baseline := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)["overall_status"]
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "empty-source", "label": "Empty source", "source_type": "imap", "enabled": false}, 201)
	_, err := s.job(ctx, func(q *request) bool {
		q.exec("UPDATE communication_sources SET enabled=true WHERE id='empty-source'")
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	if status["overall_status"] != baseline {
		t.Fatalf("empty source changed overall status from %v to %v", baseline, status["overall_status"])
	}
	found := false
	for _, value := range status["components"].([]any) {
		component := value.(map[string]any)
		if component["id"] == "source-empty-source" {
			found = true
			if component["status"] != "UNKNOWN" {
				t.Fatalf("empty source status = %v", component["status"])
			}
			if component["metrics"].(map[string]any)["source_events"] != float64(0) {
				t.Fatalf("empty source statistics = %v", component["metrics"])
			}
		}
	}
	if !found {
		t.Fatal("empty source missing from monitoring")
	}
	_, err = s.job(ctx, func(q *request) bool {
		q.exec("UPDATE communication_sources SET configuration_deleted=true WHERE id='empty-source'")
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	status = call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	for _, value := range status["components"].([]any) {
		if value.(map[string]any)["id"] == "source-empty-source" {
			t.Fatal("removed source still visible in monitoring")
		}
	}
}

func TestFolderSourceMonitoringUsesScanAndIndex(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "guide.md"), []byte("# Sample project\nNeutral documentation for indexing."), 0600); err != nil {
		t.Fatal(err)
	}
	call(t, s, "POST", "/api/v1/admin/sources", M{"id": "folder-monitor", "label": "Sample folder", "source_type": "folder", "settings": M{"root": root}}, 201)
	check := func(want string, documents, indexed, pending, failed float64) M {
		t.Helper()
		status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
		var found M
		for _, item := range status["components"].([]any) {
			row := M(item.(map[string]any))
			if row["id"] != "source-folder-monitor" {
				continue
			}
			if found != nil {
				t.Fatal("duplicate folder component")
			}
			found = row
		}
		if found == nil || found["status"] != want {
			t.Fatalf("folder component = %v, want %s", found, want)
		}
		metrics := obj(found, "metrics")
		for key, want := range map[string]float64{"source_documents": documents, "source_documents_indexed": indexed, "source_documents_pending": pending, "source_documents_failed": failed} {
			if num(metrics, key) != want {
				t.Fatalf("%s = %v, want %v", key, metrics[key], want)
			}
		}
		return found
	}
	check("BUSY", 0, 0, 0, 0)
	if !s.processRAGFolder(ctx) {
		t.Fatal("folder was not scanned")
	}
	row := check("BUSY", 1, 0, 1, 0)
	ragJob(t, s, func(q *request) {
		folder := q.one("SELECT * FROM rag_folders WHERE source_id='folder-monitor'")
		if row["observed_at"] == nil || folder["scanned_at"] == nil {
			t.Fatal("successful scan timestamp missing")
		}
		// A stale mail-style heartbeat must not override authoritative folder state.
		q.component("source-folder-monitor", M{"label": "Sample folder", "component_type": "event_loader", "status": "UNKNOWN", "metrics": M{"source_events": 0}})
		q.exec("UPDATE rag_documents SET state='READY' WHERE source_id='folder-monitor'")
	})
	row = check("OK", 1, 1, 0, 0)
	if row["message"] != nil {
		t.Fatalf("successful folder message: %v", row["message"])
	}
	ragJob(t, s, func(q *request) { q.exec("UPDATE rag_documents SET state='FAILED' WHERE source_id='folder-monitor'") })
	row = check("OK", 1, 0, 0, 1)
	if componentSeverity(row) != 0 || row["message"] != "Проиндексировано документов: 0 из 1" {
		t.Fatal("document failure surfaced as a system fault or promised a retry", row)
	}
	ragJob(t, s, func(q *request) {
		q.exec("UPDATE rag_documents SET state='READY' WHERE source_id='folder-monitor'")
		q.exec("UPDATE communication_sources SET enabled=false WHERE id='folder-monitor'")
	})
	check("DISABLED", 1, 1, 0, 0)
	ragJob(t, s, func(q *request) { q.exec("UPDATE communication_sources SET enabled=true WHERE id='folder-monitor'") })
	offline := root + "-offline"
	if err := os.Rename(root, offline); err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(offline)
	call(t, s, "POST", "/api/v1/admin/sources/folder-monitor/scan", nil, 200)
	if !s.processRAGFolder(ctx) {
		t.Fatal("unavailable folder was not checked")
	}
	row = check("ERROR", 1, 1, 0, 0)
	if str(row, "message") == "" {
		t.Fatal("folder access error missing")
	}
	if err := os.Rename(offline, root); err != nil {
		t.Fatal(err)
	}
	call(t, s, "POST", "/api/v1/admin/sources/folder-monitor/scan", nil, 200)
	s.processRAGFolder(ctx)
	check("OK", 1, 1, 0, 0)
	if err := os.Remove(filepath.Join(root, "guide.md")); err != nil {
		t.Fatal(err)
	}
	call(t, s, "POST", "/api/v1/admin/sources/folder-monitor/scan", nil, 200)
	s.processRAGFolder(ctx)
	check("OK", 0, 0, 0, 0)
}
