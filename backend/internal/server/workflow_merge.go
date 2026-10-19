package server

import (
	"encoding/json"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

type workflowMergeValue struct {
	value  any
	exists bool
}

type workflowMerger struct {
	choices   M
	conflicts []M
}

func workflowMergeEqual(a, b workflowMergeValue) bool {
	return a.exists == b.exists && (!a.exists || reflect.DeepEqual(a.value, b.value))
}
func workflowMergePath(path, key string) string {
	return path + "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
}
func workflowMergeMap(value workflowMergeValue) (map[string]any, bool) {
	m, ok := value.value.(map[string]any)
	return m, ok && value.exists
}
func workflowMergeKeys(maps ...map[string]any) []string {
	seen := map[string]bool{}
	for _, m := range maps {
		for k := range m {
			seen[k] = true
		}
	}
	keys := []string{}
	for k := range seen {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
func workflowMergeEntry(m map[string]any, key string) workflowMergeValue {
	v, ok := m[key]
	return workflowMergeValue{v, ok}
}

func (m *workflowMerger) conflict(base, local, incoming workflowMergeValue, path, reason string) workflowMergeValue {
	choice := str(m.choices, path)
	m.conflicts = append(m.conflicts, M{"path": path, "reason": reason, "base": base.value, "local": local.value, "incoming": incoming.value, "base_exists": base.exists, "local_exists": local.exists, "incoming_exists": incoming.exists, "resolved": choice == "local" || choice == "incoming"})
	if choice == "incoming" {
		return incoming
	}
	return local
}

func workflowMergeIndexed(values []any, key func(any) string) (map[string]any, bool) {
	result := map[string]any{}
	for _, v := range values {
		id := key(v)
		if id == "" {
			return nil, false
		}
		if _, ok := result[id]; ok {
			return nil, false
		}
		result[id] = v
	}
	return result, true
}

func (m *workflowMerger) merge(base, local, incoming workflowMergeValue, path string) workflowMergeValue {
	if workflowMergeEqual(local, incoming) {
		return local
	}
	if workflowMergeEqual(local, base) {
		return incoming
	}
	if workflowMergeEqual(incoming, base) {
		return local
	}
	// Concurrent additions of the same identity, or deletion versus an edit,
	// are conflicts. In particular, do not synthesize a hybrid of two new nodes.
	if !base.exists || !local.exists || !incoming.exists {
		return m.conflict(base, local, incoming, path, "delete_or_add")
	}
	b, bok := workflowMergeMap(base)
	l, lok := workflowMergeMap(local)
	r, rok := workflowMergeMap(incoming)
	if bok && lok && rok {
		out := map[string]any{}
		for _, key := range workflowMergeKeys(b, l, r) {
			v := m.merge(workflowMergeEntry(b, key), workflowMergeEntry(l, key), workflowMergeEntry(r, key), workflowMergePath(path, key))
			if v.exists {
				out[key] = v.value
			}
		}
		return workflowMergeValue{out, true}
	}
	ba, bo := base.value.([]any)
	la, lo := local.value.([]any)
	ra, ro := incoming.value.([]any)
	if bo && lo && ro {
		key := func(v any) string {
			if obj, ok := v.(map[string]any); ok {
				id, _ := obj["id"].(string)
				return id
			}
			return ""
		}
		keyed := strings.HasSuffix(path, "/nodes") || strings.HasSuffix(path, "/actions")
		if strings.Contains(path, "/connections/") {
			// The outer array represents ordered output ports; inner arrays are sets
			// of directed edges with stable target/input identities.
			if len(ba) > 0 {
				_, keyed = ba[0].(map[string]any)
			} else if len(la) > 0 {
				_, keyed = la[0].(map[string]any)
			} else if len(ra) > 0 {
				_, keyed = ra[0].(map[string]any)
			}
			if keyed {
				key = func(v any) string {
					if edge, ok := v.(map[string]any); ok {
						return string(workflowJSON([]any{edge["node"], edge["type"], edge["index"]}))
					}
					return ""
				}
			}
			if !keyed && len(ba) == len(la) && len(la) == len(ra) {
				out := make([]any, len(ba))
				for i := range ba {
					out[i] = m.merge(workflowMergeValue{ba[i], true}, workflowMergeValue{la[i], true}, workflowMergeValue{ra[i], true}, workflowMergePath(path, strconv.Itoa(i))).value
				}
				return workflowMergeValue{out, true}
			}
		}
		if keyed {
			bm, bvalid := workflowMergeIndexed(ba, key)
			lm, lvalid := workflowMergeIndexed(la, key)
			rm, rvalid := workflowMergeIndexed(ra, key)
			if bvalid && lvalid && rvalid {
				out := []any{}
				seen := map[string]bool{}
				// Package order is deterministic; user-added nodes/actions retain their
				// relative order after it. Node array order does not route execution.
				for _, list := range [][]any{ra, la, ba} {
					for _, entry := range list {
						id := key(entry)
						if seen[id] {
							continue
						}
						seen[id] = true
						v := m.merge(workflowMergeEntry(bm, id), workflowMergeEntry(lm, id), workflowMergeEntry(rm, id), workflowMergePath(path, id))
						if v.exists {
							out = append(out, v.value)
						}
					}
				}
				return workflowMergeValue{out, true}
			}
		}
	}
	return m.conflict(base, local, incoming, path, "both_changed")
}

// Canonical JSON eliminates map aliases and runtime component pins. Component
// snapshots belong to immutable published runs, never to the source baseline.
func workflowMergeGraph(g workflowGraph) M {
	g = workflowActionEditorGraph(workflowDecode(workflowMap(g)))
	for i := range g.Nodes {
		g.Nodes[i].Component = nil
		if g.Nodes[i].Type == "core.loop" {
			g.Nodes[i].Parameters["body"] = workflowMergeGraph(workflowDecode(g.Nodes[i].Parameters["body"]))
		}
	}
	if g.Nodes == nil {
		g.Nodes = []workflowNode{}
	}
	if g.Actions == nil {
		g.Actions = []M{}
	}
	if g.Connections == nil {
		g.Connections = map[string]map[string][][]workflowConnection{}
	}
	return workflowMap(g)
}
func workflowMergeDocument(name, description string, g workflowGraph) M {
	return workflowMap(M{"name": name, "description": description, "graph": workflowMergeGraph(g)})
}
func workflowJSONValue(value any) any {
	var normalized any
	checkJSON := workflowJSON(value)
	check(json.Unmarshal(checkJSON, &normalized))
	return normalized
}
