package server

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
)

//go:embed workflow-skills/edit-workflow/SKILL.md
var workflowEditingSkill string

func workflowPromptGraph(g workflowGraph) workflowGraph {
	return workflowMapTransferGraph(g, func(*workflowNode) {}, 0)
}

func (s *Server) workflowPromptRoutes() {
	s.route("POST /api/v1/admin/workflows/{workflow}/prompt", false, func(q *request) any { return q.workflowPrompt(nil) })
	s.mux.HandleFunc("POST /api/v1/admin/workflows/{workflow}/prompt/stream", func(w http.ResponseWriter, r *http.Request) {
		q := &request{Context: r.Context(), db: s.Pool, w: w, r: r, server: s, status: 200}
		started := false
		send := func(event M) {
			if !started {
				w.Header().Set("Content-Type", "text/event-stream")
				w.Header().Set("Cache-Control", "no-cache")
				w.Header().Set("X-Accel-Buffering", "no")
				started = true
			}
			_, err := fmt.Fprintf(w, "data: %s\n\n", workflowJSON(event))
			check(err)
			check(http.NewResponseController(w).Flush())
		}
		defer func() {
			if v := recover(); v != nil {
				if r.Context().Err() != nil {
					return
				}
				status, detail := 500, "Не удалось получить предложение LLM"
				switch e := v.(type) {
				case apiError:
					status, detail = e.Status, e.Detail
				case *llmFailure:
					status, detail = 502, e.Error()
				case error:
					if errors.Is(e, context.Canceled) {
						return
					}
				}
				if !started {
					writeJSON(w, status, M{"detail": detail})
					return
				}
				data, _ := json.Marshal(M{"type": "error", "status": status, "message": detail})
				fmt.Fprintf(w, "data: %s\n\n", data)
				_ = http.NewResponseController(w).Flush()
			}
		}()
		result := q.workflowPrompt(send)
		send(M{"type": "complete", "proposal": result})
	})
}

// Structured JSON stays internal; the chat receives only provisional human text
// and a final validated proposal, never an executable partial graph.
var workflowSummaryStart = regexp.MustCompile(`^\s*\{\s*"summary"\s*:\s*"`)

func workflowPromptSummary(raw string) string {
	loc := workflowSummaryStart.FindStringIndex(raw)
	if loc == nil {
		return ""
	}
	text := raw[loc[1]:]
	escaped := false
	for i, c := range text {
		if c == '"' && !escaped {
			text = text[:i]
			break
		}
		if c == '\\' {
			escaped = !escaped
		} else {
			escaped = false
		}
	}
	for trim := 0; trim <= 12 && trim <= len(text); trim++ {
		var value string
		if json.Unmarshal([]byte(`"`+text[:len(text)-trim]+`"`), &value) == nil {
			return value
		}
	}
	return ""
}

func (q *request) workflowPrompt(send func(M)) any {
	b := q.body()
	textField(b, "prompt", 1, 8000, true)
	d := q.wfOne(`SELECT * FROM wf_definitions WHERE id=$1`, q.r.PathValue("workflow"))
	workflowRequireEditable(d)
	if num(b, "revision") != num(d, "draft_revision") {
		fail(409, "Процесс изменился. Обновите черновик перед запросом к LLM.")
	}
	before := workflowPromptGraph(workflowActionEditorGraph(workflowDecode(d["draft"])))
	if workflowTransferHasSecrets(workflowMap(before)) {
		fail(422, "Уберите секреты из параметров процесса перед отправкой в LLM; используйте источники.")
	}
	input, confluence := q.workflowPromptInput(b, before)
	return q.workflowGeneratePrompt(d, before, input, confluence, send)
}

func (q *request) workflowPromptInput(b M, before workflowGraph) (M, []M) {
	if workflowTransferHasSecrets(workflowMap(before)) {
		fail(422, "Уберите секреты из параметров процесса; используйте источники")
	}
	history := workflowRecords(b["history"])
	if len(history) > 40 {
		fail(422, "Диалог слишком длинный. Начните новый диалог.")
	}
	for _, message := range history {
		enum(message, "role", "user", "assistant")
		textField(message, "content", 1, 16000, true)
	}
	catalog := []M{}
	confluence := []M{}
	for _, c := range q.workflowAvailableCatalog() {
		catalog = append(catalog, pick(c, "id", "name", "version", "outputs", "parameters_schema", "package_id", "plugin_id", "source_id", "source_label", "hidden", "description", "llm_instructions", "reads", "writes", "context_schema", "side_effects", "idempotent", "simulation_safe"))
		if c["package_id"] == "confluence_resources" && strings.HasSuffix(str(c, "id"), ":publish_page") {
			confluence = append(confluence, pick(c, "plugin_id", "source_id", "source_label"))
		}
	}
	sources := q.rows(`SELECT id,label,source_type,enabled FROM communication_sources WHERE NOT configuration_deleted ORDER BY label,id`)
	defaults := M{}
	if len(confluence) == 1 {
		defaults["confluence_publish_plugin_id"] = confluence[0]["plugin_id"]
	}
	input := M{"history": history, "sources": sources, "source_defaults": defaults, "request": str(b, "prompt"), "graph": workflowMap(before), "components": catalog, "object_types": workflowObjectLabels, "timezone": str(obj(q.settings(), "server"), "timezone")}
	input["object_actions"] = workflowGraphActions(before)
	if b["proposal"] != nil {
		proposal := workflowPromptGraph(workflowActionEditorGraph(workflowDecode(b["proposal"])))
		if workflowTransferHasSecrets(workflowMap(proposal)) {
			fail(422, "Уберите секреты из предложения процесса")
		}
		input["proposed_graph"] = workflowMap(proposal)
	}
	if len(workflowJSON(input)) > 1<<20 {
		fail(422, "Граф и каталог слишком велики для редактирования через LLM")
	}
	return input, confluence
}

func (q *request) workflowGeneratePrompt(d M, before workflowGraph, input M, confluence []M, send func(M)) M {
	stream := AnalysisStream{}
	if send != nil {
		send(M{"type": "status", "message": "Изучаю процесс и доступные источники"})
		stream = AnalysisStream{Live: true, Progress: func(raw string) {
			send(M{"type": "progress", "text": workflowPromptSummary(raw), "received_chars": len([]rune(raw))})
		}}
	}
	for attempt := 0; attempt < 2; attempt++ {
		answer := must(q.analysisValue(AnalysisRequest{Purpose: "workflow_edit", Prompt: workflowEditingSkill, Schema: "WorkflowEditProposal", Input: input, Stream: stream}))
		if str(d, "id") != "" {
			current := q.wfOne(`SELECT draft_revision,deleted_at FROM wf_definitions WHERE id=$1`, d["id"])
			workflowRequireEditable(current)
			if num(current, "draft_revision") != num(d, "draft_revision") {
				fail(409, "Черновик изменился во время запроса к LLM. Повторите запрос для новой версии.")
			}
		}
		result := q.workflowPromptProposal(answer, before, d["draft_revision"], confluence)
		if boolean(result, "ready") || len(stringsArray(result["questions"])) > 0 || len(stringsArray(result["issues"])) == 0 || attempt == 1 {
			return result
		}
		input["proposed_graph"], input["validation_errors"] = result["graph"], result["issues"]
		input["instruction"] = "Исправьте ошибки проверки в proposed_graph, сохранив исходный запрос, условия, этапы и источники. Верните полный исправленный граф. Не утверждайте, что изменения уже применены."
		if len(workflowJSON(input)) > 1<<20 {
			return result
		}
		if send != nil {
			send(M{"type": "status", "message": "Исправляю ошибки связей и параметров графа"})
		}
	}
	panic("unreachable workflow proposal attempt")
}

func workflowPromptNormalize(g workflowGraph, depth int) workflowGraph {
	if depth > 16 {
		fail(422, "Слишком глубокая вложенность процесса")
	}
	// Remove only unused trailing ports. Never move real edges between branches.
	for source, types := range g.Connections {
		for typ, ports := range types {
			for len(ports) > 0 && len(ports[len(ports)-1]) == 0 {
				ports = ports[:len(ports)-1]
			}
			if len(ports) == 0 {
				delete(types, typ)
			} else {
				types[typ] = ports
			}
		}
		if len(types) == 0 {
			delete(g.Connections, source)
		}
	}
	for i := range g.Nodes {
		node := &g.Nodes[i]
		if node.Type == "core.loop" {
			node.Parameters["body"] = workflowMap(workflowPromptNormalize(workflowDecode(node.Parameters["body"]), depth+1))
		}
	}
	return g
}

func (q *request) workflowPromptProposal(answer M, before workflowGraph, revision any, confluence []M) M {
	questions := stringsArray(answer["questions"])
	issues := []string{}
	result := M{"revision": revision, "summary": str(answer, "summary"), "questions": questions, "issues": issues, "ready": false, "graph": nil, "changes": []M{}}
	if answer["graph"] == nil {
		if len(questions) == 0 {
			result["issues"] = []string{"LLM не предложила граф процесса"}
			result["summary"] = "Предложение не содержит графа. Процесс не изменён."
		}
		return result
	}
	if len(workflowJSON(answer["graph"])) > 2<<20 {
		fail(422, "Предложенный граф слишком велик")
	}
	graph := workflowPromptNormalize(workflowPromptGraph(workflowActionEditorGraph(workflowDecode(answer["graph"]))), 0)
	if workflowTransferHasSecrets(workflowMap(graph)) {
		fail(422, "LLM предложила секретные поля; используйте настроенные источники")
	}
	if len(confluence) == 1 {
		graph = workflowMapTransferGraph(graph, func(node *workflowNode) {
			if node.Type == "core.confluence.publish" && str(node.Parameters, "plugin_id") == "" {
				node.Parameters["plugin_id"] = confluence[0]["plugin_id"]
			}
		}, 0)
	}
	if issue := q.workflowMergeValidation(graph); issue != "" {
		issues = append(issues, issue)
	}
	// Validate delegated publication parameters, including nodes in loop bodies.
	if len(issues) == 0 {
		workflowMapTransferGraph(graph, func(node *workflowNode) {
			if node.Type != "core.confluence.publish" {
				return
			}
			parent := str(node.Parameters, "parent_page_id")
			if parent == "" || strings.Trim(parent, "0123456789") != "" || strings.Trim(parent, "0") == "" {
				issues = append(issues, "Укажите числовой ID родительской страницы Confluence")
				return
			}
			target := q.workflowConfluenceTarget(*node)
			params := workflowNodeParameters(*node)
			delete(params, "plugin_id")
			if !workflowValidateSchema(obj(target, "parameters_schema"), params) {
				issues = append(issues, "Проверьте параметры публикации в Confluence")
			}
		}, 0)
	}
	result["graph"], result["issues"] = workflowMap(graph), issues
	result["changes"] = workflowDiff(workflowMap(before), workflowMap(graph))
	result["ready"] = len(questions) == 0 && len(issues) == 0
	if boolean(result, "ready") {
		// Display only after a successful save, never as a model's prediction.
		result["applied_summary"] = workflowAppliedSummary(before, graph)
	}
	if len(issues) > 0 {
		result["summary"] = "Предложение не прошло проверку. Граф процесса не изменён."
	}
	return result
}

func workflowAppliedSummary(before, after workflowGraph) string {
	old, current := map[string]workflowNode{}, map[string]workflowNode{}
	for _, n := range before.Nodes {
		old[n.ID] = n
	}
	for _, n := range after.Nodes {
		current[n.ID] = n
	}
	added, updated, removed := []string{}, []string{}, []string{}
	name := func(n workflowNode) string {
		if n.Name != "" {
			return "«" + n.Name + "»"
		}
		return "«" + n.Type + "»"
	}
	for _, n := range after.Nodes {
		previous, exists := old[n.ID]
		if !exists {
			added = append(added, name(n))
			continue
		}
		if string(workflowJSON(pick(workflowMap(previous), "name", "type", "parameters", "settings"))) != string(workflowJSON(pick(workflowMap(n), "name", "type", "parameters", "settings"))) {
			updated = append(updated, name(n))
		}
	}
	for _, n := range before.Nodes {
		if _, exists := current[n.ID]; !exists {
			removed = append(removed, name(n))
		}
	}
	lines := []string{}
	for _, change := range []struct {
		label string
		names []string
	}{{"Добавлены шаги", added}, {"Обновлены шаги", updated}, {"Удалены шаги", removed}} {
		if len(change.names) > 0 {
			lines = append(lines, change.label+": "+strings.Join(change.names, ", ")+".")
		}
	}
	if string(workflowJSON(before.Connections)) != string(workflowJSON(after.Connections)) {
		lines = append(lines, "Связи между шагами обновлены.")
	}
	if len(lines) == 0 {
		return "Настройки процесса сохранены."
	}
	return strings.Join(lines, "\n")
}
