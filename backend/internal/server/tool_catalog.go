package server

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Published tools are also workflow components. There is one contract and one
// durable executor; the catalog never grants permission to an unavailable source.
type pluginTool struct {
	ArtifactIO         *artifactIO           `json:"artifact_io,omitempty"`
	ContextPatchOutput string                `json:"context_patch_output,omitempty"`
	RequiresInspection *pluginToolInspection `json:"requires_inspection,omitempty"`
	PreviewFormat      string                `json:"preview_format,omitempty"`
	PreviewExportTool  string                `json:"preview_export_tool,omitempty"`
	BinaryOutput       bool                  `json:"binary_output,omitempty"`
	ID                 string                `json:"id"`
	Name               string                `json:"name"`
	Description        string                `json:"description"`
	Instructions       string                `json:"instructions"`
	Version            int                   `json:"version"`
	InputSchema        M                     `json:"input_schema"`
	OutputSchema       M                     `json:"output_schema"`
	Examples           []M                   `json:"examples,omitempty"`
	SideEffects        bool                  `json:"side_effects"`
	Idempotent         bool                  `json:"idempotent"`
	// Chat context flag required to run the tool; "none" for an effect that
	// needs no user permission. Absent means the host default.
	RequiresPermission string `json:"requires_permission,omitempty"`
}

func (t *pluginTool) UnmarshalJSON(raw []byte) error {
	type plain pluginTool
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return err
	}
	for _, field := range []string{"side_effects", "idempotent"} {
		if string(fields[field]) != "true" && string(fields[field]) != "false" {
			return fmt.Errorf("tool %s must be explicitly declared", field)
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return decoder.Decode((*plain)(t))
}

func validPluginTools(items []pluginTool, components []workflowPluginComponent, permissions map[string]bool, _ map[string]*zip.File) bool {
	if len(items) > 64 || len(items) > 0 && !permissions[pluginWorkflowExecute] {
		return false
	}
	seen := map[string]bool{}
	for _, c := range components {
		seen[c.ID] = true
	}
	for _, t := range items {
		if !validArtifactIO(t.ArtifactIO, t.InputSchema, t.BinaryOutput, t.PreviewFormat) {
			return false
		}
		if field := t.ContextPatchOutput; field != "" {
			if !pluginMetricName.MatchString(field) || t.SideEffects || !t.Idempotent || t.BinaryOutput || t.PreviewFormat != "" || str(obj(obj(t.OutputSchema, "properties"), field), "type") != "array" || obj(t.InputSchema, "properties")["context_id"] == nil || obj(t.InputSchema, "properties")["context_revision"] == nil {
				return false
			}
		}
		if rule := t.RequiresInspection; rule != nil {
			if !pluginMetricName.MatchString(rule.ToolID) || rule.ToolID == t.ID || len(rule.DataFields) == 0 || len(rule.DataFields) > 32 {
				return false
			}
			var inspector *pluginTool
			for i := range items {
				if items[i].ID == rule.ToolID {
					inspector = &items[i]
				}
			}
			if inspector == nil || inspector.RequiresInspection != nil || inspector.SideEffects || !inspector.Idempotent || inspector.BinaryOutput || inspector.PreviewFormat != "" || str(obj(obj(inspector.OutputSchema, "properties"), "ok"), "type") != "boolean" {
				return false
			}
			seenFields := map[string]bool{}
			for _, field := range rule.DataFields {
				if field == "" || seenFields[field] || obj(t.InputSchema, "properties")[field] == nil || obj(inspector.InputSchema, "properties")[field] == nil {
					return false
				}
				seenFields[field] = true
			}
		}
		if (t.PreviewFormat != "" && (t.PreviewFormat != "slides" && t.PreviewFormat != "pages" || t.BinaryOutput || !t.SideEffects || !t.Idempotent || t.PreviewExportTool != "" && !pluginMetricName.MatchString(t.PreviewExportTool) || t.PreviewFormat == "slides" && t.PreviewExportTool == "")) || (t.PreviewFormat == "" && t.PreviewExportTool != "") {
			return false
		}
		if t.BinaryOutput && (!t.SideEffects || !t.Idempotent) {
			return false
		}
		if t.RequiresPermission != "" && t.RequiresPermission != chatPermissionNone && !chatPermissionKnown(t.RequiresPermission) {
			return false
		}
		if !pluginMetricName.MatchString(t.ID) || seen[t.ID] || clean(t.Name) == "" || len(t.Name) > 500 || clean(t.Instructions) == "" || len(t.Instructions) > 16000 || len(t.Description) > 4000 || t.Version < 1 || t.Version > 1000 || len(workflowJSON(t.Examples)) > 16384 {
			return false
		}
		for _, schema := range []M{t.InputSchema, t.OutputSchema} {
			if str(schema, "type") != "object" {
				return false
			}
			if _, err := workflowCompileSchema(schema); err != nil {
				return false
			}
		}
		for _, ex := range t.Examples {
			if !workflowValidateSchema(t.InputSchema, obj(ex, "arguments")) {
				return false
			}
		}
		seen[t.ID] = true
	}
	return true
}
func pluginToolComponents(manifest M) []M {
	items := workflowRecords(manifest["workflow_components"])
	readers := map[string]M{}
	for _, reader := range workflowRecords(manifest["file_readers"]) {
		readers[str(reader, "tool_id")] = reader
	}
	for _, raw := range workflowRecords(manifest["tools"]) {
		items = append(items, M{"id": raw["id"], "name": raw["name"], "description": raw["description"], "llm_instructions": raw["instructions"], "version": raw["version"], "parameters_schema": raw["input_schema"], "context_schema": M{"type": "object", "required": []string{"tool_result"}, "properties": M{"tool_result": raw["output_schema"]}}, "output_schema": raw["output_schema"], "outputs": []string{"Далее"}, "reads": []string{"context"}, "writes": []string{"context.tool_result"}, "tool": true, "examples": raw["examples"], "side_effects": raw["side_effects"], "idempotent": raw["idempotent"], "binary_output": raw["binary_output"], "preview_format": raw["preview_format"], "preview_export_tool": raw["preview_export_tool"], "file_transport": manifest["file_transport"], "requires_permission": raw["requires_permission"]})
		item := items[len(items)-1]
		if descriptor := obj(raw, "artifact_io"); len(descriptor) > 0 {
			item["artifact_io"] = descriptor
		}
		if field := str(raw, "context_patch_output"); field != "" {
			item["context_patch_output"] = field
			item["llm_instructions"] = str(item, "llm_instructions") + " Автоматические подстройки из объявленного context_patch_output ядро сохраняет в той же рабочей записи с проверкой версии. Используй фактическую context_ref из результата; не применяй те же автоматические правки повторно. Для вызова без context_id сохрани возвращённый нормализованный объект перед следующим действием."
		}
		if inspection := obj(raw, "requires_inspection"); len(inspection) > 0 {
			item["requires_inspection"] = inspection
		}
		if str(raw, "preview_format") != "" {
			// The plugin declares its own metadata schema. The persisted result
			// is the host-owned artifact descriptor, not that raw metadata.
			obj(obj(item, "context_schema"), "properties")["tool_result"] = M{"type": "object", "required": []string{"id", "session_id", "pages"}, "properties": M{"id": M{"type": "string", "format": "uuid"}, "session_id": M{"type": "string", "format": "uuid"}, "pages": M{"type": "array", "minItems": 1, "maxItems": 100}}}
		}
		item["parameters_schema"] = chatContextComponentSchema(item)
		if item["file_transport"] == "binary" && obj(obj(item, "parameters_schema"), "properties")["context_id"] != nil && obj(obj(item, "parameters_schema"), "properties")["context_patch"] != nil {
			item["llm_instructions"] = str(item, "llm_instructions") + " Для точечной правки с немедленным выполнением передай context_id, context_revision и context_patch — массив операций JSON Patch (op/path/value, from для move/copy). Ядро проверит и сохранит новую версию и выполнит этот инструмент без промежуточного обращения к модели. Результат содержит context_ref с фактическими id и revision записи; после context_patch используй именно эту новую revision в следующем вызове. Не вычисляй и не угадывай версию. Не делай отдельный save перед таким вызовом. context_patch изменяет рабочую запись; нужны указания пользователя на правку. Ошибка в изменениях или схеме не изменяет запись."
		}
		if reader := readers[str(raw, "id")]; reader != nil {
			items[len(items)-1]["file_reader"] = reader
		}
	}
	return items
}
func (q *request) toolCatalog() []M {
	return q.buildToolCatalog(false)
}

func (q *request) buildToolCatalog(includeSearch bool) []M {
	items := []M{}
	for _, c := range q.workflowAvailableCatalog() {
		if !boolean(c, "tool") || !includeSearch && c["id"] == chatToolSearchID || strings.HasPrefix(str(c, "id"), "core.chat_context.") {
			continue
		}
		items = append(items, M{"id": c["id"], "name": c["name"], "description": c["description"], "instructions": c["llm_instructions"], "version": c["version"], "input_schema": c["parameters_schema"], "output_schema": c["output_schema"], "examples": c["examples"], "side_effects": boolean(c, "side_effects"), "idempotent": boolean(c, "idempotent"), "source_id": c["source_id"], "source_label": c["source_label"]})
		items[len(items)-1]["output_schema"] = toolCatalogResultSchema(c)
		items[len(items)-1]["requires_permission"] = chatToolPermission(c)
		if descriptor := obj(c, "artifact_io"); len(descriptor) > 0 {
			items[len(items)-1]["artifact_io"] = descriptor
		}
		items[len(items)-1]["inspection_required"] = len(obj(c, "requires_inspection")) > 0
		items[len(items)-1]["supports_context_reference"] = toolAcceptsContextReference(c)
		if field := str(c, "context_patch_output"); field != "" {
			items[len(items)-1]["context_patch_output"] = field
		}
		if inspection := obj(c, "requires_inspection"); len(inspection) > 0 {
			items[len(items)-1]["requires_inspection"] = inspection
		}
		if str(c, "preview_format") != "" {
			items[len(items)-1]["preview_format"] = c["preview_format"]
			items[len(items)-1]["preview_export_tool"] = c["preview_export_tool"]
		}
		if reader := obj(c, "file_reader"); len(reader) > 0 {
			reader = workflowClone(reader)
			reader["tool_id"] = c["id"]
			items[len(items)-1]["file_reader"] = reader
		}
	}
	sort.Slice(items, func(i, j int) bool { return str(items[i], "id") < str(items[j], "id") })
	return items
}

var toolStopWords = stringSet{"для": true, "что": true, "как": true, "это": true, "или": true, "все": true, "мне": true, "мой": true, "моя": true, "надо": true, "нужно": true, "the": true, "and": true, "for": true, "with": true, "from": true, "that": true, "this": true}

// Substring scoring makes short or common words match every contract.
func toolStopWord(word string) bool {
	return len([]rune(word)) < 3 || toolStopWords[word]
}

func toolWords(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func toolLexicalScore(query string, item M) float64 {
	words := toolWords(query)
	phrase := " " + strings.Join(words, " ") + " "
	mentions := func(value string) bool {
		needle := strings.Join(toolWords(value), " ")
		return needle != "" && strings.Contains(phrase, " "+needle+" ")
	}
	id := str(item, "id")
	owner, local, plugin := strings.Cut(id, ":")
	score := 0.0
	if mentions(id) {
		score += 100
	}
	if plugin && mentions(local) {
		score += 80
	}
	if plugin && (mentions(owner) || mentions(str(item, "source_label"))) {
		score += 24
	}
	name := strings.ToLower(id + " " + str(item, "name"))
	nameWords := toolWords(name)
	hay := strings.ToLower(toolSearchText(item))
	hayWords := toolWords(hay)
	seen := stringSet{}
	for _, word := range words {
		if seen[word] || toolStopWord(word) {
			continue
		}
		seen[word] = true
		if strings.Contains(name, word) || toolStemMatch(word, nameWords) {
			score += 4
		} else if strings.Contains(hay, word) || toolStemMatch(word, hayWords) {
			score += 1
		}
	}
	return score
}

// A Russian request names a thing in another case or aspect than the
// contract: "нарисуй схему" against "создание схемы". The word without its
// last letter, five letters at most, counts as the word; a shorter stem meets
// too many others.
func toolStemMatch(word string, words []string) bool {
	letters := []rune(word)
	if len(letters) < 5 {
		return false
	}
	stem := string(letters[:min(5, len(letters)-1)])
	for _, candidate := range words {
		if strings.HasPrefix(candidate, stem) {
			return true
		}
	}
	return false
}

// A search answers with the contracts that match the words of the query,
// most relevant first. Without a limit five are returned and never more than
// twenty-four. A query that matches nothing returns an empty list: the
// whole catalog used to come back for every such query, 216 KB at a time, and
// stayed in the request's observations (864 KB of one request of the installed
// application).
const (
	toolSearchDefaultLimit = 5
	toolSearchMaxLimit     = 24
)

func (q *request) searchTools(query string, limit int) M {
	items := q.toolCatalog()
	// An exact identifier selects one instrument, as the contract promises. A
	// search by exact id used to return the other ninety-three beside it.
	query = strings.TrimSpace(query)
	for _, item := range items {
		if id := str(item, "id"); strings.EqualFold(query, id) || strings.EqualFold(query, toolPublicID(id)) || strings.EqualFold(query, chatToolWireName(id)) {
			return M{"items": []M{item}, "mode": "lexical", "total": len(items), "truncated": false}
		}
	}
	if limit < 1 {
		limit = toolSearchDefaultLimit
	}
	limit = min(limit, toolSearchMaxLimit)
	scores := make([]float64, len(items))
	order := make([]int, len(items))
	for i, item := range items {
		scores[i] = toolLexicalScore(query, item)
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return scores[order[i]] > scores[order[j]] })
	if len(order) == 0 || scores[order[0]] < 1 {
		return M{"items": []M{}, "mode": "lexical", "total": len(items), "truncated": false,
			"instruction": "Подходящих функций не найдено: названия и описания не содержат слов запроса. Названия функций — на русском; назовите действие, объект или формат иначе."}
	}
	matches, found := 0, []M{}
	for _, i := range order {
		if scores[i] < 1 {
			break
		}
		if matches++; matches <= limit {
			found = append(found, items[i])
		}
	}
	return M{"items": found, "mode": "lexical", "total": len(items), "truncated": matches > len(found)}
}

func toolPublicID(id string) string { return strings.TrimPrefix(id, "core.") }

// Keep the executor's component keys stable for saved workflows and runs.
var coreToolComponentIDs = sync.OnceValue(func() map[string]string {
	components := append(workflowBuiltinComponents(), artifactPreviewComponent())
	components = append(components, artifactFallbackComponents()...)
	ids := map[string]string{}
	for _, component := range components {
		id := str(component, "id")
		if name := toolPublicID(id); name != id && boolean(component, "tool") {
			ids[name] = id
		}
	}
	return ids
})

var coreToolReference = regexp.MustCompile(`\bcore\.[a-z0-9_]+(?:\.[a-z0-9_]+)*`)

func publicToolDescription(text string) string {
	return coreToolReference.ReplaceAllStringFunc(text, func(id string) string {
		name := toolPublicID(id)
		if coreToolComponentIDs()[name] == id {
			return name
		}
		return id
	})
}

func publicToolCatalog(items []M) []M {
	for _, item := range items {
		item["id"] = toolPublicID(str(item, "id"))
		for _, field := range []string{"description", "instructions"} {
			if text := str(item, field); text != "" {
				item[field] = publicToolDescription(text)
			}
		}
		if id := str(item, "preview_export_tool"); id != "" {
			item["preview_export_tool"] = toolPublicID(id)
		}
		for _, field := range []string{"file_reader", "requires_inspection"} {
			if details := obj(item, field); str(details, "tool_id") != "" {
				details = copyMap(details)
				details["tool_id"] = toolPublicID(str(details, "tool_id"))
				item[field] = details
			}
		}
	}
	return items
}

func (s *Server) toolCatalogRoutes() {
	s.route("GET /api/v1/tools", true, func(q *request) any { return M{"items": publicToolCatalog(q.toolCatalog())} })
	s.route("GET /api/v1/tools/search", true, func(q *request) any {
		result := q.searchTools(q.r.URL.Query().Get("q"), 8)
		result["items"] = publicToolCatalog(workflowRecords(result["items"]))
		return result
	})
}

func toolModelDescription(item M) string {
	description := strings.TrimSpace(publicToolDescription(str(item, "description")))
	instructions := strings.TrimSpace(publicToolDescription(str(item, "instructions")))
	if description == "" {
		description = strings.TrimSpace(str(item, "name"))
	}
	if instructions == "" || instructions == description {
		return description
	}
	if description == "" {
		return instructions
	}
	return description + "\n" + instructions
}

func toolSearchText(item M) string {
	description := str(item, "name") + ". " + str(item, "description")
	io := obj(item, "artifact_io")
	if len(io) > 0 {
		description += ". " + str(io, "operation") + " " + strings.Join(stringsArray(io["input_media_types"]), " ") + " -> " + str(io, "output_media_type")
	}
	// Workflow instructions can describe other methods (e.g. create then read).
	// Match this method's purpose and supported representations.
	return bounded(description, 2400)
}
