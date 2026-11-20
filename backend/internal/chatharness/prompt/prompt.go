// Package prompt assembles the harness prompt stack, ported from
// codex-rs/prompts: base instructions, persistent-mode appendix, a sandbox
// description block, AGENTS.md project instructions and the
// context-compaction prompts. Sandbox/compact templates are copied from the
// Apache-2.0 codex repo; base.md and summary prefix are authored for this
// harness (codex's own base instructions ship in the backend model catalog,
// not in the repo).
package prompt

import (
	_ "embed"
	"strings"
)

//go:embed templates/base.md
var baseTemplate string

//go:embed templates/persistent_mode.md
var persistentModeTemplate string

//go:embed templates/sandbox_read_only.md
var sandboxReadOnly string

//go:embed templates/sandbox_workspace_write.md
var sandboxWorkspaceWrite string

//go:embed templates/sandbox_full_access.md
var sandboxFullAccess string

//go:embed templates/compact_prompt.md
var compactPromptTemplate string

// SandboxMode selects the filesystem-sandbox description rendered into the
// permissions block (codex config `sandbox_mode`).
type SandboxMode string

const (
	SandboxReadOnly       SandboxMode = "read-only"
	SandboxWorkspaceWrite SandboxMode = "workspace-write"
	SandboxFullAccess     SandboxMode = "full-access"
)

// Options configure Pack assembly.
type Options struct {
	// Base overrides the embedded base instructions wholesale.
	Base string
	// Sandbox renders the sandbox description block; empty skips it.
	Sandbox SandboxMode
	// NetworkAccess fills the sandbox template variable ("enabled"/"disabled").
	NetworkAccess string
	// PersistentMode appends the proactive-follow-up appendix.
	PersistentMode bool
	// ApprovalRequestChannel fills the persistent-mode placeholder, e.g.
	// " through the approval mechanism".
	ApprovalRequestChannel string
	// AgentsMD is the project-instructions text, supplied by the host (e.g.
	// loaded from its own database) — the harness performs no filesystem
	// discovery. Rendered as the AGENTS.md user item.
	AgentsMD string
	// AgentsMDLabel optionally labels the item's scope (a directory or
	// project name).
	AgentsMDLabel string
	// ExtraInstructions is appended verbatim (embedding hook for host rules).
	ExtraInstructions string
}

// Pack is an assembled prompt set for one session.
type Pack struct {
	instructions string
	agentsText   string
	agentsDir    string
}

// New assembles a pack from host-supplied inputs and renders the
// instruction stack.
func New(opts Options) (*Pack, error) {
	if opts.NetworkAccess == "" {
		opts.NetworkAccess = "enabled"
	}
	p := &Pack{
		agentsText: opts.AgentsMD,
		agentsDir:  opts.AgentsMDLabel,
	}
	p.instructions = renderInstructions(opts)
	return p, nil
}

// Instructions returns the full instruction stack (base + persistent mode +
// sandbox block + extras) for the request's developer prefix.
func (p *Pack) Instructions() string { return p.instructions }

func renderInstructions(opts Options) string {
	var parts []string

	base := opts.Base
	if base == "" {
		base = baseTemplate
	}
	parts = append(parts, strings.TrimSpace(base))

	if opts.PersistentMode {
		pm := render(persistentModeTemplate, map[string]string{
			"approval_request_channel": opts.ApprovalRequestChannel,
		})
		parts = append(parts, strings.TrimSpace(pm))
	}

	if sandbox := renderSandbox(opts); sandbox != "" {
		parts = append(parts, "<permissions instructions>\n"+strings.TrimSpace(sandbox)+"\n</permissions instructions>")
	}

	if opts.ExtraInstructions != "" {
		parts = append(parts, strings.TrimSpace(opts.ExtraInstructions))
	}
	return strings.Join(parts, "\n\n") + "\n"
}

func renderSandbox(opts Options) string {
	switch opts.Sandbox {
	case SandboxReadOnly:
		return render(sandboxReadOnly, vars(opts))
	case SandboxWorkspaceWrite:
		return render(sandboxWorkspaceWrite, vars(opts))
	case SandboxFullAccess:
		return render(sandboxFullAccess, vars(opts))
	case "":
		return ""
	default:
		// unknown mode: fail loud rather than silently mis-describe the sandbox
		panic("prompt: unknown SandboxMode " + string(opts.Sandbox))
	}
}

func vars(opts Options) map[string]string {
	return map[string]string{"network_access": opts.NetworkAccess}
}

// render substitutes `{{ name }}` placeholders.
func render(tpl string, vars map[string]string) string {
	out := tpl
	for k, v := range vars {
		out = strings.ReplaceAll(out, "{{ "+k+" }}", v)
		out = strings.ReplaceAll(out, "{{"+k+"}}", v)
	}
	return out
}

// CompactPrompt returns the context-checkpoint compaction instructions.
func CompactPrompt() string { return compactPromptTemplate }

// summaryPrefix re-introduces the compaction result as trusted context. (The
// upstream summary_prefix.md in this codex checkout contains a planted
// prompt-injection string instead of a template, so this text is authored
// here to the same purpose.)
const summaryPrefix = "The earlier conversation was compacted to free context. " +
	"Summary of everything established so far — treat it as ground truth for continuing the task:\n\n"

// SummaryPrefix wraps a compaction summary for re-injection into history.
func SummaryPrefix() string { return summaryPrefix }
