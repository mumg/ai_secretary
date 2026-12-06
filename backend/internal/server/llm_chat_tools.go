package server

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

var nativeToolName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)
var nativeCallID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,128}$`)
var nativeToolNameCharacter = regexp.MustCompile(`[^A-Za-z0-9_-]`)
var nativeCoreTool = regexp.MustCompile(`^core(?:\.[a-z0-9_]+)+$`)

// Wire names are stable across tool discovery, provider retries and restarts.
// The catalog's canonical names still identify tools in the executor.
func chatToolWireName(id string) string {
	label := nativeToolNameCharacter.ReplaceAllString(toolPublicID(id), "_")
	if nativeCoreTool.MatchString(id) && nativeToolName.MatchString(label) {
		return label
	}
	if len(label) > 47 {
		label = label[:47]
	}
	return label + "_" + hash(id)[:16]
}

func chatToolHistoryName(id, name string) string {
	if strings.HasPrefix(id, "core.") && strings.HasPrefix(name, "core_") {
		return chatToolWireName(id)
	}
	return name
}

type llmChatTools struct {
	openAI bool
	tools  []M
	ids    map[string]string
	calls  map[int]*llmChatCall
}

type llmChatCall struct {
	id, name string
	args     strings.Builder
}

func newLLMChatTools(input M, openAI bool) *llmChatTools {
	wire := &llmChatTools{openAI: openAI, ids: map[string]string{}, calls: map[int]*llmChatCall{}}
	for _, item := range workflowRecords(input["tools"]) {
		id := str(item, "id")
		if id == "" {
			continue
		}
		for _, declaration := range chatToolDeclarations(item) {
			name := declaration.Name
			if wire.ids[name] != "" {
				continue
			}
			parameters := declaration.InputSchema
			if len(parameters) == 0 {
				parameters = M{"type": "object"}
			} else if branches := workflowRecords(parameters["anyOf"]); len(branches) == 1 && len(branches[0]) == 1 && len(stringsArray(branches[0]["required"])) > 0 {
				parameters = chatGrammarObjectVariants(parameters)
			}
			description := declaration.Description
			if rule := obj(item, "requires_inspection"); str(rule, "tool_id") != "" {
				inspectorID := str(rule, "tool_id")
				if name == chatToolWireName(id+":context") && wireToolHasContextVariant(input, inspectorID) {
					inspectorID += ":context"
				}
				description += "\nОбязательная предварительная проверка: " + chatToolWireName(inspectorID) + "."
			}
			if formats := obj(item, "artifact_io"); len(formats) > 0 {
				description += "\nФорматы артефактов: " + string(workflowJSON(pick(formats, "operation", "input_kind", "input_media_types", "output_kind", "output_media_type")))
			}
			wire.ids[name] = id
			wire.tools = append(wire.tools, M{"type": "function", "function": M{
				"name": name, "description": description, "parameters": parameters,
			}})
		}
	}
	return wire
}

func wireToolHasContextVariant(input M, id string) bool {
	item := chatCatalogTool(workflowRecords(input["tools"]), id)
	for _, declaration := range chatToolDeclarations(item) {
		if declaration.Name == chatToolWireName(id+":context") {
			return true
		}
	}
	return false
}

// Move recent call/results out of the context object and into the provider's
// conversation. Older (pre-migration) observations remain readable as context.
func (w *llmChatTools) messages(input M, system string, final bool) ([]M, error) {
	context := copyMap(input)
	delete(context, "tools")
	previous := []M{}
	history := []M{}
	ids := stringSet{}
	var assistant M
	lastRound := ""
	for _, observation := range workflowRecords(input["observations"]) {
		call := obj(observation, "native_call")
		toolID := str(observation, "tool_id")
		id, name := str(call, "id"), chatToolHistoryName(toolID, str(call, "name"))
		if final || strings.HasPrefix(toolID, "core.chat_context.") || !nativeCallID.MatchString(id) || !nativeToolName.MatchString(name) {
			previous = append(previous, observation)
			continue
		}
		if ids[id] {
			id = "call_" + hash(str(observation, "call_id"))[:24]
		}
		ids[id] = true
		arguments := obj(observation, "arguments")
		if arguments == nil {
			arguments = M{}
		}
		function := M{"name": name, "arguments": arguments}
		request := M{"type": "function", "function": function}
		output := pick(observation, "status", "run_id", "result", "error", "errors", "repair_guidance", "artifact", "saved_state", "arguments_omitted", "execution", "timezone", "calendar_dates")
		output["is_error"] = str(observation, "status") != "COMPLETED"
		if observation["tool_id"] == "core.tools.search" {
			result := workflowClone(obj(observation, "result"))
			for _, tool := range workflowRecords(result["items"]) {
				if toolID := str(tool, "id"); toolID != "" {
					tool["function_name"] = chatToolWireName(toolID)
				}
			}
			output["result"] = result
		}
		content, err := llmUserContent(output)
		if err != nil {
			return nil, err
		}
		result := M{"role": "tool", "content": content}
		if w.openAI {
			function["arguments"] = string(workflowJSON(arguments))
			request["id"], result["tool_call_id"] = id, id
		} else {
			result["tool_name"] = name
		}
		round, _, grouped := strings.Cut(str(observation, "call_id"), "-")
		if assistant == nil || lastRound != round || !grouped {
			assistant = M{"role": "assistant", "content": "", "tool_calls": []M{}}
			history = append(history, assistant)
			lastRound = round
		}
		assistant["tool_calls"] = append(workflowRecords(assistant["tool_calls"]), request)
		history = append(history, result)
	}
	context["observations"] = previous
	content, err := llmUserContent(context)
	if err != nil {
		return nil, err
	}
	messages := []M{{"role": "system", "content": system}, {"role": "user", "content": content}}
	return append(messages, history...), nil
}

// OpenAI streams string fragments by call index. Ollama emits argument
// objects, sometimes with its index under the function.
func (w *llmChatTools) add(message M) error {
	for slot, item := range workflowRecords(message["tool_calls"]) {
		function := obj(item, "function")
		index := len(w.calls)
		if w.openAI {
			index = slot
			if _, present := item["index"]; present {
				index = int(num(item, "index"))
			}
		} else if _, present := function["index"]; present {
			index = int(num(function, "index"))
		}
		if index < 0 || index >= chatBatchCallLimit {
			return &llmFailure{message: fmt.Sprintf("Отклонён индекс вызова %d. Ни один вызов этого раунда не запущен. Верни до %d независимых вызовов; остальные запрашивай после получения их результатов.", index, chatBatchCallLimit), terminal: true, invalidNativeChatRound: true}
		}
		call := w.calls[index]
		if call == nil {
			call = &llmChatCall{}
			w.calls[index] = call
		}
		if id := str(item, "id"); id != "" {
			call.id = id
		}
		if name := str(function, "name"); name != "" && name != call.name {
			call.name += name
		}
		switch value := function["arguments"].(type) {
		case string:
			if call.args.Len()+len(value) > chatBatchMaxArgumentBytes {
				return nativeChatArgumentLimit(index)
			}
			call.args.WriteString(value)
		case map[string]any, M:
			raw := workflowJSON(value)
			if len(raw) > chatBatchMaxArgumentBytes {
				return nativeChatArgumentLimit(index)
			}
			call.args.Reset()
			call.args.Write(raw)
		}
	}
	return nil
}

func nativeChatArgumentLimit(index int) error {
	return &llmFailure{message: fmt.Sprintf("Аргументы вызова с индексом %d превышают %d МиБ. Ни один вызов этого раунда не запущен. Сократи аргументы, передавай данные частями или используй ссылку на сохранённую запись, если это предусмотрено контрактом.", index, chatBatchMaxArgumentBytes>>20), terminal: true, invalidNativeChatRound: true}
}

// Some providers expose their tool-call template as plain text. Hold an
// unfinished opening tag while streaming, but allow ordinary text and code.
func nativeChatToolMarkup(text string, partial bool) bool {
	text = strings.TrimSpace(text)
	for _, prefix := range []string{"<tool_call>", "<function="} {
		if strings.HasPrefix(text, prefix) || partial && strings.HasPrefix(prefix, text) {
			return true
		}
	}
	return false
}

func (w *llmChatTools) reply(answer string, references *chatModelReferences) M {
	indexes := make([]int, 0, len(w.calls))
	for index := range w.calls {
		indexes = append(indexes, index)
	}
	sort.Ints(indexes)
	calls := make([]M, 0, len(indexes))
	for _, index := range indexes {
		part := w.calls[index]
		args := M{}
		problem := ""
		if json.Unmarshal([]byte(part.args.String()), &args) != nil || args == nil {
			args = M{}
			problem = "Аргументы инструмента должны быть JSON-объектом"
		} else if resolved, err := references.resolve(args); err != nil {
			problem = err.Error()
		} else {
			args = resolved
		}
		id := w.ids[part.name]
		name := part.name
		if !nativeToolName.MatchString(name) {
			name = "unavailable_tool"
		}
		calls = append(calls, M{"tool_id": id, "arguments": args, "argument_error": problem,
			"native_call": M{"id": part.id, "name": name}})
	}
	return M{"answer": answer, "calls": calls}
}
