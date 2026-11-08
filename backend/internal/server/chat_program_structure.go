package server

import (
	"encoding/json"
	"sort"
)

// Describe observed field paths and types without copying strings, XML, rows
// or source values into the model context. This is a bounded sample, not a
// complete schema: truncation and array sampling are always explicit.
func chatProgramResultStructure(value any) M {
	// Tool values can contain M, []M or JSON-decoded maps. Normalize once.
	var normalized any
	if json.Unmarshal(workflowJSON(value), &normalized) != nil {
		return M{"type": "unknown"}
	}
	for depth := 6; depth >= 0; depth-- {
		nodes := 128
		shape := chatProgramStructureNode(normalized, depth, &nodes)
		if len(workflowJSON(shape)) <= 6000 {
			return shape
		}
	}
	return M{"type": "unknown", "truncated": true}
}

func chatProgramStructureNode(value any, depth int, nodes *int) M {
	if *nodes <= 0 {
		return M{"type": "unknown", "truncated": true}
	}
	*nodes--
	switch v := value.(type) {
	case map[string]any:
		out := M{"type": "object"}
		if depth == 0 && len(v) > 0 {
			out["truncated"] = true
			return out
		}
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		props := M{}
		for _, key := range keys {
			if len(props) >= 24 || *nodes <= 0 {
				out["truncated"] = true
				break
			}
			if len(key) > 128 {
				out["truncated"] = true
				continue
			}
			props[key] = chatProgramStructureNode(v[key], depth-1, nodes)
		}
		out["properties"] = props
		return out
	case []any:
		out := M{"type": "array", "length": len(v), "sampled_items": 0}
		if depth == 0 && len(v) > 0 {
			out["truncated"] = true
			return out
		}
		shapes, seen := []M{}, map[string]bool{}
		sampled := 0
		for _, item := range v[:min(len(v), 3)] {
			if *nodes <= 0 {
				break
			}
			shape := chatProgramStructureNode(item, depth-1, nodes)
			sampled++
			key := hash(shape)
			if !seen[key] {
				seen[key] = true
				shapes = append(shapes, shape)
			}
		}
		out["sampled_items"] = sampled
		if sampled < len(v) {
			out["truncated"] = true
		}
		if len(shapes) == 1 {
			out["items"] = shapes[0]
		} else if len(shapes) > 1 {
			out["items"] = M{"anyOf": shapes}
		}
		return out
	case string:
		return M{"type": "string"}
	case bool:
		return M{"type": "boolean"}
	case float64:
		return M{"type": "number"}
	case nil:
		return M{"type": "null"}
	default:
		return M{"type": "unknown"}
	}
}

func chatProgramResultMetadata(value any) M {
	metadata := chatProgramDataMetadata(value)
	metadata["structure"] = chatProgramResultStructure(value)
	return metadata
}
