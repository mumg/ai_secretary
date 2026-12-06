package selfdiag

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Parse rejects the whole input before audit or execution. There is deliberately
// no free-text symptom, SQL, command, URL or filesystem argument in this API.
func Parse(raw []byte) (Request, error) {
	var r Request
	if len(raw) > 8192 {
		return r, errors.New("invalid diagnostic arguments")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&r) != nil {
		return r, errors.New("invalid diagnostic arguments")
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return r, errors.New("invalid diagnostic arguments")
	}
	var fields map[string]json.RawMessage
	if json.Unmarshal(raw, &fields) != nil || fields == nil {
		return r, errors.New("invalid diagnostic arguments")
	}
	allowed := map[string][]string{"capabilities": {"cursor"}, "snapshot": {"check_ids"}, "check": {"check_id", "target", "catalog_revision"}, "logs": {"role", "cursor"}, "compare": {"baseline_id", "current_id"}, "poll": {"job_id"}, "cancel": {"job_id"}}
	names, ok := allowed[r.Action]
	if !ok {
		return r, errors.New("invalid diagnostic arguments")
	}
	for name := range fields {
		if name == "action" {
			continue
		}
		found := false
		for _, n := range names {
			if n == name {
				found = true
			}
		}
		if !found || string(fields[name]) == "null" {
			return r, errors.New("invalid diagnostic arguments")
		}
	}
	if r.Target < 0 || r.Target > 1024 || r.CatalogRevision > 1<<53 || len(r.CheckIDs) > 20 || len(r.CheckID) > 64 {
		return r, errors.New("invalid diagnostic arguments")
	}
	if _, ok := fields["check_ids"]; ok && len(r.CheckIDs) == 0 {
		return r, errors.New("invalid diagnostic arguments")
	}
	switch r.Action {
	case "check":
		if (r.CheckID == "plugin_check" || r.CheckID == "llm_probe") && r.Target == 0 {
			return r, errors.New("invalid diagnostic arguments")
		}
		if r.CheckID == "" || r.Target > 0 && r.CatalogRevision == 0 {
			return r, errors.New("invalid diagnostic arguments")
		}
	case "logs":
		if !knownLogRole(r.Role) {
			return r, errors.New("invalid diagnostic arguments")
		}
	case "compare":
		if !isID(r.BaselineID) {
			return r, errors.New("invalid diagnostic arguments")
		}
	case "poll", "cancel":
		if !isID(r.JobID) {
			return r, errors.New("invalid diagnostic arguments")
		}
	}
	for _, s := range []string{r.Cursor, r.CurrentID} {
		if s != "" && !isID(s) {
			return r, errors.New("invalid diagnostic arguments")
		}
	}
	for _, id := range append(append([]string{}, r.CheckIDs...), r.CheckID) {
		if id == "" {
			continue
		}
		if len(id) > 64 || strings.IndexFunc(id, func(c rune) bool { return c != '_' && (c < 'a' || c > 'z') && (c < '0' || c > '9') }) >= 0 {
			return r, errors.New("invalid diagnostic arguments")
		}
	}
	return r, nil
}
func isID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

func knownLogRole(role string) bool {
	switch role {
	case "application", "api", "worker", "database", "parser", "embedding", "setup", "proxy":
		return true
	}
	return false
}
