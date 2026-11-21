package server

// System purpose metadata lives next to the typed analysis boundary. Plugins
// keep declaring their own purposes in their manifests.
type analysisDefinition struct {
	Label    string
	Workflow string
	Retry    AnalysisRetryKind
}

var builtinAnalysisDefinitions = map[AnalysisPurpose]analysisDefinition{
	"artifact_plan":                     {Label: "План подготовки артефакта"},
	"artifact_generate":                 {Label: "Создание содержимого артефакта"},
	"document_skill_selection":          {Label: "Выбор навыка для документа"},
	"document_knowledge":                {Label: "Знания из документа"},
	"code_review":                       {Label: "Ревью изменений кода"},
	"workflow_edit":                     {Label: "Редактирование процесса по промпту"},
	"chat_conversation":                 {Label: "Разговор с AI"},
	"message_analysis":                  {Label: "Анализ сообщения", Retry: RetryEvent},
	"task_extraction":                   {Label: "Выделение задач", Retry: RetryTaskExtraction},
	"delegation_analysis":               {Label: "Поручения из переписки", Retry: RetryEvent},
	"meeting_delegations":               {Label: "Поручения из встреч", Retry: RetryEvent},
	"meeting_summary_facts":             {Label: "Факты встречи", Retry: RetryEvent, Workflow: "meeting_summary"},
	"meeting_summary":                   {Label: "Резюме встречи", Retry: RetryEvent},
	"conversation_summary":              {Label: "Резюме чата", Retry: RetryThreadTopics},
	"thread_topics":                     {Label: "Темы переписки", Retry: RetryThreadTopics},
	"email_thread_match":                {Label: "Сопоставление писем", Retry: RetryEvent},
	"meeting_topic_match":               {Label: "Сопоставление встречи", Retry: RetryEvent},
	"chat_analytics":                    {Label: "Аналитический запрос к архиву"},
	"chat_intent":                       {Label: "Определение категории запроса чата"},
	"chat_program_plan":                 {Label: "Оценка достижения цели и планирование"},
	"chat_program_step":                 {Label: "Выполнение шага плана чата"},
	"chat_program_final":                {Label: "Итоговая оценка плана чата"},
	"chat_agent_plan":                   {Label: "План отдельного агента"},
	"chat_agent_fix":                    {Label: "Исполнение отдельного агента"},
	"chat_tools":                        {Label: "Выбор и выполнение инструментов"},
	"chat_address_book":                 {Label: "Поиск адресатов в адресной книге"},
	"archive_reference_selection":       {Label: "Выбор источников архива"},
	"context_reference_selection":       {Label: "Отбор контекста чата"},
	"archive_answer":                    {Label: "Ответ по архиву"},
	"knowledge_source_extract":          {Label: "Исследование документа в чате"},
	"task_formalization":                {Label: "Задача из заметки"},
	"due_date_resolution":               {Label: "Определение срока"},
	"diagnostic_redaction":              {Label: "Обезличивание обращения"},
	"external_resource_analysis_result": {Label: "Анализ внешнего документа"},
	"freeform":                          {Label: "Свободный запрос / проверка модели"},
}
