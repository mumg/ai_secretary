package server

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	sessionchat "github.com/mumg/ai_secretary/backend/internal/chat"
)

func chatSessionCallRound(observation M) int {
	round, _, _ := strings.Cut(str(observation, "call_id"), "-")
	number, _ := strconv.Atoi(round)
	return number
}

func chatSessionNeedsFinalAnswer(state M, observations []M) bool {
	round, since := int(num(state, "round")), int(num(state, "retry_start_round"))
	progress := make(map[int]bool)
	for _, observation := range observations {
		if number := chatSessionCallRound(observation); number > since {
			progress[number] = progress[number] || chatSessionMadeProgress(observation)
		}
	}
	stalled := 0
	for number := round; number > since; number-- {
		madeProgress, observed := progress[number]
		if madeProgress || !observed {
			break
		}
		stalled++
	}
	return sessionchat.NeedsFinalAnswer(round-since, stalled)
}

// A full render of a draft with a separate export completes the display.
// A selected page can be one of several requested pages.
func chatSessionRenderedDraft(catalog, observations []M, since int) bool {
	latest := map[string]float64{}
	for i := len(observations) - 1; i >= 0; i-- {
		observation := observations[i]
		if chatSessionCallRound(observation) <= since {
			break
		}
		args, result := obj(observation, "arguments"), obj(observation, "result")
		resource, revision := str(args, "resource_id"), num(result, "draft_revision")
		if observation["status"] != "COMPLETED" || resource == "" {
			continue
		}
		latest[resource] = max(latest[resource], revision)
		if revision < latest[resource] ||
			str(result, "preview_id") == "" || len(workflowRecords(result["pages"])) == 0 {
			continue
		}
		tool := chatCatalogTool(catalog, str(observation, "tool_id"))
		required := stringsArray(obj(tool, "input_schema")["required"])
		if len(required) == 0 {
			required = []string{"resource_id"}
		}
		if str(tool, "preview_format") == "pages" && chatPreviewExportTool(tool) != "" && len(args) == len(required) &&
			!slices.ContainsFunc(required, func(name string) bool { return args[name] == nil }) {
			return true
		}
	}
	return false
}

func chatDraftPreviewTool(catalog []M, originTool, exportTool string) string {
	owner, _, ok := strings.Cut(originTool, ":")
	if !ok {
		return ""
	}
	var match string
	for _, tool := range catalog {
		id, export := str(tool, "id"), chatPreviewExportTool(tool)
		if !strings.HasPrefix(id, owner+":") || str(tool, "preview_format") != "pages" || export == "" || exportTool != "" && export != exportTool ||
			!slices.Contains(stringsArray(obj(tool, "input_schema")["required"]), "resource_id") {
			continue
		}
		if match != "" {
			return ""
		}
		match = id
	}
	return match
}

func chatSessionUnshownDraft(catalog, observations []M) M {
	rendered, edited := stringSet{}, stringSet{}
	for i := len(observations) - 1; i >= 0; i-- {
		row := observations[i]
		if row["status"] != "COMPLETED" {
			continue
		}
		result, args := obj(row, "result"), obj(row, "arguments")
		if id := str(args, "resource_id"); id != "" {
			if boolean(result, "inspection_required") {
				edited[id] = true
			}
			if !edited[id] && str(result, "preview_id") != "" && len(workflowRecords(result["pages"])) > 0 {
				rendered[id] = true
			}
		}
		id, toolID := str(result, "resource_id"), str(row, "tool_id")
		if id == "" || str(result, "status") != "draft" {
			continue
		}
		if rendered[id] {
			return nil
		}
		preview := chatDraftPreviewTool(catalog, toolID, "")
		if preview == "" {
			continue
		}
		draft := pick(result, "resource_id", "draft_revision", "status", "slides_count")
		draft["tool_id"], draft["preview_tool_id"] = toolID, preview
		owner, _, _ := strings.Cut(toolID, ":")
		for _, tool := range catalog {
			required := stringsArray(obj(tool, "input_schema")["required"])
			out := obj(obj(tool, "output_schema"), "properties")
			if strings.HasPrefix(str(tool, "id"), owner+":") && str(obj(out, "ok"), "type") == "boolean" &&
				slices.Contains(required, "resource_id") && slices.Contains(required, "slide_number") {
				draft["inspection_tool_id"] = tool["id"]
				break
			}
		}
		inspected := map[int]bool{}
		for _, later := range observations[i+1:] {
			exported := obj(later, "result")
			args := obj(later, "arguments")
			if later["status"] != "COMPLETED" || str(args, "resource_id") != id {
				continue
			}
			if num(exported, "draft_revision") > num(draft, "draft_revision") {
				draft["draft_revision"] = exported["draft_revision"]
				delete(draft, "saved_file")
			}
			if n := int(num(args, "slide_number")); n > 0 {
				if boolean(exported, "inspection_required") {
					delete(inspected, n)
				} else if _, observed := exported["ok"].(bool); observed && str(later, "tool_id") == str(draft, "inspection_tool_id") {
					inspected[n] = true
				}
			}
			if str(exported, "status") == "saved" && str(exported, "resource_id") == id &&
				num(exported, "draft_revision") == num(draft, "draft_revision") {
				draft["saved_file"] = pick(exported, "id", "filename", "download_url", "media_type", "draft_revision")
			}
		}
		draft["inspected"] = len(inspected) > 0 && len(inspected) == int(num(draft, "slides_count"))
		return draft
	}
	return nil
}

func (q *request) chatFinishDraftPreview(original, current, state, draft M, revision string, final bool) (string, bool) {
	if draft == nil {
		return "", false
	}
	if str(state, "draft_preview_retry_revision") != revision {
		if !q.harnessPreviewRequired(original, current, draft) {
			return "", false
		}
		if !final {
			state["draft_preview_retry_revision"] = revision
			return "", true
		}
	}
	missing := q.contactText("Предпросмотр ещё не создан.", "The preview is not ready.", "预览尚未生成。")
	if file := obj(draft, "saved_file"); str(file, "download_url") != "" {
		return fmt.Sprintf("[%s](%s)\n\n%s", str(file, "filename"), str(file, "download_url"), missing), false
	}
	return q.contactText("Черновик сохранён в этом чате. Предпросмотр пока не удалось показать.",
		"The draft is saved in this chat. The preview could not be shown.", "草稿已保存在此聊天中。预览无法显示。"), false
}

func chatDraftArgumentProblem(original, args M, toolID string) string {
	fileID, resourceID := str(args, "file_id"), str(args, "resource_id")
	for _, draft := range workflowRecords(original["tool_resources"]) {
		id := str(draft, "resource_id")
		if id != "" && id == fileID {
			return "Переданный ID относится к черновику. Продолжи инспекцию или показ черновика по resource_id. Для чтения файла возьми file_id из результата экспорта."
		}
		if inspector := str(draft, "inspection_tool_id"); inspector != "" && id == resourceID &&
			toolID == str(draft, "preview_tool_id") && !boolean(draft, "inspected") {
			return "Перед показом проверь каждый слайд текущего черновика через " + inspector +
				". Попытайся устранить замечания и повторно проверь изменённые слайды. После этого покажи текущую версию, даже если остались ошибки."
		}
	}
	return ""
}

func chatSessionMadeProgress(observation M) bool {
	if observation["status"] != "COMPLETED" {
		return false
	}
	result := obj(observation, "result")
	if result["ok"] == false {
		ref := obj(result, "context_ref")
		return num(ref, "previous_revision") > 0 && num(ref, "revision") > num(ref, "previous_revision")
	}
	switch str(observation, "tool_id") {
	case "core.memory.search", "core.chat_context.search", "core.chat_context.list", "core.archive.search", "core.tools.search",
		"core.knowledge.objects", "core.knowledge.list", "core.skills.search":
		return len(workflowRecords(result["items"])) > 0
	default:
		return true
	}
}

func chatSessionAttemptKey(call M) string {
	return hash(pick(call, "tool_id", "arguments"))
}

// An identical proposal is useful only after the underlying data may have
// changed. Results before that point remain in the journal for the model and
// the separate checks against repeated external effects.
func chatLimitSessionAttempts(calls, observations []M, since int) {
	seen := stringSet{}
	for i := len(observations) - 1; i >= 0; i-- {
		observation := observations[i]
		if chatSessionCallRound(observation) <= since || boolean(observation, "refreshes_reads") && chatSessionMadeProgress(observation) {
			break
		}
		switch str(observation, "status") {
		case "COMPLETED", "FAILED", "UNKNOWN":
			key := str(observation, "attempt_key")
			if key == "" {
				key = chatSessionAttemptKey(observation)
			}
			seen[key] = true
		}
	}
	for _, call := range calls {
		if str(call, "tool_id") == "" || str(call, "argument_error") != "" {
			continue
		}
		key := chatSessionAttemptKey(call)
		if seen[key] {
			call["argument_error"] = "Этот вызов уже обработан с теми же параметрами. Используй его сохранённый результат или выбери другое действие."
			continue
		}
		seen[key] = true
		call["attempt_key"] = key
	}
}

func chatSessionMayRefreshReads(tool M) bool {
	if boolean(tool, "side_effects") {
		return true
	}
	switch str(tool, "id") {
	case "core.execution.wait", "core.people.wait", "core.review":
		return true
	}
	return false
}
