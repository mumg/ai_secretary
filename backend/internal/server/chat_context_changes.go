package server

import (
	"bytes"
	"fmt"
	"sort"
	"strings"
)

// A small factual delta explains what this save already did. It is separate
// from the current value and never leaves a stale full read authoritative.
func chatContextChanges(before, after any) M {
	changes, complete, remaining := []M{}, true, 1024
	asMap := func(v any) (map[string]any, bool) {
		switch x := v.(type) {
		case M:
			return map[string]any(x), true
		case map[string]any:
			return x, true
		}
		return nil, false
	}
	asArray := func(v any) ([]any, bool) {
		switch x := v.(type) {
		case []any:
			return x, true
		case []M:
			out := make([]any, len(x))
			for i := range x {
				out[i] = x[i]
			}
			return out, true
		}
		return nil, false
	}
	add := func(path, operation string, old, next any) {
		entry := M{"path": path, "operation": operation}
		values := M{"before": old, "after": next}
		for key, value := range values {
			if operation == "added" && key == "before" || operation == "removed" && key == "after" {
				continue
			}
			_, object := asMap(value)
			_, array := asArray(value)
			if object || array || len(workflowJSON(value)) > 512 {
				entry[key+"_omitted"] = true
			} else {
				entry[key] = value
			}
		}
		tokens := llmTokenSize(entry)
		if tokens > remaining || len(changes) >= 16 {
			complete = false
			return
		}
		remaining -= tokens
		changes = append(changes, entry)
	}
	escape := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1") }
	var walk func(string, any, any, int)
	walk = func(path string, old, next any, depth int) {
		if !complete {
			return
		}
		if depth < 32 {
			a, am := asMap(old)
			b, bm := asMap(next)
			if am && bm {
				keys, seen := []string{}, map[string]bool{}
				for k := range a {
					keys = append(keys, k)
					seen[k] = true
				}
				for k := range b {
					if !seen[k] {
						keys = append(keys, k)
					}
				}
				sort.Strings(keys)
				for _, key := range keys {
					x, xok := a[key]
					y, yok := b[key]
					child := path + "/" + escape(key)
					if !xok {
						add(child, "added", nil, y)
					} else if !yok {
						add(child, "removed", x, nil)
					} else {
						walk(child, x, y, depth+1)
					}
					if !complete {
						break
					}
				}
				return
			}
			x, ax := asArray(old)
			y, ay := asArray(next)
			if ax && ay {
				for i := 0; i < max(len(x), len(y)); i++ {
					child := fmt.Sprintf("%s/%d", path, i)
					if i >= len(x) {
						add(child, "added", nil, y[i])
					} else if i >= len(y) {
						add(child, "removed", x[i], nil)
					} else {
						walk(child, x[i], y[i], depth+1)
					}
					if !complete {
						break
					}
				}
				return
			}
		}
		if !bytes.Equal(workflowJSON(old), workflowJSON(next)) {
			add(path, "replaced", old, next)
		}
	}
	walk("", before, after, 0)
	return M{"changes": changes, "complete": complete}
}
