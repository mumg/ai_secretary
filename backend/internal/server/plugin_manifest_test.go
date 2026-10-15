package server

import "testing"

func TestSourceManifestAppliesCapabilityWithoutMutatingTemplate(t *testing.T) {
	root := M{"icon": "default.png", "status_metrics": []M{{"key": "sample_count"}}, "auth_flows": []M{{"id": "old"}}, "analysis_types": []M{{"id": "sample"}}}
	capability := M{"settings_fields": []M{{"id": "endpoint"}}, "auth_flows": []M{}, "delete_imported_data_on_delete": true}
	clone := sourcePluginManifest(root, capability)
	if str(clone, "icon") != "default.png" || clone["status_metrics"] == nil || clone["analysis_types"] == nil || !boolean(clone, "delete_imported_data_on_delete") {
		t.Fatal("package defaults or source ownership lost")
	}
	if !samePluginConfigurationValue(clone["auth_flows"], []M{}) {
		t.Fatal("explicit empty auth flows did not clear template")
	}
	objSlice := clone["analysis_types"].([]any)
	objSlice[0].(map[string]any)["id"] = "changed"
	if root["analysis_types"].([]M)[0]["id"] != "sample" {
		t.Fatal("source manifest aliases template data")
	}
	if pluginConfigurationUnchanged(root, clone, []string{"auth.interactive"}, []string{"auth.interactive"}) {
		t.Fatal("changed auth flow did not require configuration")
	}
}
