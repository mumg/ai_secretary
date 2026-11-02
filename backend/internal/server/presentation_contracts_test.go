package server

import (
	"os/exec"
	"testing"
)

func runOfficeContract(t *testing.T, pattern string) {
	t.Helper()
	command := exec.CommandContext(t.Context(), "node", "--test", "--test-name-pattern="+pattern, "../../../plugins/microsoft_office/engine.test.mjs", "../../../plugins/microsoft_office/presentation-preview.test.mjs")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Office artifact contract: %v\n%s", err, out)
	}
}
func TestPresentationChartsRespectThemePalette(t *testing.T) { runOfficeContract(t, "chart.*palette") }
func TestPresentationSourceNotesRoundTrip(t *testing.T)      { runOfficeContract(t, "PPTX notes preserve") }
func TestPresentationTextFitsActualFonts(t *testing.T) {
	runOfficeContract(t, "actual bundled font metrics")
}
func TestOfficePresentationLayoutPolicy(t *testing.T) {
	runOfficeContract(t, "font minimum|contain preserves|Office owns source")
}

func TestOfficeExplicitTitleDoesNotDuplicate(t *testing.T) {
	runOfficeContract(t, "explicit matching title")
}

func TestOfficeMeasuredTextFitRecovery(t *testing.T) {
	runOfficeContract(t, "measured fit diagnostic|table fit diagnostic")
}

func TestOfficeFilledTextBlocks(t *testing.T) {
	runOfficeContract(t, "filled text|padding participates|invalid fills|contracts expose filled")
}

func TestOfficePublicInputDiagnostics(t *testing.T) {
	command := exec.CommandContext(t.Context(), "node", "--test", "--test-name-pattern=worker exposes opted-in|actual Office fit error", "../../../plugins/microsoft_office/plugin.test.mjs")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("Provider input diagnostics: %v\n%s", err, out)
	}
}
