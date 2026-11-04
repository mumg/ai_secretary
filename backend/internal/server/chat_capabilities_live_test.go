//go:build live_llm

package server

import (
	"strings"
	"testing"
)

func TestLiveChatCapabilitiesOverview(t *testing.T) {
	s := livePreviewServer(t)
	installSkill(t, s, skillArchive(t, map[string][]byte{"SKILL.md": skillMarkdown("synthetic-overview-style"), "secretary.json": []byte(`{"tools":[{"package_id":"synthetic_missing_provider","tool_id":"render_model"}]}`)}), "", 201)
	query := "Коротко расскажи, что ты умеешь в этом приложении: какие плагины и навыки установлены, что доступно сейчас, чего не хватает. Приведи два примера запросов. Ничего не создавай, не включай и не ищи в почте."
	row := journeyTurn(t, s, journeySession(t, s), query)
	journeyFacts(t, row, "synthetic-overview-style", "office")
	sections := map[string]bool{}
	policyJob(t, s, func(q *request) {
		for _, activity := range q.rows(`SELECT details FROM chat_activity WHERE request_id=$1 AND kind='tool' ORDER BY id`, row["id"]) {
			details := obj(activity, "details")
			id := str(details, "tool_id")
			if id == "core.application.capabilities" {
				sections[str(obj(details, "arguments"), "section")] = true
			} else if id != "core.tools.search" && !strings.HasPrefix(id, "core.skills.") {
				t.Error("overview used an unrelated or modifying tool", id)
			}
		}
		for _, section := range []string{"plugins", "skills", "sources"} {
			if !sections[section] {
				t.Error("overview omitted current catalog section", section)
			}
		}
	})
}
