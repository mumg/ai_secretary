package server

import (
	"context"
	"encoding/json"
	"math"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPluginDiagnosticDeclarationsAreBoundedAndCannotIntroduceCodeOrWrites(t *testing.T) {
	valid := pluginDiagnosticDefinition{ID: "status", Name: "Source status", Operation: "source_status", LLMInstructions: "Check enabled before testing the queue."}
	if !validPluginDiagnostics(&pluginDiagnostics{Version: 1, Functions: []pluginDiagnosticDefinition{valid}}, "synthetic") {
		t.Fatal("valid declarations rejected")
	}
	for _, invalid := range []pluginDiagnosticDefinition{
		{ID: "shell", Name: "Shell", Operation: "shell", LLMInstructions: "Run a command"},
		{ID: "reset", Name: "Reset", Operation: "source_auth_reset", LLMInstructions: "Reset without asking"},
		{ID: "wrong", Name: "MTS", Operation: "mts_link_groups", LLMInstructions: "Check groups"},
		{ID: "x", Name: "\x1b[31m", Operation: "source_status", LLMInstructions: "Check"},
		{ID: "x", Name: "Status", Operation: "source_status", LLMInstructions: strings.Repeat("x", 1025)},
	} {
		if validPluginDiagnostics(&pluginDiagnostics{Version: 1, Functions: []pluginDiagnosticDefinition{invalid}}, "synthetic") {
			t.Fatal("unsafe declarations accepted")
		}
	}
	if validPluginDiagnostics(&pluginDiagnostics{Version: 1, Functions: []pluginDiagnosticDefinition{valid, valid}}, "synthetic") {
		t.Fatal("duplicate function accepted")
	}
	before := M{"settings_fields": []M{{"id": "token", "secret": true}}}
	after := M{"settings_fields": before["settings_fields"], "diagnostics": pluginDiagnostics{Version: 1, Functions: []pluginDiagnosticDefinition{valid}}}
	if !pluginConfigurationUnchanged(before, after, []string{"conversations.write"}, []string{"conversations.write"}) {
		t.Fatal("diagnostics-only upgrade resets configuration")
	}
	if sourcePluginManifest(after, M{})["diagnostics"] == nil {
		t.Fatal("capability failed to inherit diagnostics")
	}
}

func TestPluginDiagnosticProjectionRejectsStringsUnknownMetricsAndNonFiniteValues(t *testing.T) {
	q := &request{}
	for _, values := range []M{{"pending": "private"}, {"private_body": 1}, {"pending": -1}, {"pending": 1.5}, {"pending": math.NaN()}, {"pending": math.Inf(1)}} {
		if q.projectSupportDiagnostic("source_queues", "ok", values).Status != "failed" {
			t.Fatal("unsafe diagnostic output accepted")
		}
	}
	if result := q.projectSupportDiagnostic("source_queues", "ok", M{"pending": int64(3)}); result.Metrics["pending"] != 3 {
		t.Fatal("integer counts lost")
	}
}

func TestPluginDiagnosticDeclarationsInAllBundledPackages(t *testing.T) {
	for _, directory := range []string{"plugins/mts_link", "plugins/jira", "plugins/gitlab", "plugins/confluence", "plugins/mr_workflow", "extensions/tasks_tabs_new_services"} {
		t.Run(directory, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "synthetic.secretary-plugin")
			command := exec.Command("python3", filepath.Join("../../..", directory, "build_plugin.py"), "--output", output)
			if data, err := command.CombinedOutput(); err != nil {
				t.Fatalf("package build: %v %s", err, data)
			}
			manifest, _, err := inspectPluginPackage(must(os.ReadFile(output)))
			if err != nil || manifest.Diagnostics == nil || len(manifest.Diagnostics.Functions) == 0 {
				t.Fatal("invalid or missing bundled diagnostics", err)
			}
		})
	}
}

func TestPluginDiagnosticsCatalogScopesResultsAndNeverExportsUserData(t *testing.T) {
	s, id := mtsResetFixture(t)
	const private = "SYNTHETIC_PRIVATE_ACCOUNT synthetic-person@example.test"
	policyJob(t, s, func(q *request) {
		q.exec("UPDATE communication_sources SET label=$2 WHERE id=(SELECT source_id FROM plugin_installations WHERE id=$1)", id, private)
	})
	catalog := call(t, s, "GET", "/api/v1/admin/support/functions", nil, 200).(map[string]any)
	functions := catalog["functions"].([]any)
	if len(functions) != 6 {
		t.Fatal("MTS package did not declare its checks", len(functions))
	}
	encoded := string(must(json.Marshal(catalog)))
	for _, secret := range []string{id, private, "synthetic-access", "synthetic-refresh", "Synthetic imported message"} {
		if strings.Contains(encoded, secret) {
			t.Fatal("private source data in catalog")
		}
	}
	seenGroups := false
	for _, value := range functions {
		function := value.(map[string]any)
		result := call(t, s, "POST", "/api/v1/admin/support/check", M{"revision": catalog["revision"], "slot": function["slot"]}, 200).(map[string]any)
		if result["status"] != "ok" {
			t.Fatal("local check failed", function["id"], result)
		}
		if function["id"] == "groups" {
			seenGroups = true
			metrics := obj(result, "metrics")
			if num(metrics, "tracked_chats") != 1 || num(metrics, "messages") != 1 || num(metrics, "missing_threads") != 1 {
				t.Fatal("MTS pipeline scope is incorrect", metrics)
			}
		}
		if function["id"] == "configuration" && num(obj(result, "metrics"), "auth_configured") != 1 {
			t.Fatal("saved login missing from diagnostic")
		}
		body := string(must(json.Marshal(result)))
		for _, secret := range []string{id, private, "synthetic-access", "synthetic-refresh", "Synthetic imported message"} {
			if strings.Contains(body, secret) {
				t.Fatal("private data in result")
			}
		}
	}
	if !seenGroups {
		t.Fatal("group check missing")
	}
	call(t, s, "POST", "/api/v1/admin/support/check", M{"revision": catalog["revision"], "slot": 1, "apply": true}, 422)
	// Any change of source composition invalidates every old numeric binding.
	call(t, s, "POST", "/api/v1/admin/plugins/mts_link_meetings/sources", M{"capability_id": "transcripts", "label": "Synthetic second source"}, 201)
	call(t, s, "POST", "/api/v1/admin/support/check", M{"revision": catalog["revision"], "slot": 1}, 409)
	next := call(t, s, "GET", "/api/v1/admin/support/functions", nil, 200).(map[string]any)
	if num(next, "revision") <= num(catalog, "revision") || len(next["functions"].([]any)) != 12 {
		t.Fatal("catalog revision did not change")
	}
}

func TestOldPluginReceivesCommonDiagnosticFunctionsWithoutADeclaration(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "synthetic_old_package", "label": "Synthetic old source", "permissions": []string{"conversations.write"}}, 201)
	catalog := call(t, s, "GET", "/api/v1/admin/support/functions", nil, 200).(map[string]any)
	if len(catalog["functions"].([]any)) != 5 {
		t.Fatal("old package lost common diagnostics")
	}
	if strings.Contains(string(must(json.Marshal(catalog))), "synthetic_old_package") {
		t.Fatal("private legacy identity exported as package metadata")
	}
	for _, value := range catalog["functions"].([]any) {
		function := value.(map[string]any)
		if function["id"] == "connection" {
			r := call(t, s, "POST", "/api/v1/admin/support/check", M{"revision": catalog["revision"], "slot": function["slot"]}, 200).(map[string]any)
			if r["status"] != "unsupported" {
				t.Fatal("missing handler reported success")
			}
		}
	}
	// A PAT is saved authentication even when the package has no SSO flow.
	policySQL(t, s, `UPDATE plugin_installations SET package_manifest='{"settings_fields":[{"id":"api_token","secret":true,"required":true}]}' WHERE id='synthetic_old_package'`)
	check(writePluginConfig(s.pluginSettingsPath("synthetic_old_package"), map[string]string{"api_token": "synthetic-private-token"}))
	current := call(t, s, "GET", "/api/v1/admin/support/functions", nil, 200).(map[string]any)
	for _, value := range current["functions"].([]any) {
		f := value.(map[string]any)
		if f["id"] == "configuration" {
			result := call(t, s, "POST", "/api/v1/admin/support/check", M{"revision": current["revision"], "slot": f["slot"]}, 200).(map[string]any)
			if num(obj(result, "metrics"), "auth_configured") != 1 || num(obj(result, "metrics"), "auth_required") != 1 {
				t.Fatal("saved PAT mistaken for missing SSO")
			}
		}
	}
	policySQL(t, s, `UPDATE plugin_installations SET package_manifest='{"kind":"workflow"}' WHERE id='synthetic_old_package'`)
	current = call(t, s, "GET", "/api/v1/admin/support/functions", nil, 200).(map[string]any)
	if len(current["functions"].([]any)) != 6 {
		t.Fatal("workflow package lost run diagnostics")
	}
	for _, value := range current["functions"].([]any) {
		f := value.(map[string]any)
		if f["id"] == "workflows" {
			result := call(t, s, "POST", "/api/v1/admin/support/check", M{"revision": current["revision"], "slot": f["slot"]}, 200).(map[string]any)
			if result["status"] != "ok" {
				t.Fatal("workflow run query failed", result)
			}
		}
	}
}

func TestPluginDiagnosticsRealCoreToEncryptedUtilityBridge(t *testing.T) {
	s, _ := mtsResetFixture(t)
	api := httptest.NewServer(s)
	defer api.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, "go", "test", "-race", "./internal/support", "-run", "^TestCorePluginAPIEncryptedBridge$", "-count=1")
	command.Dir = "../../../platforms/windows"
	command.Env = append(os.Environ(), "SUPPORT_CORE_TEST_URL="+api.URL)
	if output, err := command.CombinedOutput(); err != nil {
		t.Fatalf("core/utility encrypted bridge failed: %v\n%s", err, output)
	}
}
