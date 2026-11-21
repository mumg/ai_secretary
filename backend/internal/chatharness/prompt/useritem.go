package prompt

import (
	"fmt"

	"github.com/mumg/ai_secretary/backend/internal/chatharness/llm"
)

// Markers wrapping the project-instruction user item (codex
// core/src/context/user_instructions.rs type_markers).
const (
	agentsMarker    = "# AGENTS.md instructions"
	agentsCloseMark = "</INSTRUCTIONS>"
	// AgentsMarker prefixes the user item text; the agent package uses it to
	// preserve the item across compaction.
	AgentsMarker = agentsMarker
)

// UserItem builds the project-instructions carrier item — a user-role
// message with codex-style markers around the host-supplied AGENTS.md text
// (Options.AgentsMD). ok is false when no text was supplied.
func (p *Pack) UserItem() (llm.Item, bool) {
	if p.agentsText == "" {
		return llm.Item{}, false
	}
	var dir string
	if p.agentsDir != "" {
		dir = " for " + p.agentsDir
	}
	// Shape mirrors codex UserInstructions::body: markers + <INSTRUCTIONS>.
	text := fmt.Sprintf("%s%s\n\n<INSTRUCTIONS>\n%s\n%s", agentsMarker, dir, p.agentsText, agentsCloseMark)
	return llm.NewUserMessage(text), true
}
