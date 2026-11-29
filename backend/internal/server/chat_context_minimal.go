package server

import (
	"fmt"
	"unicode/utf8"
)

// The optional sections have their own budget and are reduced first. When
// what is left still does not fit the window, the decision is not failed:
// chatMinimalChatContext leaves out what a decision can do without, in the
// order of least value, until the input fits. The request, the plan, the
// identifiers and the outcomes of results stay, and every omitted part has a
// reader. In the installed application a request failed at this point with an
// input of 207 thousand estimated tokens against a limit of 194 thousand.
const (
	chatMinimalHistoryChars   = 240
	chatMinimalSkillTokens    = 2000
	chatMinimalKeptResults    = 4
	chatMinimalActiveToolRows = 8
)

// chatMinimalChatContext reduces the model-visible copy and names what it left
// out in the window record. Only model-visible copies change; full sources and
// results stay durable behind their readers. The window record is part of the
// input, so the names are written as they appear and count in fits.
func chatMinimalChatContext(user, window M, fits func() bool, keepTools bool) {
	omitted, listed := []string{}, false
	leave := func(name string, reduce func()) {
		if fits() {
			return
		}
		before := hash(user)
		reduce()
		if hash(user) != before {
			omitted = append(omitted, name)
			window["minimal_context"] = omitted
			listed = true
		}
	}
	// Catalogs and indexes with a reader of their own.
	leave("available_skills", func() {
		if len(workflowRecords(user["available_skills"])) > 0 {
			user["available_skills"] = []M{}
			user["available_skills_reader"] = M{"tool_id": "core.skills.list", "arguments": M{}}
		}
	})
	leave("application_info", func() { delete(user, "application_info") })
	leave("source_coverage", func() { delete(user, "source_coverage") })
	leave("execution_plan_history", func() {
		history := workflowRecords(user["execution_plan_history"])
		if len(history) == 0 {
			return
		}
		revisions := make([]M, 0, len(history))
		for _, plan := range history {
			revisions = append(revisions, pick(plan, "revision", "cursor"))
		}
		user["execution_plan_history"] = revisions
	})
	for _, key := range []string{"history", "referenced_context", "dialogue"} {
		leave(key, func() {
			rows := workflowRecords(user[key])
			if len(rows) == 0 {
				return
			}
			for i, row := range rows {
				if text := str(row, "content"); utf8.RuneCountInString(text) > chatMinimalHistoryChars {
					rows[i]["content"], rows[i]["content_truncated"] = bounded(text, chatMinimalHistoryChars), true
				}
			}
			user[key] = rows
		})
	}
	// Bodies of results: identifiers and outcomes stay, details are read again
	// by run_id. Preparation reads are newest-first; the newest one is kept.
	leave("observations", func() {
		rows := workflowRecords(user["observations"])
		if len(rows) == 0 {
			return
		}
		for i, row := range rows {
			if i < len(rows)-chatMinimalKeptResults {
				chatMinimalObservation(row)
			}
		}
		user["observations"] = rows
	})
	leave("context_preparation", func() {
		rows := workflowRecords(user["context_preparation"])
		if len(rows) == 0 {
			return
		}
		for i, row := range rows {
			if i == 0 || boolean(row, "context_compacted") {
				continue
			}
			rows[i]["result"] = chatPreparationContextIndex(row)
			rows[i]["context_compacted"] = true
		}
		user["context_preparation"] = rows
	})
	leave("skill_resources", func() {
		rows := workflowRecords(user["skill_resources"])
		if len(rows) == 0 {
			return
		}
		for i, row := range rows {
			result := obj(row, "result")
			if str(row, "status") != "loaded" || result["text_omitted"] != nil {
				continue
			}
			omittedText := M{"path": result["path"], "size_bytes": result["size_bytes"], "offset": row["offset"], "limit": row["limit"],
				"text_omitted": "Текст ресурса не вошёл в контекст этого решения; перечитай его через core.skills.read."}
			rows[i]["result"] = omittedText
		}
		user["skill_resources"] = rows
	})
	leave("active_skills", func() {
		skills := workflowRecords(user["active_skills"])
		if len(skills) == 0 {
			return
		}
		for i, skill := range skills {
			instructions, ok := skill["instructions"].(string)
			if !ok {
				continue
			}
			if excerpt, cut := chatTokenExcerpt(instructions, chatMinimalSkillTokens); cut {
				skills[i]["instructions"] = excerpt
				skills[i]["instructions_omitted"] = "Полные инструкции навыка не вошли в контекст этого решения; прочитай их через core.skills.read."
			}
		}
		user["active_skills"] = skills
	})
	// Contracts the plan and the latest calls do not name are found again by
	// the catalog search.
	leave("tools", func() {
		named := chatPlanToolIDs(user)
		tools, kept, reduced := workflowRecords(user["tools"]), []M{}, false
		for _, tool := range tools {
			id := str(tool, "id")
			if !chatEssentialContextTool(id) && !named[id] && tool["contract"] != "summary" {
				if !keepTools {
					reduced = true
					continue
				}
				tool, reduced = chatToolSummary(tool), true
			}
			kept = append(kept, tool)
		}
		if reduced {
			user["tools"], user["catalog_partial"] = kept, true
		}
	})
	leave("current_previews", func() { delete(user, "current_previews") })
	leave("latest_context_preparation", func() {
		rows := workflowRecords(user["context_preparation"])
		if len(rows) == 0 || boolean(rows[0], "context_compacted") {
			return
		}
		rows[0]["result"] = chatPreparationContextIndex(rows[0])
		rows[0]["context_compacted"] = true
		user["context_preparation"] = rows
	})
	// What is left is needed, but a decision rarely needs a text of many
	// thousand tokens in full: the head and the tail stay, the middle is read.
	for _, size := range []int{4000, 1500, 500} {
		leave(fmt.Sprintf("texts_over_%d_tokens", size), func() { chatCapStrings(user, size) })
	}
	// A small window cannot carry the ledger of every call: all but the two
	// latest results keep their identity and outcome, without the execution
	// details and the instruction repeated by every compacted body.
	leave("observation_details", func() {
		rows := workflowRecords(user["observations"])
		if len(rows) == 0 {
			return
		}
		for i, row := range rows {
			if i >= len(rows)-2 {
				break
			}
			delete(row, "execution")
			delete(row, "timezone")
			delete(row, "name")
			delete(row, "arguments_omitted")
			if result := obj(row, "result"); len(result) > 0 {
				// The row already names the run and the reader.
				delete(result, "instruction")
				delete(result, "run_id")
				delete(result, "stored")
				row["result"] = result
			}
		}
		user["observations"] = rows
	})
	// The plan keeps its order, bindings and run identifiers; the assignments
	// already carried out lose their briefings, and the prose of their results
	// is shortened.
	leave("plan_details", func() {
		for _, key := range []string{"plan", "execution_plan"} {
			plan := obj(user, key)
			if len(plan) == 0 {
				continue
			}
			done := stringSet{}
			completed := workflowRecords(plan["completed"])
			for i, row := range completed {
				done[str(row, "step_id")] = true
				if text := str(row, "result"); utf8.RuneCountInString(text) > 600 {
					completed[i]["result"] = bounded(text, 600)
				}
			}
			if len(completed) > 0 {
				plan["completed"] = completed
			}
			steps := workflowRecords(plan["steps"])
			for i, step := range steps {
				if step["status"] != "COMPLETED" && !done[str(step, "id")] {
					continue
				}
				settled := pick(step, "id", "title", "tool_id", "status")
				if agent := obj(step, "agent"); len(agent) > 0 {
					settled["agent"] = M{"tool_ids": stringsArray(agent["tool_ids"])}
				}
				steps[i] = settled
			}
			if len(steps) > 0 {
				plan["steps"] = steps
			}
			user[key] = plan
		}
	})
	for _, size := range []int{250, 120} {
		leave(fmt.Sprintf("texts_over_%d_tokens", size), func() { chatCapStrings(user, size) })
	}
	leave("history", func() {
		rows := workflowRecords(user["history"])
		if len(rows) == 0 {
			return
		}
		for i, row := range rows {
			if text := str(row, "content"); utf8.RuneCountInString(text) > chatMinimalHistoryChars/2 {
				rows[i]["content"] = bounded(text, chatMinimalHistoryChars/2)
			}
		}
		user["history"] = rows
	})
	// The last resort before a failure: the ledger of calls gives way to the
	// latest ones and a count; the journal keeps every run.
	leave("older_observations", func() {
		rows := workflowRecords(user["observations"])
		if len(rows) <= chatMinimalKeptResults {
			return
		}
		user["observations"] = rows[len(rows)-chatMinimalKeptResults:]
		user["observations_omitted"] = M{"rows": len(rows) - chatMinimalKeptResults, "reader": "core.execution.result",
			"instruction": "Более ранние вызовы этого поручения не вошли в контекст этого решения; их результаты сохранены в журнале и читаются по run_id из плана."}
	})
	if !listed {
		delete(window, "minimal_context")
	}
}

// chatMinimalObservation keeps the identity and the outcome of a result. Its
// body stays durable and is read again by run_id.
func chatMinimalObservation(row M) {
	if result := obj(row, "result"); len(result) > 0 && !boolean(row, "context_compacted") {
		if row["status"] == "AGENT_RESULT" {
			if text, ok := result["result"].(string); ok && utf8.RuneCountInString(text) > 600 {
				result["result"] = bounded(text, 600)
				row["result"] = result
			}
		} else if run := str(row, "run_id"); run != "" {
			control := chatResultControlFacts(result)
			control["run_id"], control["reader"] = run, "core.execution.result"
			control["instruction"] = "Детали результата не вошли в контекст этого решения; прочитай их по run_id через core.execution.result."
			row["result"], row["context_compacted"] = control, true
		}
	}
	if len(obj(row, "arguments")) > 0 {
		delete(row, "arguments")
		row["arguments_omitted"] = true
	}
}

// chatPlanToolIDs names the tools the plan itself declares and those of the
// latest calls: the call of a parent step and the instruments of its agents.
func chatPlanToolIDs(user M) stringSet {
	named := stringSet{}
	var walk func(any)
	// A record built in Go (M) and one made by a JSON copy
	// (map[string]any) are different types to a type switch.
	record := func(item map[string]any) {
		if id := str(item, "tool_id"); id != "" {
			named[id] = true
		}
		for _, id := range stringsArray(item["tool_ids"]) {
			named[id] = true
		}
		for _, value := range item {
			walk(value)
		}
	}
	walk = func(value any) {
		switch typed := value.(type) {
		case M:
			record(typed)
		case map[string]any:
			record(typed)
		case []M:
			for _, item := range typed {
				record(item)
			}
		case []map[string]any:
			for _, item := range typed {
				record(item)
			}
		case []any:
			for _, item := range typed {
				walk(item)
			}
		}
	}
	for _, key := range []string{"plan", "execution_plan", "current_step"} {
		walk(user[key])
	}
	rows := workflowRecords(user["observations"])
	for _, row := range rows[max(0, len(rows)-chatMinimalActiveToolRows):] {
		if id := str(row, "tool_id"); id != "" {
			named[id] = true
		}
	}
	return named
}

// chatCapStrings shortens every string under value to size tokens, keeping its
// head and tail, and reports a change. The request itself is left alone: it is
// cut last and only by the actual excess.
func chatCapStrings(value any, size int) bool {
	changed := false
	shorten := func(key, text string) string {
		if key == "user_request" || key == "query" {
			return text
		}
		excerpt, cut := chatTokenExcerpt(text, size)
		if cut {
			changed = true
		}
		return excerpt
	}
	// A record built in Go (M) and one made by a JSON copy
	// (map[string]any) are different types to a type switch.
	record := func(item map[string]any) {
		for key, value := range item {
			if text, ok := value.(string); ok {
				item[key] = shorten(key, text)
			} else if chatCapStrings(value, size) {
				changed = true
			}
		}
	}
	switch typed := value.(type) {
	case M:
		record(typed)
	case map[string]any:
		record(typed)
	case []M:
		for _, item := range typed {
			record(item)
		}
	case []map[string]any:
		for _, item := range typed {
			record(item)
		}
	case []any:
		for _, item := range typed {
			if chatCapStrings(item, size) {
				changed = true
			}
		}
	}
	return changed
}
