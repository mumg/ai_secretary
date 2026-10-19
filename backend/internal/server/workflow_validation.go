package server

import "github.com/santhosh-tekuri/jsonschema/v6"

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
