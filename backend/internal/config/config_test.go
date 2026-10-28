package config

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMeetingSignatureImageValidation(t *testing.T) {
	c := Config{PublicURL: "https://localhost", LLMURL: "http://localhost:11434"}
	png, err := base64.StdEncoding.DecodeString("iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVQIHWP4z8DwHwAFgAI/ScL/nwAAAABJRU5ErkJggg==")
	if err != nil {
		t.Fatal(err)
	}
	image := Object{"id": "logo_1", "content_type": "image/png", "data": base64.StdEncoding.EncodeToString(png)}
	p := c.Defaults()
	Section(p, "mail_signature")["images"] = []any{image}
	if err := Validate(p); err != nil {
		t.Fatal(err)
	}
	for _, broken := range []Object{
		{"id": "../logo", "content_type": "image/png", "data": image["data"]},
		{"id": "logo_1", "content_type": "image/svg+xml", "data": image["data"]},
		{"id": "logo_1", "content_type": "image/png", "data": base64.StdEncoding.EncodeToString([]byte("not an image"))},
	} {
		bad := c.Defaults()
		Section(bad, "mail_signature")["images"] = []any{broken}
		if Validate(bad) == nil {
			t.Fatalf("invalid image accepted: %v", broken["id"])
		}
	}
}

func TestLLMParallelRequestLimit(t *testing.T) {
	c := Config{PublicURL: "https://localhost", LLMURL: "http://localhost:11434"}
	settings := c.Defaults()
	llm := Section(settings, "llm")
	if Number(llm, "max_parallel_requests") != 1 {
		t.Fatal("LLM concurrency must default to one")
	}
	for _, value := range []float64{0, 1.5, 17} {
		llm["max_parallel_requests"] = value
		if Validate(settings) == nil {
			t.Fatalf("invalid LLM concurrency %v accepted", value)
		}
	}
	llm["max_parallel_requests"] = float64(4)
	if err := Validate(settings); err != nil {
		t.Fatal(err)
	}
}

func TestLegacyMeetingSignatureMovesToSharedMailSignature(t *testing.T) {
	c := Config{PublicURL: "https://localhost", LLMURL: "http://localhost:11434"}
	legacy := Object{"meeting_results": Object{"signature": "Previously saved", "signature_images": []any{}}}
	p := Merge(c.Defaults(), legacy)
	MigrateMailSignature(p, legacy)
	if Text(Section(p, "mail_signature"), "text") != "Previously saved" {
		t.Fatal("old signature was not preserved")
	}
	if _, remains := Section(p, "meeting_results")["signature"]; remains {
		t.Fatal("old signature was not removed from meeting settings")
	}
	newSignature := Object{"mail_signature": Object{"text": "Shared signature"}}
	Merge(p, newSignature)
	MigrateMailSignature(p, newSignature)
	if Text(Section(p, "mail_signature"), "text") != "Shared signature" {
		t.Fatal("new shared signature was replaced by old data")
	}
}

func TestPythonEncryptedSecretCompatibility(t *testing.T) {
	path := filepath.Join(t.TempDir(), "master")
	if err := os.WriteFile(path, []byte("compatibility-fixture-master-key-32\n"), 0600); err != nil {
		t.Fatal(err)
	}
	c := Config{MasterKeyFile: path}
	fixture := "AAECAwQFBgcICQoLV63yPmC2P-wcdDu3YZgU3wd_eSMWt15NccEhzqe3FlwF3EMG_Q=="
	plain, err := c.Decrypt(fixture)
	if err != nil || plain != "Пароль: +/&🙂" {
		t.Fatal(plain, err)
	}
	first, err := c.Encrypt(plain)
	if err != nil {
		t.Fatal(err)
	}
	second, err := c.Encrypt(plain)
	if err != nil || first == second {
		t.Fatal("nonce reused", err)
	}
	if _, err = c.Decrypt(first[:len(first)-4] + "AAAA"); err == nil {
		t.Fatal("tampered ciphertext accepted")
	}
}
func TestDatabasePasswordURLQuoting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "password")
	os.WriteFile(path, []byte("a@:/? &+"), 0600)
	t.Setenv("DATABASE_URL", "postgresql+asyncpg://improver@localhost/db")
	t.Setenv("DATABASE_PASSWORD_FILE", path)
	t.Setenv("PUBLIC_URL", "http://127.0.0.1:8000")
	t.Setenv("LOCAL_WEB_ONLY", "true")
	t.Setenv("LISTEN_ADDR", "")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != "127.0.0.1:8000" || c.DatabaseURL != "postgresql://improver:a%40%3A%2F%3F%20&+@localhost/db" {
		t.Fatal(c.DatabaseURL, c.Listen)
	}
}

func TestNotificationPolicyValidation(t *testing.T) {
	c := Config{PublicURL: "https://localhost", LLMURL: "http://localhost:11434"}
	for _, mode := range []string{"immediate", "digest", "important"} {
		p := c.Defaults()
		Section(p, "notifications")["mode"] = mode
		if err := Validate(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, patch := range []Object{{"mode": "unknown"}, {"quiet_start": "25:00"}, {"quiet_hours_enabled": "true"}, {"daily_summary": 1}, {"quiet_hours_enabled": true, "quiet_start": "08:00", "quiet_end": "08:00"}} {
		p := c.Defaults()
		Merge(p, Object{"notifications": patch})
		if Validate(p) == nil {
			t.Fatal("invalid policy accepted", patch)
		}
	}
}

func TestLLMPromptCorrectionsValidation(t *testing.T) {
	c := Config{PublicURL: "https://localhost", LLMURL: "http://localhost:11434"}
	p := c.Defaults()
	Section(p, "llm_prompt_corrections")["task_extraction"] = "Не создавай задачу из информационного статуса."
	if err := Validate(p); err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []any{42, strings.Repeat("a", 4001), "test\x00value"} {
		bad := c.Defaults()
		Section(bad, "llm_prompt_corrections")["task_extraction"] = invalid
		if Validate(bad) == nil {
			t.Fatal("invalid prompt correction accepted")
		}
	}
	bad := c.Defaults()
	Section(bad, "llm_prompt_corrections")["unknown"] = "text"
	if Validate(bad) == nil {
		t.Fatal("unknown prompt correction accepted")
	}
}

func TestMeetingAutomationModesAndLegacySettings(t *testing.T) {
	c := Config{PublicURL: "https://localhost", LLMURL: "http://localhost:11434"}
	settings := c.Defaults()
	if Text(Section(settings, "meeting_results"), "automation") != "none" {
		t.Fatal("meeting automation must default to none")
	}
	for _, mode := range []string{"none", "send", "draft"} {
		Section(settings, "meeting_results")["automation"] = mode
		if err := Validate(settings); err != nil {
			t.Fatalf("valid mode %s rejected: %v", mode, err)
		}
	}
	Section(settings, "meeting_results")["automation"] = "unknown"
	if Validate(settings) == nil {
		t.Fatal("invalid meeting automation mode accepted")
	}
	for _, example := range []struct {
		enabled, draft bool
		want           string
	}{
		{false, true, "none"}, {true, true, "draft"}, {true, false, "send"},
	} {
		legacy := Object{"meeting_results": Object{"auto_send": example.enabled}, "mail_delivery": Object{"draft_only": example.draft}}
		merged := Merge(c.Defaults(), legacy)
		MigrateMeetingAutomation(merged, legacy)
		if got := Text(Section(merged, "meeting_results"), "automation"); got != example.want {
			t.Fatalf("legacy automation: got %s, want %s", got, example.want)
		}
		if _, old := Section(merged, "meeting_results")["auto_send"]; old {
			t.Fatal("legacy auto_send remains")
		}
		if _, old := merged["mail_delivery"]; old {
			t.Fatal("legacy mail_delivery remains")
		}
	}
}

func TestOutgoingMailDraftAutomationIsExplicitAndPreserved(t *testing.T) {
	c := Config{PublicURL: "https://localhost", LLMURL: "http://localhost:11434"}
	settings := c.Defaults()
	if Section(settings, "automation")["outgoing_mail_to_drafts"] != false {
		t.Fatal("draft-only policy should require an explicit setting")
	}
	Section(settings, "automation")["outgoing_mail_to_drafts"] = true
	MigrateMeetingAutomation(settings, Object{})
	if Section(settings, "automation")["outgoing_mail_to_drafts"] != true || Validate(settings) != nil {
		t.Fatal("global mail policy was lost during legacy meeting migration")
	}
	Section(settings, "automation")["outgoing_mail_to_drafts"] = "true"
	if Validate(settings) == nil {
		t.Fatal("non-boolean mail policy accepted")
	}
}
