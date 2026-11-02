package server

import (
	"encoding/json"
	"fmt"
	"strings"

	jsonpatch "github.com/evanphx/json-patch/v5"
)

func chatContextPatchSchema() M {
	return M{"type": "array", "minItems": 1, "maxItems": 100, "items": toolObject(M{
		"op":   M{"type": "string", "enum": []string{"add", "remove", "replace", "move", "copy", "test"}},
		"path": M{"type": "string", "maxLength": 200}, "from": M{"type": "string", "maxLength": 200}, "value": M{},
	}, "op", "path")}
}

func chatContextPatchedValue(value M, operations any) M {
	raw := workflowJSON(operations)
	if len(raw) > 32<<20 {
		fail(413, "Изменения рабочего контекста превышают 32 МиБ")
	}
	var rows []M
	if json.Unmarshal(raw, &rows) != nil || len(rows) < 1 || len(rows) > 100 {
		fail(422, "Передайте от 1 до 100 операций JSON Patch")
	}
	validPointer := func(path any) bool {
		text, ok := path.(string)
		if !ok || len([]rune(text)) > 200 || text != "" && !strings.HasPrefix(text, "/") {
			return false
		}
		for i := 0; i < len(text); i++ {
			if text[i] == '~' {
				if i+1 >= len(text) || text[i+1] != '0' && text[i+1] != '1' {
					return false
				}
				i++
			}
		}
		return true
	}
	for index, operation := range rows {
		if !validPointer(operation["path"]) {
			fail(422, fmt.Sprintf("Операция %d: нужен корректный JSON Pointer path", index+1))
		}
		switch operation["op"] {
		case "add", "replace", "test":
			if _, present := operation["value"]; !present {
				fail(422, fmt.Sprintf("Операция %d требует value", index+1))
			}
		case "move", "copy":
			if !validPointer(operation["from"]) {
				fail(422, fmt.Sprintf("Операция %d требует JSON Pointer from", index+1))
			}
		case "remove":
		default:
			fail(422, fmt.Sprintf("Неизвестная операция JSON Patch %d", index+1))
		}
	}
	patch, err := jsonpatch.DecodePatch(raw)
	if err != nil {
		fail(422, "Некорректный JSON Patch: "+bounded(err.Error(), 500))
	}
	options := jsonpatch.NewApplyOptions()
	options.SupportNegativeIndices = false
	options.AccumulatedCopySizeLimit = 32 << 20
	options.EscapeHTML = false
	updated, err := patch.ApplyWithOptions(workflowJSON(value), options)
	if err != nil {
		fail(422, "Изменения рабочего контекста не применены: "+bounded(err.Error(), 500))
	}
	if len(updated) > 32<<20 {
		fail(413, "Рабочая запись превышает 32 МиБ; разделите материал на рабочие объекты")
	}
	var result M
	if json.Unmarshal(updated, &result) != nil || result == nil {
		fail(422, "Корнем рабочей записи должен оставаться JSON-объект")
	}
	return result
}

// Only components explicitly accepting a chat context reference receive the
// host-side extension. The plugin itself sees its ordinary resolved arguments.
func chatContextComponentSchema(component M) M {
	schema := obj(component, "parameters_schema")
	properties := obj(schema, "properties")
	if component["file_transport"] != "binary" || properties["context_id"] == nil || properties["context_revision"] == nil {
		return schema
	}
	schema = workflowClone(schema)
	obj(schema, "properties")["context_patch"] = chatContextPatchSchema()
	return schema
}

type chatContextMutation struct {
	id       string
	revision any
	value    M
}

func (q *request) chatContextCommitMutation(mutation *chatContextMutation, env, step, run M) M {
	local := workflowClone(env)
	status, _ := q.workflowChatContextTool(workflowNode{Type: "core.chat_context.save", Parameters: M{"id": mutation.id, "revision": mutation.revision, "value": mutation.value}}, local, step, run)
	if status != "COMPLETED" {
		fail(409, "Изменение рабочего контекста не подтверждено")
	}
	return obj(obj(local, "context"), "tool_result")
}

func chatToolHasSideEffects(tool, args M) bool {
	return boolean(tool, "side_effects") || args["context_patch"] != nil && str(args, "context_id") != ""
}
