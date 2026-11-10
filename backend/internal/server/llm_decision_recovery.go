package server

import (
	"net/url"
	"strings"
)

const llmStepRepetitionRecoveryPrompt = `Предыдущая генерация решения зациклилась и ничего не выполнила. Верни только JSON решения по той же схеме, начиная сразу с {. Не выводи анализ, код, каталоги ресурсов или объявления переменных с file_id. Используй только нужные file_id из исходных данных.
Сохрани принятый план и выполненные действия из observations. При pipeline_phase=execution продолжай текущий execution_step: выбери минимальный нужный следующий вызов в batch либо подготовительное чтение, если данных не хватает. Сбой генерации сам по себе не требует action=plan и повторного перечисления прежних этапов.
Большой объект разрешено готовить частями в рабочем контексте и нескольких батчах с plan_next_batch. Сохраняй исходные условия и содержимое, не объявляй частичный результат достигнутым. Не повторяй уже выполненные действия.`

// Some custom endpoints are configured under the OpenAI protocol while serving
// a template-based model. The one-off recovery may explicitly stop its default
// thinking. Never send that custom field to official hosted API endpoints.
func llmRecoveryTemplateControl(cfg M) bool {
	if str(cfg, "provider") != "openai" {
		return false
	}
	parsed, err := url.Parse(str(cfg, "base_url"))
	if err != nil || parsed.Hostname() == "" {
		return false
	}
	host := strings.ToLower(parsed.Hostname())
	return host != "api.openai.com" && !strings.HasSuffix(host, ".openai.azure.com") && !strings.HasSuffix(host, ".cognitiveservices.azure.com")
}
