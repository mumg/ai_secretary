package server

import (
	"strings"
	"testing"
)

func TestTermCorrectionPreservesTranscriptStructure(t *testing.T) {
	input := "10:01:00 · Участник А\nОбновить ипи и сап посдм.\n\n10:02:00 · Участник Б\nПроверить ипище и SAP POSDM."
	rules := []terminologyRule{
		{TermID: "ep", VariantID: "ep-ipi", Canonical: "EP", Value: "ипи", Kind: "asr_error", Policy: "AUTO"},
		{TermID: "posdm", VariantID: "posdm-ru", Canonical: "SAP POSDM", Value: "сап посдм", Kind: "pronunciation", Policy: "AUTO"},
	}
	got, replacements, ambiguous := applyTermCorrections(input, rules)
	want := "10:01:00 · Участник А\nОбновить EP и SAP POSDM.\n\n10:02:00 · Участник Б\nПроверить ипище и SAP POSDM."
	if got != want || len(replacements) != 2 || len(ambiguous) != 0 {
		t.Fatalf("got %q, replacements=%v, ambiguous=%v", got, replacements, ambiguous)
	}
	if replacements[0]["term_id"] != "ep" || replacements[1]["term_id"] != "posdm" {
		t.Fatalf("missing term provenance: %v", replacements)
	}
	start := []rune(input)
	if got := string(start[int(num(replacements[0], "start")):int(num(replacements[0], "end"))]); got != "ипи" {
		t.Fatalf("replacement offset is not a Unicode code-point position: %v", replacements[0])
	}
}

func TestTermCorrectionKeepsUncertainAndConflictingText(t *testing.T) {
	rules := []terminologyRule{
		{TermID: "ep", VariantID: "a", Canonical: "EP", Value: "ипи", Policy: "AUTO"},
		{TermID: "other", VariantID: "b", Canonical: "Other", Value: "ипи", Policy: "AUTO"},
		{TermID: "posdm", VariantID: "c", Canonical: "SAP POSDM", Value: "сап посм", Policy: "SUGGEST"},
	}
	input := "Проверить ипи и сап посм."
	got, replacements, ambiguous := applyTermCorrections(input, rules)
	if got != input || len(replacements) != 0 || len(ambiguous) != 2 ||
		ambiguous[0]["reason"] != "conflicting_terms" || ambiguous[1]["reason"] != "confirmation_required" {
		t.Fatalf("unexpected correction: %q, %v, %v", got, replacements, ambiguous)
	}
}

func TestTermCorrectionDoesNotTouchSpeakerLabel(t *testing.T) {
	rule := terminologyRule{TermID: "ep", VariantID: "v", Canonical: "EP", Value: "ипи", Policy: "AUTO"}
	input := "10:01:00 · ипи\nУпомянули ипи"
	got, replacements, _ := applyTermCorrections(input, []terminologyRule{rule})
	if !strings.HasPrefix(got, "10:01:00 · ипи\n") || !strings.HasSuffix(got, "Упомянули EP") || len(replacements) != 1 {
		t.Fatalf("speaker label changed: %q, %v", got, replacements)
	}
}

func TestConfirmedVariantWinsOverGeneratedReadingOfSameTerm(t *testing.T) {
	rules := []terminologyRule{
		{TermID: "ep", VariantID: "generated", Canonical: "EP", Value: "ипи", Kind: "pronunciation", Policy: "SUGGEST"},
		{TermID: "ep", VariantID: "confirmed", Canonical: "EP", Value: "ипи", Kind: "asr_error", Policy: "AUTO"},
	}
	got, replacements, ambiguous := applyTermCorrections("Обновить ипи", rules)
	if got != "Обновить EP" || len(replacements) != 1 || len(ambiguous) != 0 ||
		replacements[0]["variant_id"] != "confirmed" {
		t.Fatalf("confirmed rule lost priority: %q, %v, %v", got, replacements, ambiguous)
	}
}

func TestGeneratedPronunciationOnlySuggestsNearMatch(t *testing.T) {
	ep := pronunciationHypotheses("EP")
	for _, value := range []string{"ипи", "епи", "йепи"} {
		found := false
		for _, candidate := range ep {
			found = found || candidate == value
		}
		if !found {
			t.Fatalf("EP reading %q missing from %v", value, ep)
		}
	}
	readings := pronunciationHypotheses("SAP POSDM")
	found := false
	for _, reading := range readings {
		found = found || reading == "сап посдм"
	}
	if !found {
		t.Fatalf("missing composite pronunciation: %v", readings)
	}
	rules := []terminologyRule{{TermID: "posdm", VariantID: "generated", Canonical: "SAP POSDM",
		Value: "сап посдм", Kind: "pronunciation", Policy: "SUGGEST"}}
	input := "Обсудить сап посм"
	got, replacements, ambiguous := applyTermCorrections(input, rules)
	if got != input || len(replacements) != 0 || len(ambiguous) != 1 || ambiguous[0]["candidate"] != "SAP POSDM" {
		t.Fatalf("incorrect phonetic suggestion: %q, %v, %v", got, replacements, ambiguous)
	}
}
