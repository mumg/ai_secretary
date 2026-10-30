package server

import (
	"encoding/json"
	"reflect"
)

// Capability application and upgrade compatibility share a single field list.
// Absent metric/icon declarations inherit package defaults; the other fields
// are source-owned, including explicit empty values that clear old settings.
var pluginCapabilityFields = []struct {
	Key         string
	Reconfigure bool
	Inherit     bool
}{
	{"adapter_type", false, false},
	{"direct_connection", false, false},
	{"connection_check", false, true},
	{"source_mode", false, true},
	{"settings_fields", true, false},
	{"configuration_steps", true, false},
	{"auth_flows", true, false},
	{"resource_rules", true, false},
	{"delete_imported_data_on_delete", false, false},
	{"status_metrics", false, true},
	{"icon", false, true},
	{"workflow_components", false, false},
	{"tools", false, false},
	{"file_readers", false, false},
	{"diagnostics", false, true},
	{"address_book", false, true},
}

func sourcePluginManifest(manifest, capability any) M {
	var clone, source M
	check(json.Unmarshal(must(json.Marshal(manifest)), &clone))
	check(json.Unmarshal(must(json.Marshal(capability)), &source))
	for _, field := range pluginCapabilityFields {
		value, exists := source[field.Key]
		if field.Inherit && (!exists || field.Key == "icon" && value == "") {
			continue
		}
		clone[field.Key] = value
	}
	clone["direct_connection"] = true
	for _, raw := range array(clone["settings_fields"]) {
		M(raw.(map[string]any))["scope"] = "source"
	}
	return clone
}

// A code-only upgrade may keep configured sources running. Changes to the
// configuration flow, resource ownership or granted permissions need review.
func pluginConfigurationUnchanged(current, next M, currentPermissions, nextPermissions any) bool {
	if !samePluginConfigurationValue(currentPermissions, nextPermissions) {
		return false
	}
	for _, field := range pluginCapabilityFields {
		if field.Reconfigure && !samePluginConfigurationValue(current[field.Key], next[field.Key]) {
			return false
		}
	}
	return true
}

func samePluginConfigurationValue(current, next any) bool {
	var left, right any
	check(json.Unmarshal(must(json.Marshal(current)), &left))
	check(json.Unmarshal(must(json.Marshal(next)), &right))
	return reflect.DeepEqual(left, right)
}

func sourceAddressField(manifest M, key string) bool {
	if key == "base_url" || key == "url" || key == "server_url" {
		return true
	}
	for _, raw := range array(manifest["resource_rules"]) {
		if str(M(raw.(map[string]any)), "url_setting") == key {
			return true
		}
	}
	for _, raw := range array(manifest["auth_flows"]) {
		if str(M(raw.(map[string]any)), "start_url_setting") == key {
			return true
		}
	}
	return false
}
