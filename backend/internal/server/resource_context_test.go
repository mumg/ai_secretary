package server

import (
	"context"
	"testing"
	"time"
)

func TestResourceReferencesPreferRegisteredPrefix(t *testing.T) {
	if !validPluginResourceRule(pluginResourceRule{Prefix: "https://wiki.example.test/docs/", Type: "document", Operations: []string{"availability", "get", "search"}}) ||
		validPluginResourceRule(pluginResourceRule{Prefix: "https://", Type: "document", Operations: []string{"availability", "get"}}) ||
		validPluginResourceRule(pluginResourceRule{Prefix: "ABC-", Type: "task", Operations: []string{"get"}}) {
		t.Fatal("resource rule validation failed")
	}
	rules := []activeResourceRule{
		{PluginID: "specific", Prefix: "https://wiki.example.test/docs/", Type: "document"},
		{PluginID: "general", Prefix: "https://wiki.example.test/", Type: "document"},
		{PluginID: "tracker", Prefix: "ARC-", Type: "task"},
	}
	refs := extractResourceReferences("See ARC-42 and https://wiki.example.test/docs/requirements?rev=2. ARC-42", rules)
	if len(refs) != 2 || refs[0].Rule.PluginID != "specific" || refs[1].Reference != "ARC-42" {
		t.Fatal(refs)
	}
	if !resourceRuleConflict("ARC-", "ARC-2026-") || resourceRuleConflict("ARC-", "DOC-") {
		t.Fatal("invalid prefix conflict detection")
	}
}

func TestResourceRuleConflictRequiresOwnerOverride(t *testing.T) {
	s := testServer(t)
	for _, id := range []string{"first_resource", "second_resource"} {
		call(t, s, "POST", "/api/v1/admin/plugins", M{
			"id": id, "label": id, "permissions": []string{pluginResourceRead},
		}, 201)
	}
	manifest := M{"resource_rules": []any{map[string]any{
		"prefix": "ARC-", "type": "task", "operations": []any{"availability", "get"},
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
	if err := s.Pool.QueryRow(context.Background(), "SELECT plugin_id FROM plugin_resource_rules WHERE prefix='ARC-' AND active").Scan(&owner); err != nil || owner != "second_resource" {
		t.Fatal("owner override failed", owner, err)
	}
}

func TestResourceContextWaitsAndResumesFromPluginAvailability(t *testing.T) {
	s := testServer(t)
	created := call(t, s, "POST", "/api/v1/admin/plugins", M{
		"id": "resource_source", "label": "Resource source", "permissions": []string{pluginResourceRead},
	}, 201).(map[string]any)
	secret := str(created, "secret")
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO plugin_resource_rules(plugin_id,prefix,resource_type,operations)
		VALUES ('resource_source','ARC-','task','["availability","get"]'),
		('resource_source','DOC-','document','["availability","get"]')`)
	if err != nil {
		t.Fatal(err)
	}
	var eventID string
	if _, err := s.job(context.Background(), func(q *request) bool {
		event := q.insert("communication_events", M{"source_id": created["source_id"], "source_type": "plugin",
			"external_id": "resource-test", "event_type": "message", "direction": "INCOMING",
			"occurred_at": time.Now().UTC(), "subject": "Review ARC-42", "body": "Check the linked task",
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
	if first["operation"] != "availability" || first["reference"] != "ARC-42" {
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
		"url": "https://tracker.example.test/ARC-42", "version": "3", "updated_at": time.Now().UTC().Format(time.RFC3339),
		"links": []M{{"relation": "parent", "reference": "DOC-9"}},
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
	_, err := s.Pool.Exec(context.Background(), `INSERT INTO plugin_resource_rules(plugin_id,prefix,resource_type,operations)
		VALUES ('search_source','ARC-','task','["availability","get","search"]')`)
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
