package server

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestJiraReadContractDescribesNestedIssue(t *testing.T) {
	raw, err := os.ReadFile("../../../plugins/jira/tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var tools []M
	check(json.Unmarshal(raw, &tools))
	tool := chatCatalogTool(tools, "jira_issue_get")
	schema := obj(tool, "output_schema")
	fields := structureProperty(schema, "issue", "custom_fields")
	if fields["type"] != "array" || structureProperty(fields, "*", "value")["type"] != "string" {
		t.Fatal("Jira read contract hides the actual custom field shape")
	}
	response := syntheticNestedIssue()
	issue := obj(response, "issue")
	issue["id"], issue["url"], issue["summary"] = "42", "https://jira.example.test/browse/DEMO-42", "Synthetic task"
	issue["description_truncated"], issue["custom_fields_truncated"], issue["attachments_truncated"] = false, false, false
	issue["attachments"] = []M{}
	customFields := workflowRecords(issue["custom_fields"])
	customFields[0]["value_truncated"] = false
	issue["custom_fields"] = customFields
	if problem := workflowSchemaProblem(schema, response); problem != "" {
		t.Fatal(problem)
	}
	if problem := workflowSchemaProblem(schema, M{"ok": false, "error": M{"message": "Synthetic unavailable source"}}); problem != "" {
		t.Fatal("error envelope lost compatibility", problem)
	}
	wrong := workflowClone(response)
	obj(wrong, "issue")["custom_fields"] = M{"Activity type": "Architecture"}
	if workflowSchemaProblem(schema, wrong) == "" || workflowSchemaProblem(schema, M{"ok": true}) == "" {
		t.Fatal("contract accepts the wrong success structure")
	}
}

func syntheticNestedIssue() M {
	return M{"ok": true, "issue": M{"key": "DEMO-42", "description": strings.Repeat("SYNTHETIC_PRIVATE_BODY", 1000), "custom_fields": []M{{"id": "customfield_1", "name": "Activity type", "value": "Architecture"}}}}
}
