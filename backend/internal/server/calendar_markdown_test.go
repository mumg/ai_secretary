package server

import (
	"strings"
	"testing"
)

func TestCalendarEventMarkdownSurvivesEWS(t *testing.T) {
	for _, send := range []bool{false, true} {
		args := M{
			"subject":          "Обсуждение проекта А",
			"attendees":        []string{"participant@example.test"},
			"start":            "2026-11-05T15:30:00+03:00",
			"end":              "2026-11-05T16:00:00+03:00",
			"send_invitations": send,
			"body": "## Результаты\n\nПервый абзац: A < B & C > D.\n\nВторой абзац.\nПеренос строки.\n\n" +
				"## Повестка\n\n1. **Проверить решение**\n2. Согласовать сроки\n   - Подготовить данные\n\n" +
				"[Материалы](https://example.test/doc?a=1&b=2)\n\n" +
				"| Задача | Статус |\n| --- | --- |\n| Проверка | Готово |\n\n" +
				"<script>alert(1)</script>\n\n[Опасная ссылка](javascript:alert(1))",
		}
		wire := calendarCreateXML(args)
		node := must(parseXML([]byte(wire)))
		body := node.First("Body")
		if body.Attr["BodyType"] != "HTML" || len(body.Children) != 0 {
			t.Fatal("EWS must receive HTML as XML-escaped body text")
		}
		for _, want := range []string{
			"<h2>Результаты</h2>", "<p>Первый абзац: A &lt; B &amp; C &gt; D.</p>",
			"<p>Второй абзац.", "<br>", "<h2>Повестка</h2>", "<ol>",
			"<strong>Проверить решение</strong>", "<ul>", "Подготовить данные</li>",
			`<a href="https://example.test/doc?a=1&amp;b=2">Материалы</a>`, "<table>",
		} {
			if !strings.Contains(body.Text, want) {
				t.Errorf("calendar body lost Markdown structure %q", want)
			}
		}
		if strings.Contains(body.Text, "<script>") || strings.Contains(body.Text, `href="javascript:`) {
			t.Fatal("unsafe source markup reached calendar body")
		}
		if node.First("Start").Text != "2026-11-05T12:30:00Z" || node.First("EmailAddress").Text != "participant@example.test" {
			t.Fatal("rendering changed calendar time or recipient")
		}
		wantMode := "SendToNone"
		if send {
			wantMode = "SendToAllAndSaveCopy"
		}
		if node.First("CreateItem").Attr["SendMeetingInvitations"] != wantMode {
			t.Fatal("rendering changed invitation delivery mode")
		}
	}
}

func TestCalendarEventPlainAndEmptyBodyRemainReadable(t *testing.T) {
	for _, input := range []string{"", "Первый абзац.\n\nВторой абзац.", "Строка 1\nСтрока 2"} {
		wire := calendarCreateXML(M{"start": "2026-11-05T10:00:00Z", "end": "2026-11-05T10:30:00Z", "body": input})
		body := must(parseXML([]byte(wire))).First("Body")
		if body.Attr["BodyType"] != "HTML" || !strings.Contains(body.Text, "<html><body>") {
			t.Fatal("plain or empty description produced invalid calendar HTML")
		}
		if input != "" {
			for _, line := range strings.Split(input, "\n") {
				if line != "" && !strings.Contains(body.Text, line) {
					t.Fatal("plain description lost a line")
				}
			}
		}
	}
}
