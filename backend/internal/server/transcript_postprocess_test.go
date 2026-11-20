package server

import (
	"strings"
	"testing"
)

func TestTranscriptPostprocessKeepsOriginalPositionsAndUtterances(t *testing.T) {
	original := "10:01:00 · Участник А\nВыде ляется доступ. Поэтомутам естьли поддержаниеми предметнеес.\n\n10:02:00 · Участница Б\nВ Cloде фaйbл, прожектов и егос."
	want := "10:01:00 · Участник А\nВыделяется доступ. Поэтому там есть ли поддержанием и предметнее с.\n\n10:02:00 · Участница Б\nВ Claude файл, проектов и его с."
	got, edits, suggestions := applyTranscriptCorrections(original, nil)
	if got != want || len(edits) != 9 || len(suggestions) != 0 {
		t.Fatalf("postprocessing changed structure or missed source rules:\n%s\nedits=%v suggestions=%v", got, edits, suggestions)
	}
	runes := []rune(original)
	last := 0
	for _, edit := range edits {
		start, end := int(num(edit, "byte_start")), int(num(edit, "byte_end"))
		if start < last || original[start:end] != str(edit, "original") ||
			string(runes[int(num(edit, "start")):int(num(edit, "end"))]) != str(edit, "original") {
			t.Fatal("edit lost its original source span", edit)
		}
		last = end
	}
	second, edits, _ := applyTranscriptCorrections(got, nil)
	if second != got || len(edits) != 0 {
		t.Fatal("postprocessing is not idempotent", second, edits)
	}
}

func TestTranscriptPostprocessKeepsValidWordsAndSpeakerBoundaries(t *testing.T) {
	for _, body := range []string{
		"то есть, потому что, у тебя, с ним, но я, в конце",
		"Выде. ляется", "Выде\nляется", "Выде\n\nляется",
		"[Cloде] [00:00:01:120] Да.\n[Участник Примеров] [00:00:02:130] Нет.",
		"00:01 · Cloде: Да.", "Cloде 00:01:00:\nНет.",
		"Меркурий и электрон. MCPишки ITшная VPSка UIные. Не надо менять смысл.",
		"https://example.test/Cloде user@Cloде.example путь/Cloде файл.Cloде BI_123 Cloде-2 `Cloде`",
		"`Выде ляется клас тер е`",
	} {
		got, edits, _ := applyTranscriptCorrections(body, nil)
		if got != body || len(edits) != 0 {
			t.Errorf("legitimate text or protected fragment changed: %q -> %q, %v", body, got, edits)
		}
	}
	got, edits, _ := applyTranscriptCorrections("[Cloде] [00:01:00] Исправить Cloде.", nil)
	if got != "[Cloде] [00:01:00] Исправить Claude." || len(edits) != 1 {
		t.Fatal("speaker and speech were not separated", got, edits)
	}
	got, edits, _ = applyTranscriptCorrections("клас тер е", nil)
	if got != "кластере" || len(edits) != 1 {
		t.Fatal("iterative word joining failed", got, edits)
	}
}

func TestTranscriptPostprocessMatchesMixedScriptRules(t *testing.T) {
	for _, tc := range []struct{ input, expected string }{
		{"Cloде", "Claude"}, {"Homбрю", "Homebrew"}, {"фaйbл", "файл"},
		{"AпI-сфера", "API-сфера"}, {"Harnesы", "Harness"}, {"Kаfka", "Kafka"},
	} {
		got, edits, _ := applyTranscriptCorrections(tc.input, nil)
		if got != tc.expected || len(edits) != 1 {
			t.Errorf("mixed script %q: %q, %v", tc.input, got, edits)
		}
	}
	body := "Неизвестное fooмq оставить.\nДсти\nДа\nAPI\n42"
	got, edits, suggestions := applyTranscriptCorrections(body, nil)
	if got != body || len(edits) != 0 {
		t.Fatal("unknown word or short reply was deleted", got, edits)
	}
	seen := map[string]string{}
	for _, suggestion := range suggestions {
		seen[str(suggestion, "original")] = str(suggestion, "reason")
	}
	if seen["fooмq"] != "unresolved_mixed_script" || seen["Дсти"] != "possible_asr_fragment" || seen["Да"] != "" || seen["API"] != "" || seen["42"] != "" {
		t.Fatal("review does not distinguish errors from legitimate short responses", suggestions)
	}
}

func TestTranscriptPostprocessRespectsDictionaryDecisions(t *testing.T) {
	rules := []terminologyRule{
		{TermID: "explicit", VariantID: "auto", Canonical: "VerifiedModel", Value: "Cloде", Policy: "AUTO"},
		{TermID: "blocked", VariantID: "block", Canonical: "BlockedModel", Value: "Homбрю", Policy: "BLOCK"},
		{TermID: "suggested", VariantID: "suggest", Canonical: "FileModel", Value: "фaйbл", Policy: "SUGGEST"},
		{TermID: "canonical", VariantID: "canonical", Canonical: "естьли", Value: "естьли", Policy: "AUTO"},
	}
	got, edits, suggestions := applyTranscriptCorrections("Cloде Homбрю фaйbл естьли и Выде ляется", rules)
	if got != "VerifiedModel Homбрю фaйbл естьли и Выделяется" || len(edits) != 2 || len(suggestions) != 1 {
		t.Fatal("bundled rules overrode dictionary policy", got, edits, suggestions)
	}
	if str(edits[0], "term_id") != "explicit" || str(suggestions[0], "reason") != "confirmation_required" {
		t.Fatal("dictionary provenance lost", edits, suggestions)
	}
}

func TestTranscriptCorrectionNeverCombinesSeparateUtterances(t *testing.T) {
	rules := []terminologyRule{{TermID: "compound", VariantID: "compound", Canonical: "EP", Value: "и пи", Kind: "pronunciation", Policy: "AUTO"}}
	for _, body := range []string{"и\nпи", "[Участник А] [00:00:01] и\n[Участник Б] [00:00:02] пи"} {
		got, edits, suggestions := applyTranscriptCorrections(body, rules)
		if got != body || len(edits) != 0 {
			t.Fatal("speakers were merged", got, edits)
		}
		for _, suggestion := range suggestions {
			if strings.Contains(str(suggestion, "original"), "\n") {
				t.Fatal("suggestion crosses utterances", suggestion)
			}
		}
	}
}
