package server

import (
	"encoding/json"
	"sort"
)

// The provider owns both metric values and their presentation contract. The UI
// knows no source types or metric keys. Plugin manifests implement the same contract.
type sourceMetricDefinition struct {
	Key     string `json:"key"`
	Label   string `json:"label"`
	Format  string `json:"format,omitempty"`
	Unit    string `json:"unit,omitempty"`
	Summary bool   `json:"summary"`
}

type sourceMetricsProvider interface {
	Definitions() []sourceMetricDefinition
	Collect(*request) map[string]M
}

type sourceMeasurement struct {
	Definitions []sourceMetricDefinition
	Values      M
	Legacy      bool
}

func (q *request) sourceMeasurements(sources []M) map[string]sourceMeasurement {
	communication := communicationMetricsProvider{}
	folders := folderMetricsProvider{}
	providers := map[string]sourceMetricsProvider{
		"imap": communication, "exchange": communication, "mts_link": communication,
		"external_tasks": communication, "plugin": communication, "folder": folders,
	}
	// Bulk collection avoids a query per source when the monitoring list grows.
	values := map[sourceMetricsProvider]map[string]M{
		communication: communication.Collect(q), folders: folders.Collect(q),
	}
	result := map[string]sourceMeasurement{}
	for _, source := range sources {
		provider := providers[str(source, "source_type")]
		if provider == nil {
			continue
		}
		definitions := provider.Definitions()
		legacy := source["plugin_id"] != nil
		if source["plugin_id"] != nil {
			if raw, declared := obj(source, "package_manifest")["status_metrics"]; declared {
				legacy = false
				definitions = []sourceMetricDefinition{}
				_ = json.Unmarshal(must(json.Marshal(raw)), &definitions)
			}
		}
		result[str(source, "id")] = sourceMeasurement{Definitions: definitions, Values: values[provider][str(source, "id")], Legacy: legacy}
	}
	return result
}

func validMetricDefinitions(definitions []sourceMetricDefinition) bool {
	if len(definitions) > 64 {
		return false
	}
	seen := map[string]bool{}
	for _, d := range definitions {
		if !pluginMetricName.MatchString(d.Key) || seen[d.Key] || clean(d.Label) == "" || len([]rune(d.Label)) > 200 || len([]rune(d.Unit)) > 32 {
			return false
		}
		if d.Format != "" && d.Format != "number" && d.Format != "integer" && d.Format != "percent" {
			return false
		}
		seen[d.Key] = true
	}
	return true
}

// Compatibility for packages created before declarations existed: keep their
// own counters visible until they adopt an explicit presentation contract.
func (m sourceMeasurement) definitions(values M) []sourceMetricDefinition {
	if !m.Legacy {
		return m.Definitions
	}
	definitions := append([]sourceMetricDefinition{}, m.Definitions...)
	known := map[string]bool{}
	for _, d := range definitions {
		known[d.Key] = true
	}
	keys := []string{}
	for key := range values {
		if !known[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	for _, key := range keys {
		definitions = append(definitions, sourceMetricDefinition{Key: key, Label: key, Summary: true})
	}
	return definitions
}

func inheritMetricDefinitions(manifest M, definitions []sourceMetricDefinition) {
	if definitions != nil {
		manifest["status_metrics"] = definitions
	}
}
