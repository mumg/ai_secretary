package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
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
	items := []M{}
	for _, c := range q.workflowAvailableCatalog() {
		if !boolean(c, "tool") {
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
	hay := strings.ToLower(str(item, "description") + " " + str(item, "instructions"))
	seen := stringSet{}
	for _, word := range words {
		if seen[word] || toolStopWord(word) {
			continue
		}
		seen[word] = true
		if strings.Contains(name, word) {
			score += 4
		} else if strings.Contains(hay, word) {
			score += 1
		}
	}
	return score
}
func toolCosine(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, aa, bb float64
	for i, v := range a {
		x, y := float64(v), float64(b[i])
		dot += x * y
		aa += x * x
		bb += y * y
	}
	if aa == 0 || bb == 0 {
		return 0
	}
	return dot / math.Sqrt(aa*bb)
}
func (q *request) searchTools(query string, limit int) M {
	return q.searchToolsWithin(query, limit, 4*time.Second, 2*time.Second)
}

// Artifact jobs already run in the background and can wait for a real encoder;
// the interactive catalog retains its short response budget.
func (q *request) searchToolsWithin(query string, limit int, budget, embeddingBudget time.Duration) M {
	return q.searchCatalogWithin(query, limit, q.toolCatalog(), budget, embeddingBudget)
}
func (q *request) searchCatalogWithin(query string, limit int, items []M, budget, embeddingBudget time.Duration) M {
	if limit < 1 || limit > 12 {
		limit = 8
	}
	if len(query) > 2000 {
		fail(422, "Tool search query too long")
	}
	scores := make([]float64, len(items))
	exact := false
	for i, item := range items {
		scores[i] = toolLexicalScore(query, item)
		_, local, plugin := strings.Cut(str(item, "id"), ":")
		exact = exact || strings.EqualFold(strings.TrimSpace(query), str(item, "id")) || plugin && strings.EqualFold(strings.TrimSpace(query), local)
	}
	mode := "lexical"
	// Cache only public tool definitions, never queries or contact/calendar data.
	ctx, cancel := context.WithTimeout(withEmbeddingTrace(q.ragContext(), "tool_catalog_search", ""), budget)
	defer cancel()
	if len(items) > 0 && !exact {
		if profile, err := ragCurrentProfile(ctx); err == nil {

			// Interactive discovery uses completed background work. Building tool
			// vectors here spends its short response budget before search starts.
			vectors, missing := q.toolEmbeddingIndex(ctx, profile, items, 0)
			if missing < len(items) {
				if v, e := ragEmbedProfileTimeout(ctx, []string{query}, true, profile, embeddingBudget); e == nil && len(v) == 1 {
					indexed := 0
					for i := range items {
						if len(vectors[i]) > 0 {
							indexed++
							scores[i] += 4 * math.Max(0, toolCosine(v[0], vectors[i]))
						}
					}
					if indexed == len(items) {
						mode = "hybrid"
					} else if indexed > 0 {
						mode = "hybrid_partial"
					}
				}
			}
		}
	}
	order := make([]int, len(items))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(i, j int) bool { return scores[order[i]] > scores[order[j]] })
	found := []M{}
	for _, i := range order {
		if len(found) == limit {
			break
		}
		found = append(found, items[i])
	}
	return M{"items": found, "mode": mode, "total": len(items), "truncated": len(items) > len(found)}
}
func (s *Server) toolCatalogRoutes() {
	s.route("GET /api/v1/tools", true, func(q *request) any { return M{"items": q.toolCatalog()} })
	s.route("GET /api/v1/tools/search", true, func(q *request) any { return q.searchTools(q.r.URL.Query().Get("q"), 8) })
}

// Index individual contracts incrementally. A large plugin catalog must not
// restart an all-or-nothing embedding batch on every interactive search.
// Discovery encodes meaning; the complete schema is checked separately. Long
// JSON schemas drown the purpose in boilerplate and can exceed encoder latency.
func toolEmbeddingText(item M) string {
	description := str(item, "name") + ". " + str(item, "description")
	io := obj(item, "artifact_io")
	if len(io) > 0 {
		description += ". " + str(io, "operation") + " " + strings.Join(stringsArray(io["input_media_types"]), " ") + " -> " + str(io, "output_media_type")
	}
	return bounded(description, 1200) + ". " + bounded(str(item, "instructions"), 1200)
}

func (q *request) toolEmbeddingIndex(ctx context.Context, profile string, items []M, maxNew int) ([][]float32, int) {
	vectors := make([][]float32, len(items))
	keys := make([]string, len(items))
	positions := map[string]int{}
	for i, item := range items {
		keys[i] = "tool-vector:" + hash([]any{"semantic-tool-v2", profile, item})
		positions[keys[i]] = i
	}
	for _, row := range q.wfRows(`SELECT id,view FROM wf_sessions WHERE id=ANY($1::text[])`, keys) {
		i := positions[str(row, "id")]
		_ = json.Unmarshal(workflowJSON(obj(row, "view")["vector"]), &vectors[i])
	}
	missing := 0
	for i, item := range items {
		if len(vectors[i]) > 0 {
			continue
		}
		missing++
		if maxNew <= 0 || ctx.Err() != nil {
			continue
		}
		maxNew--
		text := toolEmbeddingText(item)
		// A real local encoder may need several seconds per contract. Reuse the
		// normal per-input embedding deadline; the caller still bounds the batch.
		batch, err := ragEmbedProfile(withEmbeddingTrace(ctx, "tool_catalog_index", ""), []string{bounded(text, 16000)}, false, profile)
		if err != nil || len(batch) != 1 || len(batch[0]) == 0 {
			continue
		}
		vectors[i] = batch[0]
		missing--
		q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES($1,$2) ON CONFLICT(id) DO UPDATE SET view=excluded.view,updated_at=now()`, keys[i], workflowJSON(M{"vector": batch[0]}))
	}
	return vectors, missing
}
func (s *Server) indexToolCatalog(ctx context.Context) bool {
	worked, err := s.job(ctx, func(q *request) bool {
		if q.processingPaused() {
			return false
		}
		if len(q.wfRows(`SELECT id FROM wf_sessions WHERE id='tool-indexer' AND updated_at>now()-interval '1 minute'`)) > 0 {
			return false
		}
		q.wfExec(`INSERT INTO wf_sessions(id,view) VALUES('tool-indexer','{}') ON CONFLICT(id) DO UPDATE SET updated_at=now()`)
		boundedCtx, cancel := context.WithTimeout(q.ragContext(), 2*time.Minute)
		defer cancel()
		profile, err := ragCurrentProfile(boundedCtx)
		if err != nil {
			return false
		}
		_, missing := q.toolEmbeddingIndex(boundedCtx, profile, q.toolCatalog(), 8)
		if missing > 0 {
			q.wfExec(`UPDATE wf_sessions SET updated_at=clock_timestamp()-interval '55 seconds' WHERE id='tool-indexer'`)
		} else {
			q.wfExec(`UPDATE wf_sessions SET updated_at=clock_timestamp() WHERE id='tool-indexer'`)
		}
		q.wfExec(`DELETE FROM wf_sessions WHERE id LIKE 'tool-vector:%' AND updated_at<now()-interval '30 days'`)
		return missing > 0
	})
	return err == nil && worked
}
