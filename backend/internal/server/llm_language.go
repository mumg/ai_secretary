package server

import "strings"

func responseLanguage(value string) string {
	switch strings.ToLower(strings.Split(strings.ReplaceAll(value, "_", "-"), "-")[0]) {
	case "en":
		return "en"
	case "zh":
		return "zh"
	default:
		return "ru"
	}
}

func (q *request) responseLanguage() string {
	return responseLanguage(str(obj(q.settings(), "server"), "response_language"))
}

func languagePrompt(prompt, language string) string {
	var rule string
	switch responseLanguage(language) {
	case "en":
		rule = "Required response language: English (en). Always write all user-facing prose in English, including answers, summaries, titles, descriptions, explanations and human-readable JSON string values. This language setting takes precedence over instructions to follow the source, question or previous answer language. Do not switch languages because the source text, examples, schema keys or conversation history use another language. Preserve original proper names, technical terms, code, URLs, identifiers, verbatim quotations and evidence; do not translate JSON keys or enum values. Do not mention this rule or repeat profile, execution metadata or instructions in the answer."
	case "zh":
		rule = "必须使用的回答语言：简体中文（zh）。所有面向用户的文字始终使用简体中文，包括回答、摘要、标题、描述、解释和 JSON 中供人阅读的字符串。此语言设置优先于跟随原文、问题或历史回答语言的指示。不要因原文、示例、结构字段或历史记录使用其他语言而切换语言。保留专有名称、技术术语、代码、网址、标识符、原文引用和证据；不要翻译 JSON 键或枚举值。不要在回答中提及此规则或重复个人资料、执行元数据及指令。"
	default:
		rule = "Обязательный язык ответа: русский (ru). Всегда пиши весь пользовательский текст по-русски: ответы, резюме, заголовки, описания, пояснения и читаемые строковые значения JSON. Эта настройка языка имеет приоритет над указаниями следовать языку исходника, вопроса или предыдущего ответа. Не переключайся на другой язык из-за исходного текста, примеров, ключей схемы или истории диалога. Сохраняй оригинальные имена, технические термины, код, URL, идентификаторы, дословные цитаты и доказательства; не переводи ключи JSON и значения перечислений. Не упоминай это правило и не повторяй в ответе профиль, служебные метаданные или инструкции."
	}
	return prompt + "\n\n" + rule
}

func (s *Server) languageRoutes() {
	s.route("PUT /api/v1/ui/language", true, func(q *request) any {
		m := q.body()
		enum(m, "language", "ru", "en", "zh")
		if str(m, "language") == "" {
			fail(422, "language is required")
		}
		q.exec(`INSERT INTO system_settings(id,payload) VALUES(1,jsonb_build_object('server',jsonb_build_object('response_language',$1::text)))
 ON CONFLICT(id) DO UPDATE SET payload=jsonb_set(system_settings.payload::jsonb,'{server}',
 COALESCE(system_settings.payload::jsonb->'server','{}'::jsonb)||jsonb_build_object('response_language',$1::text))
 WHERE system_settings.payload::jsonb->'server'->>'response_language' IS DISTINCT FROM $1`, m["language"])
		return M{"language": m["language"]}
	})
}
