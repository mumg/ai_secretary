package server

import (
	"net/url"
	"strings"
)

const llmStepRepetitionRecoveryPrompt = `Предыдущая генерация решения нарушила формат или зациклилась и ничего не выполнила. Верни ровно один JSON-объект решения по той же схеме, начиная сразу с {. Не выводи анализ, код, каталоги ресурсов или объявления переменных с file_id. После закрывающей скобки заверши генерацию; не дописывай другие команды, выдуманные результаты инструментов, проверки или итоговые сообщения. Используй только нужные file_id из исходных данных.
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

// Verification is deliberately separated from planning. A connection-level
// thinking preference must not silently turn a bounded verdict into a new plan.
func chatVerificationSchema(schema string) bool {
	switch schema {
	case "ChatGoalReview", "ChatBatchAchievementReview", "ChatCompletionReview":
		return true
	}
	return false
}

// A decision that can shape a plan: the initial plan or a revision of it.
// An execution batch and a text-only final round cannot.
func llmPlanShapingDecision(call AnalysisRequest) bool {
	if call.scopedAgent || call.chatFinalOnly || !chatStepResponseSchema(call.Schema) {
		return false
	}
	return chatPipelineSchemaPhase(call.Schema, obj(M{"input": call.Input}, "input")) != "execution"
}

// A plan is chosen by reasoning. Measured on the local model: the same request
// planned one agent per slide with reasoning, while without it the plan came
// back as parent steps twenty times in twenty, numbered or not, and an explicit
// prompt rule did not change that. A recovery that had to drop reasoning may
// still answer a skill read or a batch; its plan is generated again with
// reasoning. A model that refused reasoning fields is not asked again.
func llmRegeneratePlanWithReasoning(call AnalysisRequest, answer M, hadReasoning bool, cfg M) bool {
	return hadReasoning && llmPlanShapingDecision(call) && str(answer, "action") == "plan" &&
		!boolean(cfg, "thinking_effective") && int(num(cfg, "reasoning_fields")) == 0
}
