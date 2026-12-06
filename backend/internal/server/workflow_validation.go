package server

import (
	"github.com/santhosh-tekuri/jsonschema/v6"
	"strings"
)

func workflowCompileSchema(definition M) (*jsonschema.Schema, error) {
	c := jsonschema.NewCompiler()
	const uri = "https://improver.invalid/workflow-component.json"
	if err := c.AddResource(uri, map[string]any(workflowClone(definition))); err != nil {
		return nil, err
	}
	return c.Compile(uri)
}
func workflowValidateSchema(definition, value M) bool {
	schema, err := workflowCompileSchema(definition)
	if err != nil {
		return false
	}
	return schema.Validate(map[string]any(workflowClone(value))) == nil
}

func workflowValidateToolParameters(schema, parameters M) bool {
	definition := workflowClone(schema)
	properties := obj(definition, "properties")
	for key, value := range parameters {
		if text, ok := value.(string); ok && strings.HasPrefix(text, "=") {
			if _, known := properties[key]; !known {
				// For a closed union the fields are declared on each branch.
				// Validate the full call against one variant before the runtime
				// resolves the reference and validates its concrete value.
				if schema["type"] == "object" && len(schema) == 2 {
					for _, branch := range workflowRecords(schema["oneOf"]) {
						if workflowValidateToolParameters(branch, parameters) {
							return true
						}
					}
				}
				return false
			}
			properties[key] = M{"type": "string", "pattern": "^=(context|original|source|participants|sender|title)(\\.|$)"}
		}
	}
	return workflowValidateSchema(definition, parameters)
}
