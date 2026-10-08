package server

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestResourceReferencesUseOnlyPluginDeclaredPatterns(t *testing.T) {
	if !validPluginResourceRule(pluginResourceRule{URLSetting: "base_url", Pattern: `docs/[A-Za-z0-9]+`, Type: "document", Operations: []string{"availability", "get", "search"}}) ||
		validPluginResourceRule(pluginResourceRule{URLSetting: "base_url", Pattern: `[`, Type: "document", Operations: []string{"availability", "get"}}) ||
		validPluginResourceRule(pluginResourceRule{URLSetting: "base_url", Pattern: `browse/[A-Z]+-[0-9]+`, Type: "task", Operations: []string{"get"}}) {
		t.Fatal("resource rule validation failed")
	}
	rules := []activeResourceRule{
		{PluginID: "specific", Prefix: "https://wiki.example.test/", Pattern: `https://wiki[.]example[.]test/docs/[A-Za-z0-9]+`, Type: "document"},
		{PluginID: "tracker", Prefix: "https://jira.example.test/", Pattern: `https://jira[.]example[.]test/browse/[A-Z]+-[0-9]+`, Type: "task"},
	}
	refs := extractResourceReferences("See https://jira.example.test/browse/ARC-42 and https://wiki.example.test/docs/requirements. Ignore https://other.example.test/browse/ARC-42", rules)
	if len(refs) != 2 || refs[0].Rule.PluginID != "specific" || refs[1].Reference != "https://jira.example.test/browse/ARC-42" {
		t.Fatal(refs)
	}
	if !resourceRuleConflict("https://jira.example.test/", "https://jira.example.test/team/") || resourceRuleConflict("https://jira.example.test/", "https://other.example.test/") {
		t.Fatal("invalid prefix conflict detection")
	}
}

func TestInterruptedPluginResourceJobIsClaimedAgain(t *testing.T) {
	s := testServer(t)
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "resume_resource", "label": "Sample resource source", "permissions": []string{pluginResourceRead},
	}, 201).(map[string]any)
	if _, err := s.Pool.Exec(context.Background(), `INSERT INTO plugin_resource_rules(plugin_id,prefix,pattern,resource_type,operations,active)
		VALUES ('resume_resource','https://wiki.example.test/','https://wiki[.]example[.]test/docs/[0-9]+','document','["search"]',true)`); err != nil {
		t.Fatal(err)
	}
	call(t, s, "POST", "/api/v1/admin/plugins/resume_resource/resources:search", M{"query": "Sample requirements"}, 202)
	claim := func(nonce string) M {
		result := signedPluginPathCall(t, s, "resume_resource", str(created, "secret"), nonce,
			"resource-jobs:claim", M{}, 200)
		jobs := result["jobs"].([]any)
		if len(jobs) != 1 {
			t.Fatalf("expected one resource job, got %v", jobs)
		}
		return M(jobs[0].(map[string]any))
	}
	first := claim("resume_resource_claim_01")
	if _, err := s.Pool.Exec(context.Background(), "UPDATE plugin_resource_searches SET lease_until=now()-interval '1 second' WHERE id=$1", first["search_id"]); err != nil {
		t.Fatal(err)
	}
	second := claim("resume_resource_claim_02")
	if first["search_id"] != second["search_id"] || first["claim_id"] == second["claim_id"] {
		t.Fatal("interrupted job was not reclaimed", first, second)
	}
}

func TestJiraPatternsRemainScopedToEachInstance(t *testing.T) {
	rules := []activeResourceRule{
		{PluginID: "jira_a", Prefix: "https://jira.example.com/", Pattern: `(?i)https://jira[.]example[.]com/browse/[A-Z]+-[0-9]+`, Type: "task"},
		{PluginID: "jira_b", Prefix: "https://jira.other.example/", Pattern: `(?i)https://jira[.]other[.]example/browse/[A-Z]+-[0-9]+`, Type: "task"},
	}
	refs := extractResourceReferences("https://jira.example.com/browse/ARC-42 https://jira.other.example/browse/ARC-42 https://jira.example.com.evil.test/browse/ARC-42", rules)
	if len(refs) != 2 || refs[0].Rule.PluginID != "jira_a" || refs[1].Rule.PluginID != "jira_b" {
		t.Fatal(refs)
	}
}

func TestResourceRuleConflictRequiresOwnerOverride(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	for _, id := range []string{"first_resource", "second_resource"} {
		call(t, s, "POST", "/api/v1/admin/plugins", M{
			"id": id, "label": id, "permissions": []string{pluginResourceRead},
		}, 201)
		if err := os.MkdirAll(filepath.Join(s.Config.DataDir, "plugin-configs"), 0700); err != nil {
			t.Fatal(err)
		}
		settings, _ := json.Marshal(M{"base_url": "https://jira.example.test"})
		if err := os.WriteFile(s.pluginSettingsPath(id), settings, 0600); err != nil {
			t.Fatal(err)
		}
	}
	manifest := M{"resource_rules": []any{map[string]any{
		"url_setting": "base_url", "pattern": `browse/[A-Z]+-[0-9]+`, "type": "task", "operations": []any{"availability", "get"},
	}}}
	if _, err := s.job(context.Background(), func(q *request) bool {
		if conflicts := q.activateResourceRules("first_resource", manifest, false); len(conflicts) != 0 {
			t.Fatal(conflicts)
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.job(context.Background(), func(q *request) bool {
		if conflicts := q.activateResourceRules("second_resource", manifest, false); len(conflicts) != 1 {
			t.Fatal("conflict was not detected", conflicts)
		}
		return false
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.job(context.Background(), func(q *request) bool {
		q.activateResourceRules("second_resource", manifest, true)
		return true
	}); err != nil {
		t.Fatal(err)
	}
	var owner string
	if err := s.Pool.QueryRow(context.Background(), "SELECT plugin_id FROM plugin_resource_rules WHERE prefix='https://jira.example.test/' AND active").Scan(&owner); err != nil || owner != "second_resource" {
		t.Fatal("owner override failed", owner, err)
	}
}

func TestResourceContextWaitsAndResumesFromPluginAvailability(t *testing.T) {
	s := testServer(t)
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "resource_source", "label": "Resource source", "permissions": []string{pluginResourceRead},
	}, 201).(map[string]any)
	secret := str(created, "secret")
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO plugin_resource_rules(plugin_id,prefix,pattern,resource_type,operations)
		VALUES ('resource_source','https://jira.example.test/','https://jira[.]example[.]test/browse/[A-Z]+-[0-9]+','task','["availability","get"]'),
		('resource_source','https://wiki.example.test/','https://wiki[.]example[.]test/docs/[0-9]+','document','["availability","get"]')`)
	if err != nil {
		t.Fatal(err)
	}
	var eventID string
	if _, err := s.job(context.Background(), func(q *request) bool {
		event := q.insert("communication_events", M{"source_id": created["source_id"], "source_type": "plugin",
			"external_id": "resource-test", "event_type": "message", "direction": "INCOMING",
			"occurred_at": time.Now().UTC(), "subject": "Review sample task", "body": "Check https://jira.example.test/browse/ARC-42",
			"content_hash": "resource-test"})
		eventID = str(event, "id")
		waiting, _ := q.prepareExternalContext(event)
		if !waiting {
			t.Fatal("analysis did not wait for resource")
		}
		return true
	}); err != nil {
		t.Fatal(err)
	}
	claim := func(nonce string) M {
		result := signedPluginPathCall(t, s, "resource_source", secret, nonce,
			"resource-jobs:claim", M{}, 200)
		jobs := result["jobs"].([]any)
		if len(jobs) != 1 {
			t.Fatalf("expected one job, got %v", jobs)
		}
		return M(jobs[0].(map[string]any))
	}
	complete := func(nonce string, job M, status string, resource M) {
		body := M{"event_id": job["event_id"], "reference": job["reference"],
			"claim_id": job["claim_id"], "status": status}
		if resource != nil {
			body["resource"] = resource
		}
		signedPluginPathCall(t, s, "resource_source", secret, nonce, "resource-jobs:complete", body, 200)
	}
	first := claim("resource_claim_000001")
	if first["operation"] != "availability" || first["reference"] != "https://jira.example.test/browse/ARC-42" {
		t.Fatal(first)
	}
	complete("resource_done_000001", first, "unavailable", nil)
	if jobs := signedPluginPathCall(t, s, "resource_source", secret, "resource_claim_000002",
		"resource-jobs:claim", M{}, 200)["jobs"].([]any); len(jobs) != 0 {
		t.Fatal("unavailable resource was retried", jobs)
	}
	signedPluginPathCall(t, s, "resource_source", secret, "resource_notify_0001",
		"resource-availability", M{"available": true}, 200)
	complete("resource_done_000002", claim("resource_claim_000003"), "available", nil)
	complete("resource_done_000003", claim("resource_claim_000004"), "available", M{
		"type": "task", "title": "Review sample design", "content": "Review the requirements and document constraints.",
		"url": "https://jira.example.test/browse/ARC-42", "version": "3", "updated_at": time.Now().UTC().Format(time.RFC3339),
		"links": []M{{"relation": "parent", "reference": "https://wiki.example.test/docs/9"}},
	})
	complete("resource_done_000004", claim("resource_claim_000005"), "available", nil)
	complete("resource_done_000005", claim("resource_claim_000006"), "available", M{
		"type": "document", "title": "Requirements", "content": "The system must preserve traceability.",
		"url": "https://wiki.example.test/docs/9", "version": "7", "updated_at": time.Now().UTC().Format(time.RFC3339),
	})
	var state string
	if err := s.Pool.QueryRow(context.Background(), "SELECT analysis_state FROM communication_events WHERE id=$1", eventID).Scan(&state); err != nil || state != "PENDING" {
		t.Fatal("analysis did not resume", state, err)
	}
	if _, err := s.job(context.Background(), func(q *request) bool {
		ready, gaps := externalContextPayload(q.externalContextRows(eventID), 8000)
		if len(ready) != 2 || len(gaps) != 0 || ready[1]["relation"] != "parent" {
			t.Fatal("linked resource was not preserved", ready, gaps)
		}
		return false
	}); err != nil {
		t.Fatal(err)
	}
}

func TestPluginResourceSearchStaysSeparateFromLinkedContext(t *testing.T) {
	s := testServer(t)
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "search_source", "label": "Search source", "permissions": []string{pluginResourceRead},
	}, 201).(map[string]any)
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO plugin_resource_rules(plugin_id,prefix,pattern,resource_type,operations)
		VALUES ('search_source','https://jira.example.test/','https://jira[.]example[.]test/browse/[A-Z]+-[0-9]+','task','["availability","get","search"]')`)
	if err != nil {
		t.Fatal(err)
	}
	queued := call(t, s, "POST", "/api/v1/admin/plugins/search_source/resources:search", M{"query": "sample requirements"}, 202).(map[string]any)
	secret := str(created, "secret")
	claim := signedPluginPathCall(t, s, "search_source", secret, "search_claim_0001", "resource-jobs:claim", M{}, 200)
	jobs := claim["jobs"].([]any)
	if len(jobs) != 1 {
		t.Fatal(jobs)
	}
	job := M(jobs[0].(map[string]any))
	if job["operation"] != "search" || job["search_id"] != queued["id"] {
		t.Fatal(job)
	}
	signedPluginPathCall(t, s, "search_source", secret, "search_done_00001", "resource-jobs:complete", M{
		"search_id": job["search_id"], "claim_id": job["claim_id"], "status": "available",
		"results": []M{{"type": "task", "title": "Sample task", "content": "Review requirements",
			"url": "https://tracker.example.test/ARC-8", "version": "1", "updated_at": time.Now().UTC().Format(time.RFC3339)}},
	}, 200)
	read := call(t, s, "GET", "/api/v1/admin/plugins/resource-searches/"+str(queued, "id"), nil, 200).(map[string]any)
	if read["state"] != "READY" || len(read["results"].([]any)) != 1 {
		t.Fatal(read)
	}
}
