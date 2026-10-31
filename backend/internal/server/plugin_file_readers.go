package server

import (
	"regexp"
	"slices"
)

// Metadata only: discovery does not start the plugin or grant file access.
// Binary readers receive bytes from the host in their leased invocation.
type pluginFileReader struct {
	ToolID       string   `json:"tool_id"`
	Extensions   []string `json:"extensions"`
	MIMETypes    []string `json:"mime_types"`
	MaxFileBytes int      `json:"max_file_bytes"`
}

var pluginFileExtension = regexp.MustCompile(`^\.[a-z0-9][a-z0-9._+-]{0,31}$`)
var pluginFileMIME = regexp.MustCompile(`^[a-z0-9][a-z0-9!#$&^_.+-]*/[a-z0-9][a-z0-9!#$&^_.+-]*$`)

func validPluginFileReaders(readers []pluginFileReader, tools []pluginTool, permissions map[string]bool, binary ...bool) bool {
	hostBinary := len(binary) > 0 && binary[0]
	if len(readers) > 64 || len(readers) > 0 && (!permissions[pluginFilesRead] && !hostBinary || !permissions[pluginWorkflowExecute]) {
		return false
	}
	byID := map[string]pluginTool{}
	for _, tool := range tools {
		byID[tool.ID] = tool
	}
	seenTools, seenExtensions := map[string]bool{}, map[string]bool{}
	for _, reader := range readers {
		tool, exists := byID[reader.ToolID]
		if !exists || seenTools[reader.ToolID] || tool.SideEffects || !tool.Idempotent ||
			reader.MaxFileBytes <= 0 || reader.MaxFileBytes > maxPluginFileBytes ||
			len(reader.Extensions) == 0 || len(reader.Extensions) > 16 || len(reader.MIMETypes) == 0 || len(reader.MIMETypes) > 16 {
			return false
		}
		// An automatic reader must be callable with just file_id. Other
		// parameters (pages, sheets, ranges) may be optional in the tool schema.
		if str(obj(obj(tool.InputSchema, "properties"), "file_id"), "type") != "string" ||
			!workflowValidateSchema(tool.InputSchema, M{"file_id": "00000000-0000-4000-8000-000000000001"}) ||
			workflowValidateSchema(tool.InputSchema, M{}) {
			return false
		}
		output := obj(tool.OutputSchema, "properties")
		required := stringsArray(tool.OutputSchema["required"])
		if str(obj(output, "text"), "type") != "string" || str(obj(output, "truncated"), "type") != "boolean" || !slices.Contains(required, "text") || !slices.Contains(required, "truncated") {
			return false
		}
		seenTools[reader.ToolID] = true
		for _, extension := range reader.Extensions {
			if !pluginFileExtension.MatchString(extension) || seenExtensions[extension] {
				return false
			}
			seenExtensions[extension] = true
		}
		seenMIMEs := map[string]bool{}
		for _, mime := range reader.MIMETypes {
			if len(mime) > 255 || !pluginFileMIME.MatchString(mime) || seenMIMEs[mime] {
				return false
			}
			seenMIMEs[mime] = true
		}
	}
	return true
}
