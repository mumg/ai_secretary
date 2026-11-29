package server

import "testing"

// A Russian request names a thing in another case than the contract: the
// diagram tool says "схемы", the request said "схему", and the lexical
// selection left it out of the plan. A synonym stays unmatched; the whole
// catalog offered to planning covers that.
func TestToolSearchMatchesInflectedWords(t *testing.T) {
	diagram := M{"id": "drawio:create_drawio", "name": "Создать draw.io", "description": "Создание редактируемой диаграммы или импорт XML."}
	scheme := M{"id": "synthetic.scheme", "name": "Схема процесса", "description": "Построение схем и таблиц."}
	mail := M{"id": "core.mail.send", "name": "Отправить письмо", "description": "Отправка письма по адресу."}
	for query, want := range map[string]M{
		"нарисуй схему":                   scheme,
		"покажи схемы":                    scheme,
		"импортируй XML-файл":             diagram,
		"отправь письма":                  mail,
		"подготовь сравнение":             nil,
		"нарисуй архитектуру и покажи её": nil,
	} {
		var best M
		for _, item := range []M{diagram, scheme, mail} {
			if best == nil && toolLexicalScore(query, item) >= 1 {
				best = item
			}
		}
		got, expected := "", ""
		if best != nil {
			got = str(best, "id")
		}
		if want != nil {
			expected = str(want, "id")
		}
		if got != expected {
			t.Fatalf("%q: matched %q, want %q", query, got, expected)
		}
	}
}
