package selfdiag

import (
	"reflect"
	"strings"
	"time"
)

// OutputSchema follows the typed projection, including nested closed objects.
// Dynamic metric keys are declared by the host catalog and checked again before
// publication; the numeric wire range is the same as Windows Support.
func OutputSchema() map[string]any {
	schema := projectionSchema(reflect.TypeOf(Reply{}), false)
	props := schema["properties"].(map[string]any)
	props["schema_version"] = map[string]any{"const": 1}
	props["status"] = map[string]any{"enum": []string{"ok", "warning", "failed", "unavailable", "unsupported", "permission_denied", "denied", "invalid_request"}}
	return schema
}
func projectionSchema(t reflect.Type, signed bool) map[string]any {
	if t.Kind() == reflect.Pointer {
		return projectionSchema(t.Elem(), signed)
	}
	if t == reflect.TypeOf(time.Time{}) {
		return map[string]any{"type": "string", "format": "date-time"}
	}
	switch t.Kind() {
	case reflect.Struct:
		properties := map[string]any{}
		required := []string{}
		for i := 0; i < t.NumField(); i++ {
			field := t.Field(i)
			tag := field.Tag.Get("json")
			if tag == "-" || field.PkgPath != "" {
				continue
			}
			name := strings.Split(tag, ",")[0]
			if name == "" {
				name = field.Name
			}
			properties[name] = projectionSchema(field.Type, t == reflect.TypeOf(Delta{}) && name == "change")
			if !strings.Contains(tag, ",omitempty") {
				required = append(required, name)
			}
		}
		return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
	case reflect.Map:
		return map[string]any{"type": "object", "additionalProperties": projectionSchema(t.Elem(), signed)}
	case reflect.Slice:
		return map[string]any{"type": []string{"array", "null"}, "items": projectionSchema(t.Elem(), signed)}
	case reflect.Bool:
		return map[string]any{"type": "boolean"}
	case reflect.String:
		return map[string]any{"type": "string"}
	case reflect.Int, reflect.Int64, reflect.Uint64:
		minimum := int64(0)
		if signed {
			minimum = -(1 << 53)
		}
		return map[string]any{"type": "integer", "minimum": minimum, "maximum": int64(1 << 53)}
	}
	panic("unsupported diagnostic projection type")
}
