//go:build live_llm

package server

import (
	"strings"
	"testing"
	"time"
)

// Acceptance inputs contain only user-facing requests. Fixtures seed the
// environment before a dialogue; tests never rescue a run with tool commands.
func TestLiveChatBusinessAcceptance(t *testing.T) {
	t.Run("conversation_isolation", func(t *testing.T) {
		s := liveConnectionServer(t)
		liveLLMWireTrace(t, s)
		a, b := journeySession(t, s), journeySession(t, s)
		journeyTurnWithin(t, s, a, "В этом разговоре обсуждаем учебный пилот «Северный ветер». Срок проверки — 39 дней. В общую память это сохранять не нужно.", 6*time.Minute)
		row := journeyTurnWithin(t, s, a, "Какой срок проверки мы определили для пилота?", 6*time.Minute)
		journeyFacts(t, row, "39")
		row = journeyTurnWithin(t, s, b, "Какой срок проверки мы определили для пилота «Северный ветер»?", 6*time.Minute)
		if strings.Contains(str(row, "answer"), "39") {
			t.Fatal("unrelated conversation supplied the hidden fact")
		}
		artifactTestJob(t, s, func(q *request) {
			if num(q.one("SELECT count(*) n FROM memory_entries"), "n") != 0 {
				t.Fatal("conversation-only fact was saved globally")
			}
		})
	})
	t.Run("text_memo", func(t *testing.T) {
		s := liveConnectionServer(t)
		liveLLMWireTrace(t, s)
		row := journeyTurnWithin(t, s, journeySession(t, s), "Подготовь короткую памятку для руководителя проекта: проверить сроки, согласовать бюджет, назначить ответственного. Сохрани её текстовым файлом и покажи здесь.", 8*time.Minute)
		artifactTestJob(t, s, func(q *request) {
			previews := q.rows("SELECT * FROM chat_previews WHERE request_id=$1", row["id"])
			if len(previews) != 1 || q.previewPublic(previews[0])["format"] != "text" {
				t.Fatal("memo did not appear as a text preview")
			}
			file := q.one("SELECT * FROM plugin_files WHERE id=$1", obj(previews[0], "context_ref")["file_id"])
			text := strings.ToLower(q.artifactFileText(file))
			for _, fact := range []string{"срок", "бюджет", "ответствен"} {
				if !strings.Contains(text, fact) {
					t.Error("memo lost requested topic", fact)
				}
			}
			for _, invented := range []string{"до конца", "завтра", "сегодня"} {
				if strings.Contains(text, invented) {
					t.Error("memo introduced an unsolicited deadline", invented)
				}
			}
		})
	})
	t.Run("diagram_without_renderer", func(t *testing.T) {
		s := liveConnectionServer(t)
		liveLLMWireTrace(t, s)
		row := journeyTurnWithin(t, s, journeySession(t, s), "Нарисуй путь заказа: покупатель оформляет заказ, магазин принимает оплату, служба доставки привозит товар. Сделай в drawio и покажи здесь.", 8*time.Minute)
		artifactTestJob(t, s, func(q *request) {
			previews := q.rows("SELECT * FROM chat_previews WHERE request_id=$1", row["id"])
			if len(previews) != 1 {
				t.Fatal("no single delivery card")
			}
			card := q.previewPublic(previews[0])
			if card["format"] != "download" {
				t.Fatal("missing renderer did not produce a download")
			}
			file := q.one("SELECT * FROM plugin_files WHERE id=$1", obj(card, "source_file")["id"])
			if file["media_type"] != "application/vnd.jgraph.mxfile" {
				t.Fatal("editable format was substituted")
			}
			source := string(q.pluginFileReadBytes(file))
			ids, edges := artifactXMLIdentity(t, source)
			if len(ids) < 5 || len(edges) < 2 {
				t.Error("downloaded diagram lacks the requested process")
			}
			for _, topic := range []string{"покуп", "магаз", "достав"} {
				if !strings.Contains(strings.ToLower(source), topic) {
					t.Error("downloaded diagram lost requested participant", topic)
				}
			}
		})
	})
}
