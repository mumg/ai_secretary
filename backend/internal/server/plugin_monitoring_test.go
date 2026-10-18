package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os/exec"
	"testing"
	"time"
)

func monitoredComponent(t *testing.T, s *Server, id string) M {
	t.Helper()
	status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
	for _, raw := range status["components"].([]any) {
		row := M(raw.(map[string]any))
		if row["id"] == id {
			return row
		}
	}
	t.Fatalf("component missing: %s", id)
	return nil
}

func TestPluginMonitoringSeparatesAdapterWorkflowAndSource(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	ctx := context.Background()
	for _, id := range []string{"synthetic_adapter", "synthetic_workflow", "synthetic_source"} {
		call(t, s, "POST", "/api/v1/admin/plugins", M{"id": id, "label": id, "permissions": []string{pluginTaskWrite}}, 201)
	}
	_, err := s.job(ctx, func(q *request) bool {
		q.exec("UPDATE plugin_installations SET is_adapter=true,configuration_completed_at=now() WHERE id='synthetic_adapter'")
		q.exec(`UPDATE plugin_installations SET package_manifest='{"kind":"workflow"}',runtime_state='RUNNING' WHERE id='synthetic_workflow'`)
		q.exec("UPDATE communication_sources SET last_error='Legacy connection error' WHERE id='plugin_synthetic_adapter'")
		q.component("plugin-synthetic_adapter", M{"label": "Legacy", "component_type": "external_loader", "status": "ERROR", "metrics": M{"source_tasks": 0}})
		q.component("plugin-synthetic_source", M{"label": "Source", "component_type": "external_loader", "status": "OK", "metrics": M{}, "observed_at": time.Now().Add(-time.Hour), "ttl_seconds": 60})
		for i, state := range []string{"COMPLETED", "FAILED", "RUNNING", "PENDING"} {
			q.exec(`INSERT INTO workflow_runs(id,source_plugin_id,workflow_plugin_id,workflow_digest,external_id,revision,input,state)
       VALUES($1,'synthetic_source','synthetic_workflow','synthetic-digest',$2,$3,'{}',$4)`, newID(), state, state, state)
			if i == 0 {
				q.exec(`INSERT INTO workflow_runs(id,source_plugin_id,workflow_plugin_id,workflow_digest,external_id,revision,input,state,created_at)
         VALUES($1,'synthetic_source','synthetic_workflow','synthetic-digest',$2,'older','{}','FAILED',now()-interval '1 day')`, newID(), state)
			}
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	adapter := monitoredComponent(t, s, "plugin-synthetic_adapter")
	if adapter["component_type"] != "adapter" || adapter["status"] != "UNKNOWN" || len(obj(adapter, "metrics")) != 0 || len(adapter["metric_definitions"].([]any)) != 0 || adapter["message"] == "Legacy connection error" {
		t.Fatal(adapter)
	}
	workflow := monitoredComponent(t, s, "plugin-synthetic_workflow")
	m := obj(workflow, "metrics")
	if workflow["component_type"] != "workflow" || workflow["status"] != "BUSY" || num(m, "workflow_changes") != 4 || num(m, "workflow_completed") != 1 || num(m, "workflow_failed") != 1 || num(m, "workflow_running") != 1 || num(m, "workflow_pending") != 1 || m["source_tasks"] != nil {
		t.Fatal(workflow)
	}
	if source := monitoredComponent(t, s, "plugin-synthetic_source"); source["status"] != "STALE" {
		t.Fatal("dead sources must remain stale", source)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE workflow_runs SET state='FAILED' WHERE state IN ('RUNNING','PENDING')"); err != nil {
		t.Fatal(err)
	}
	if failed := monitoredComponent(t, s, "plugin-synthetic_workflow"); failed["status"] != "OK" || num(obj(failed, "metrics"), "workflow_failed") != 3 {
		t.Fatal("review errors incorrectly report a plugin outage", failed)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE plugin_installations SET runtime_state='ERROR',runtime_error='Synthetic runtime failure' WHERE id='synthetic_workflow'"); err != nil {
		t.Fatal(err)
	}
	if broken := monitoredComponent(t, s, "plugin-synthetic_workflow"); broken["status"] != "ERROR" {
		t.Fatal("runtime failure was hidden", broken)
	}
	if _, err = s.Pool.Exec(ctx, "UPDATE plugin_installations SET runtime_state='RUNNING',runtime_error='' WHERE id='synthetic_workflow'"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Pool.Exec(ctx, "DELETE FROM workflow_runs"); err != nil {
		t.Fatal(err)
	}
	if empty := monitoredComponent(t, s, "plugin-synthetic_workflow"); empty["status"] != "OK" || num(obj(empty, "metrics"), "workflow_changes") != 0 {
		t.Fatal(empty)
	}
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_workflow/disable", M{}, 200)
	if disabled := monitoredComponent(t, s, "plugin-synthetic_workflow"); disabled["status"] != "DISABLED" {
		t.Fatal(disabled)
	}
}

func TestAdapterAuthorizationCheckDoesNotImportData(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node.js unavailable")
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	module := []byte(`let raw='';for await(const part of process.stdin)raw+=part;
 const input=JSON.parse(raw);if(input.action!=='check_connection')throw Error('unexpected action');
 process.stdout.write(JSON.stringify({status:input.settings.api_token}));`)
	sum := sha256.Sum256(module)
	manifest := M{"id": "synthetic_check", "label": "Synthetic auth", "version": "1.0.0", "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "check.mjs", "permissions": []string{pluginTaskWrite}, "connection_check": "check.mjs",
		"sha256": M{"check.mjs": hex.EncodeToString(sum[:])}}
	var packed bytes.Buffer
	z := zip.NewWriter(&packed)
	for name, data := range map[string][]byte{"manifest.json": must(json.Marshal(manifest)), "check.mjs": module} {
		w, e := z.Create(name)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = w.Write(data); e != nil {
			t.Fatal(e)
		}
	}
	if err = z.Close(); err != nil {
		t.Fatal(err)
	}
	uploadSourcePluginPackage(t, s, packed.Bytes(), 201)
	if _, err = s.Pool.Exec(context.Background(), "UPDATE plugin_installations SET is_adapter=true,enabled=true,configuration_completed_at=now() WHERE id='synthetic_check'"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ probe, status string }{{"authorized", "OK"}, {"auth_required", "ERROR"}, {"unavailable", "DEGRADED"}, {"authorized", "OK"}} {
		if err = writePluginConfig(s.pluginSettingsPath("synthetic_check"), map[string]string{"api_token": tc.probe}); err != nil {
			t.Fatal(err)
		}
		wantHTTP := 200
		if tc.status != "OK" {
			wantHTTP = 502
		}
		got := call(t, s, "POST", "/api/v1/admin/sources/plugin_synthetic_check/test", M{}, wantHTTP).(map[string]any)
		if got["status"] != tc.status {
			t.Fatal(got)
		}
		c := monitoredComponent(t, s, "plugin-synthetic_check")
		if c["status"] != tc.status || c["component_type"] != "adapter" || len(obj(c, "metrics")) != 0 {
			t.Fatal(c)
		}
	}
	if _, err = s.Pool.Exec(context.Background(), "UPDATE component_statuses SET observed_at=now()-interval '1 hour' WHERE id='plugin-synthetic_check'"); err != nil {
		t.Fatal(err)
	}
	if !s.checkPluginAdapters(context.Background()) {
		t.Fatal("periodic authorization check did not run")
	}
	if s.checkPluginAdapters(context.Background()) {
		t.Fatal("authorization check ignored its interval")
	}
	var events int
	if err = s.Pool.QueryRow(context.Background(), "SELECT count(*) FROM communication_events").Scan(&events); err != nil || events != 0 {
		t.Fatal("authorization check imported data", events, err)
	}
}

func TestPluginStatusUsesConfiguredPollingInterval(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	p := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_poll", "label": "Synthetic source", "permissions": []string{pluginTaskWrite}}, 201).(map[string]any)
	if err := writePluginConfig(s.pluginSettingsPath("synthetic_poll"), map[string]string{"poll_interval_seconds": "2000"}); err != nil {
		t.Fatal(err)
	}
	signedPluginPathCall(t, s, "synthetic_poll", str(p, "secret"), "monitoring_status_nonce_01", "status", M{"status": "BUSY"}, 200)
	row := monitoredComponent(t, s, "plugin-synthetic_poll")
	if elapsed := timestamp(row["expires_at"]).Sub(*timestamp(row["observed_at"])); elapsed != 6000*time.Second {
		t.Fatal(elapsed, row)
	}
}

func TestOnDemandSourceNeverExpiresFromInactivity(t *testing.T) {
	s := testServer(t)
	ctx := context.Background()
	for _, id := range []string{"request_source", "poll_source", "explicit_request_source"} {
		call(t, s, "POST", "/api/v1/admin/plugins", M{"id": id, "label": id, "permissions": []string{pluginResourceRead}}, 201)
	}
	_, err := s.job(ctx, func(q *request) bool {
		q.exec(`UPDATE plugin_installations SET package_manifest='{"source_mode":"poll"}' WHERE id='poll_source'`)
		q.exec(`UPDATE plugin_installations SET package_manifest='{"source_mode":"on_demand"}',permissions='["tasks.write"]' WHERE id='explicit_request_source'`)
		for _, id := range []string{"request_source", "poll_source", "explicit_request_source"} {
			q.component("plugin-"+id, M{"label": id, "component_type": "external_loader", "status": "OK", "metrics": M{}, "observed_at": time.Now().Add(-24 * time.Hour), "ttl_seconds": 60})
		}
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"request_source", "explicit_request_source"} {
		row := monitoredComponent(t, s, "plugin-"+id)
		if row["status"] != "OK" || row["expires_at"] != nil {
			t.Fatal("idle request-driven source expired", row)
		}
	}
	if row := monitoredComponent(t, s, "plugin-poll_source"); row["status"] != "STALE" {
		t.Fatal("polling expiration was lost", row)
	}
	_, err = s.job(ctx, func(q *request) bool {
		q.component("plugin-request_source", M{"label": "Source", "component_type": "external_loader", "status": "ERROR", "message": "Request failed", "metrics": M{}, "observed_at": time.Now().Add(-time.Hour), "ttl_seconds": 60})
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	if row := monitoredComponent(t, s, "plugin-request_source"); row["status"] != "ERROR" || row["message"] != "Request failed" {
		t.Fatal("request failure was hidden", row)
	}
	call(t, s, "POST", "/api/v1/admin/plugins/request_source/disable", M{}, 200)
	if row := monitoredComponent(t, s, "plugin-request_source"); row["status"] != "DISABLED" {
		t.Fatal(row)
	}
}
