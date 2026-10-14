package server

import (
	"context"
	"testing"
)

func TestPluginDeclaresMetricsPerSourceAndUpgrade(t *testing.T) {
	s := testServer(t)
	s.Config.DataDir = t.TempDir()
	packageFor := func(version, label string) []byte {
		return testSourcePluginPackage(t, version, func(m M) {
			m["status_metrics"] = []M{{"key": "package_metric", "label": "Package metric", "summary": true}}
			m["source_capabilities"].([]M)[0]["status_metrics"] = []M{
				{"key": "custom_total", "label": label, "format": "integer", "unit": "items", "summary": true},
				{"key": "source_events", "label": "Archived records", "format": "integer", "summary": false},
			}
		})
	}
	uploadSourcePluginPackage(t, s, packageFor("1.0.0", "Custom total"), 201)
	instance := call(t, s, "POST", "/api/v1/admin/plugins/sample_wiki/sources", M{"capability_id": "pages", "label": "Sample metrics source"}, 201).(map[string]any)
	id := str(instance, "id")
	_, err := s.job(context.Background(), func(q *request) bool {
		q.component("plugin-"+id, M{"label": "Sample metrics source", "component_type": "external_loader", "status": "OK", "metrics": M{"custom_total": 7, "unlisted": 99}})
		return true
	})
	if err != nil {
		t.Fatal(err)
	}
	verify := func(label string) {
		t.Helper()
		status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
		for _, v := range status["components"].([]any) {
			c := M(v.(map[string]any))
			if c["id"] != "plugin-"+id {
				continue
			}
			defs, ok := c["metric_definitions"].([]any)
			if !ok || len(defs) != 2 || str(M(defs[0].(map[string]any)), "label") != label {
				t.Fatalf("declaration lost or package fallback overrode source: %v", c)
			}
			if num(obj(c, "metrics"), "custom_total") != 7 || num(obj(c, "metrics"), "source_events") != 0 {
				t.Fatalf("metric values lost: %v", c)
			}
			return
		}
		t.Fatal("plugin metrics missing from status")
	}
	verify("Custom total")
	uploadSourcePluginPackage(t, s, packageFor("1.0.1", "Updated total"), 200)
	verify("Updated total")
}

func TestPluginMetricDeclarationValidation(t *testing.T) {
	for name, definitions := range map[string][]M{
		"duplicate":          {{"key": "items", "label": "Items"}, {"key": "items", "label": "Other"}},
		"invalid_key":        {{"key": "bad.key", "label": "Items"}},
		"empty_label":        {{"key": "items", "label": " "}},
		"unsupported_format": {{"key": "items", "label": "Items", "format": "html"}},
	} {
		t.Run(name, func(t *testing.T) {
			for _, scope := range []string{"package", "source"} {
				raw := testSourcePluginPackage(t, "1.0.0", func(m M) {
					if scope == "package" {
						m["status_metrics"] = definitions
					} else {
						m["source_capabilities"].([]M)[0]["status_metrics"] = definitions
					}
				})
				if _, _, err := inspectPluginPackage(raw); err == nil {
					t.Fatalf("invalid %s declaration accepted", scope)
				}
			}
		})
	}
}

func TestLegacyPluginMetricCompatibility(t *testing.T) {
	m := sourceMeasurement{Definitions: (communicationMetricsProvider{}).Definitions(), Legacy: true}
	definitions := m.definitions(M{"old_custom_metric": 7})
	if definitions[len(definitions)-1].Key != "old_custom_metric" {
		t.Fatal("legacy counter hidden")
	}
	m.Legacy = false
	if len(m.definitions(M{"unlisted_metric": 7})) != len(m.Definitions) {
		t.Fatal("undeclared metric exposed")
	}
}

func TestPluginMetricDeclarationEmptyOverrideAndInheritance(t *testing.T) {
	for _, empty := range []bool{false, true} {
		s := testServer(t)
		s.Config.DataDir = t.TempDir()
		raw := testSourcePluginPackage(t, "1.0.0", func(m M) {
			m["status_metrics"] = []M{{"key": "package_metric", "label": "Package metric", "summary": true}}
			if empty {
				m["source_capabilities"].([]M)[0]["status_metrics"] = []M{}
			}
		})
		uploadSourcePluginPackage(t, s, raw, 201)
		instance := call(t, s, "POST", "/api/v1/admin/plugins/sample_wiki/sources", M{"capability_id": "pages", "label": "Sample source"}, 201).(map[string]any)
		status := call(t, s, "GET", "/api/v1/system/status", nil, 200).(map[string]any)
		found := false
		for _, v := range status["components"].([]any) {
			row := M(v.(map[string]any))
			if row["id"] != "plugin-"+str(instance, "id") {
				continue
			}
			found = true
			defs, ok := row["metric_definitions"].([]any)
			if !ok {
				t.Fatal("missing declaration")
			}
			want := 1
			if empty {
				want = 0
			}
			if len(defs) != want {
				t.Fatalf("empty=%v: got %v", empty, defs)
			}
		}
		if !found {
			t.Fatal("missing source")
		}
	}
}
