package server

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPluginSyncDue(t *testing.T) {
	now := time.Now().UTC()
	source := M{"plugin_id": "synthetic", "permissions": []any{pluginConversationWrite}, "package_manifest": M{}, "last_sync_at": now.Add(-time.Minute)}
	if pluginSyncDue(source, nil, now) {
		t.Fatal("source restarted before its interval")
	}
	if !pluginSyncDue(source, map[string]string{"poll_interval_seconds": "30"}, now) {
		t.Fatal("due sync was not scheduled")
	}
	source["last_sync_at"] = nil
	source["sync_observed_at"], source["sync_status"] = now.Add(-time.Second), "DEGRADED"
	if pluginSyncDue(source, nil, now) {
		t.Fatal("failure caused immediate retry")
	}
	source["sync_observed_at"] = nil
	if !pluginSyncDue(source, nil, now) {
		t.Fatal("initial backfill was not scheduled")
	}
	source["package_manifest"] = M{"source_mode": "on_demand"}
	if pluginSyncDue(source, nil, now.Add(24*time.Hour)) {
		t.Fatal("request-only source polled")
	}
	source["package_manifest"] = M{"kind": "workflow"}
	if pluginSyncDue(source, nil, now) {
		t.Fatal("workflow polled without work")
	}
	source["package_manifest"], source["permissions"] = M{"tools": []any{M{"id": "inspect"}}}, []any{pluginWorkflowExecute}
	if pluginSyncDue(source, nil, now) {
		t.Fatal("tool provider started without a call")
	}
}

func TestPluginDemandQueuesAndStopFence(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	registered := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_demand", "label": "Synthetic demand", "permissions": []string{pluginResourceRead, pluginWorkflowExecute}}, 201).(map[string]any)
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_demand/enable", M{}, 200)
	ctx := context.Background()
	checkWork := func(want bool) {
		t.Helper()
		got, err := s.pluginHasWork(ctx, "synthetic_demand", "test-digest")
		if err != nil || got != want {
			t.Fatalf("work=%v want=%v error=%v", got, want, err)
		}
	}
	checkWork(false)
	id := newID()
	if _, err := s.Pool.Exec(ctx, `INSERT INTO plugin_resource_searches(id,plugin_id,query) VALUES($1,'synthetic_demand','neutral query')`, id); err != nil {
		t.Fatal(err)
	}
	checkWork(true)
	child, cancel := context.WithCancel(ctx)
	process := &pluginProcess{cancel: cancel}
	defer cancel()
	if err := s.stopIdlePlugin(ctx, "synthetic_demand", "test-digest", process); err != nil {
		t.Fatal(err)
	}
	if process.stopping || child.Err() != nil {
		t.Fatal("queued work was killed")
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE plugin_resource_searches SET state='RUNNING',lease_until=now()+interval '1 minute' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	checkWork(true)
	if work, err := s.pluginWorkPending(ctx, s.Pool, "synthetic_demand", "test-digest", false); err != nil || work {
		t.Fatal("cold runtime started for another live lease", work, err)
	}
	if _, err := s.Pool.Exec(ctx, `UPDATE plugin_resource_searches SET state='COMPLETED' WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	checkWork(false)
	if err := s.stopIdlePlugin(ctx, "synthetic_demand", "test-digest", process); err != nil {
		t.Fatal(err)
	}
	if !process.stopping || child.Err() == nil {
		t.Fatal("idle worker was not stopped")
	}
	signedPluginPathCall(t, s, "synthetic_demand", str(M(registered), "secret"), "synthetic_idle_fence_nonce_001", "resource-jobs:claim", M{}, 409)
}

func TestPluginNodeFilesystemIsReadOnly(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	dir := t.TempDir()
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	forbidden := filepath.Join(t.TempDir(), "project-output.docx")
	code := `import fs from 'node:fs';
for(const path of [new URL('./output.docx',import.meta.url),process.argv[2]]) {
 try { fs.writeFileSync(path,'unexpected'); process.exit(3); }
 catch(e) { if(e.code!=='ERR_ACCESS_DENIED') throw e; }
}
console.log('readonly');`
	entry := filepath.Join(dir, "probe.mjs")
	if err := os.WriteFile(entry, []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(dir, "runtime-config.json")
	raw, _ := json.Marshal(M{})
	if err := os.WriteFile(config, raw, 0600); err != nil {
		t.Fatal(err)
	}
	args := append(pluginNodeArgs(node, dir, "probe.mjs", config, nil), forbidden)
	output, err := exec.Command(node, args...).CombinedOutput()
	if err != nil || !strings.Contains(string(output), "readonly") {
		t.Fatalf("readonly sandbox failed: %v %s", err, output)
	}
	if _, err := os.Stat(forbidden); !os.IsNotExist(err) {
		t.Fatal("plugin wrote into project folder")
	}
}

func TestPluginDemandStartsStopsAndRestarts(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("Node unavailable")
	}
	t.Setenv("SECRETARY_PLUGIN_NODE", node)
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	httpServer := httptest.NewServer(s)
	defer httpServer.Close()
	s.Config.Listen = strings.TrimPrefix(httpServer.URL, "http://")
	sdk, err := os.ReadFile("../../../plugin-sdk/index.mjs")
	if err != nil {
		t.Fatal(err)
	}
	module := []byte(`import {createSignedTransport} from './sdk.mjs';
const transport={baseUrl:process.env.SECRETARY_PLUGIN_BASE_URL,pluginId:process.env.SECRETARY_PLUGIN_ID,secret:process.env.SECRETARY_PLUGIN_SECRET};
const claim=createSignedTransport({...transport,resource:'resourceClaim'});
const complete=createSignedTransport({...transport,resource:'resourceComplete'});
for(;;) {
 try {
  const {jobs}=await claim({});
  for(const job of jobs) await complete({...job,status:'available',results:[]});
 } catch {}
 await new Promise(resolve=>setTimeout(resolve,100));
}`)
	files := map[string][]byte{"worker.mjs": module, "sdk.mjs": sdk}
	sums := M{}
	for name, raw := range files {
		sum := sha256.Sum256(raw)
		sums[name] = hex.EncodeToString(sum[:])
	}
	manifest := M{"id": "synthetic_worker", "label": "Synthetic worker", "version": "1.0.0", "api_version": "0.1.0", "runtime": "nodejs", "entrypoint": "worker.mjs", "permissions": []string{pluginResourceRead}, "source_mode": "on_demand", "sha256": sums}
	files["manifest.json"] = must(json.Marshal(manifest))
	var buf bytes.Buffer
	archive := zip.NewWriter(&buf)
	for name, raw := range files {
		w := must(archive.Create(name))
		if _, err := w.Write(raw); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	uploadSourcePluginPackage(t, s, buf.Bytes(), 201)
	call(t, s, "POST", "/api/v1/admin/plugins/synthetic_worker/enable", M{}, 200)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.supervisePlugins(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	// More than one supervisor tick; enabling alone must not launch any process.
	time.Sleep(3500 * time.Millisecond)
	var state string
	if err := s.Pool.QueryRow(ctx, "SELECT runtime_state FROM plugin_installations WHERE id='synthetic_worker'").Scan(&state); err != nil || state != "STOPPED" {
		t.Fatal("idle source started", state, err)
	}
	for cycle := 0; cycle < 2; cycle++ {
		id := newID()
		if _, err := s.Pool.Exec(ctx, `INSERT INTO plugin_resource_searches(id,plugin_id,query) VALUES($1,'synthetic_worker','Synthetic lookup')`, id); err != nil {
			t.Fatal(err)
		}
		deadline := time.Now().Add(18 * time.Second)
		finished := false
		for time.Now().Before(deadline) {
			var ready bool
			if err := s.Pool.QueryRow(ctx, `SELECT r.state='READY',p.runtime_state FROM plugin_resource_searches r JOIN plugin_installations p ON p.id=r.plugin_id WHERE r.id=$1`, id).Scan(&ready, &state); err != nil {
				t.Fatal(err)
			}
			if ready && state == "STOPPED" {
				finished = true
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if !finished {
			t.Fatalf("cycle %d did not complete and stop: %s", cycle, state)
		}
	}
	entries, err := os.ReadDir(filepath.Join(s.Config.DataDir, "plugins"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatal("terminated sandbox was not removed")
	}
}

func TestPluginDemandPreservesLegacySourceSchedules(t *testing.T) {
	zone, err := time.LoadLocation("Europe/Moscow")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 11, 2, 9, 16, 0, 0, zone)
	source := M{"plugin_id": "synthetic", "package_id": "tabs_new_services", "permissions": []any{pluginTaskWrite}, "last_sync_at": now.Add(-time.Minute)}
	if pluginSyncDue(source, nil, now) {
		t.Fatal("quarter-hour schedule became continuous polling")
	}
	if !pluginSyncDue(source, nil, now.Add(14*time.Minute)) {
		t.Fatal("quarter-hour sync was not scheduled")
	}
	source["last_sync_at"] = nil
	if pluginSyncDue(source, nil, now.Add(10*time.Hour)) {
		t.Fatal("source process started outside working hours")
	}
	source["package_id"] = "mts_link_meetings"
	source["last_sync_at"] = now.Add(-5 * time.Minute)
	if pluginSyncDue(source, nil, now) {
		t.Fatal("legacy MTS interval changed")
	}
	source["package_id"] = "jira_resources"
	source["last_sync_at"] = now.Add(-time.Minute)
	if !pluginSyncDue(source, nil, now) {
		t.Fatal("legacy Jira interval changed")
	}
}
