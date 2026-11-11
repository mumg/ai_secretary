package server

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

type pluginInputReference struct {
	path  string
	value any
}

func pluginInputReferences(value any) []pluginInputReference {
	refs := []pluginInputReference{}
	var walk func(any, string)
	walk = func(value any, path string) {
		switch v := value.(type) {
		case M:
			for key, item := range v {
				next := path + "/" + strings.ReplaceAll(strings.ReplaceAll(key, "~", "~0"), "/", "~1")
				if key == "file_id" {
					refs = append(refs, pluginInputReference{next, item})
				}
				walk(item, next)
			}
		case map[string]any:
			walk(M(v), path)
		case []any:
			for i, item := range v {
				walk(item, fmt.Sprintf("%s/%d", path, i))
			}
		case []M:
			for i, item := range v {
				walk(item, fmt.Sprintf("%s/%d", path, i))
			}
		}
	}
	walk(value, "")
	sort.Slice(refs, func(i, j int) bool { return refs[i].path < refs[j].path })
	return refs
}

func pluginInputFilePaths(value any, id string) []string {
	paths := []string{}
	for _, ref := range pluginInputReferences(value) {
		if value, ok := ref.value.(string); ok && value == id {
			paths = append(paths, ref.path)
		}
	}
	return paths
}

func (q *request) pluginInputIDs(step M) []string {
	ids, seen := []string{}, map[string]bool{}
	for _, ref := range pluginInputReferences(obj(obj(step, "operation"), "parameters")) {
		id, ok := ref.value.(string)
		if !ok {
			fail(422, "Invalid input file identifier at "+ref.path+". Передай строковый file_id из метаданных ресурса.")
		}
		if !validUUID(id) {
			fail(422, strings.Replace(q.pluginInputFileProblem(step, id), "Input file is unavailable", "Invalid input file identifier", 1))
		}
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	if len(ids) > 20 {
		fail(413, "Too many file inputs")
	}
	sort.Strings(ids)
	return ids
}

func singleUUIDTypo(left, right string) bool {
	if !validUUID(left) || !validUUID(right) {
		return false
	}
	left, right = strings.ToLower(left), strings.ToLower(right)
	differences := 0
	for i := range left {
		if left[i] != right[i] {
			differences++
		}
	}
	return differences == 1
}

func (q *request) pluginInputFileProblem(step M, id string) string {
	op := obj(step, "operation")
	paths := pluginInputFilePaths(obj(op, "parameters"), id)
	problem := "Input file is unavailable"
	if len(paths) > 0 {
		problem += " at " + strings.Join(paths, ", ")
	}
	problem += " (file_id=" + id + "). Копируй точный file_id из метаданных файла или ресурса; повтор того же вызова не исправит ссылку."
	input := obj(step, "input")
	pins := workflowRecords(obj(input, "context")["_active_skills"])
	if ref := obj(op, "context_ref"); validUUID(str(ref, "id")) && validUUID(str(obj(input, "original"), "id")) {
		session := q.rows(`SELECT session_id FROM chat_requests WHERE id=$1`, obj(input, "original")["id"])
		if len(session) > 0 {
			records := q.rows(`SELECT skill_refs FROM chat_context_items WHERE id=$1 AND session_id=$2`, ref["id"], session[0]["session_id"])
			if len(records) > 0 {
				pins = append(pins, workflowRecords(records[0]["skill_refs"])...)
			}
		}
	}
	candidates := map[string]M{}
	for _, pin := range pins {
		for _, file := range q.rows(`SELECT f.id,f.path,f.skill_id FROM skill_files f JOIN installed_skills s ON s.id=f.skill_id WHERE s.enabled AND s.id=$1 AND s.digest=$2`, pin["id"], pin["digest"]) {
			fileID := str(file, "id")
			prefix := len(id) >= 28 && len(id) < len(fileID) && strings.HasPrefix(strings.ToLower(fileID), strings.ToLower(id))
			resourcePath := id == str(file, "path") || id == path.Base(str(file, "path"))
			if singleUUIDTypo(id, fileID) || prefix || resourcePath {
				candidates[str(file, "id")] = file
			}
		}
	}
	if len(candidates) == 1 {
		for _, file := range candidates {
			problem += " Возможная ошибка ссылки: ресурс текущей методики " + str(file, "skill_id") + " / " + str(file, "path") + " имеет file_id=" + str(file, "id") + ". Исправь ссылку в указанном поле макета; не повторяй вызов с прежним ID."
		}
	}
	return problem
}
