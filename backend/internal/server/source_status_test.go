package server

import (
	"context"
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
	sources := call(t, s, "GET", "/api/v1/admin/sources", nil, 200).([]any)
	status := call(t, s, "GET", "/api/v1/admin/status", nil, 200).(map[string]any)
	if len(sources) != 1 || status["sources"] != float64(len(sources)) {
		t.Fatalf("visible sources=%d, overview count=%v", len(sources), status["sources"])
	}
	call(t, s, "DELETE", "/api/v1/admin/sources/visible", nil, 204)
	sources = call(t, s, "GET", "/api/v1/admin/sources", nil, 200).([]any)
	status = call(t, s, "GET", "/api/v1/admin/status", nil, 200).(map[string]any)
	if len(sources) != 0 || status["sources"] != float64(0) {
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
