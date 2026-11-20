package server

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

type workflowNode struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Type        string    `json:"type"`
	TypeVersion int       `json:"typeVersion"`
	Position    []float64 `json:"position"`
	Parameters  M         `json:"parameters"`
	Component   M         `json:"component_snapshot,omitempty"`
	Settings    M         `json:"settings,omitempty"`
}
type workflowConnection struct {
	Node  string `json:"node"`
	Type  string `json:"type"`
	Index int    `json:"index"`
}
type workflowGraph struct {
	Nodes       []workflowNode                               `json:"nodes"`
	Connections map[string]map[string][][]workflowConnection `json:"connections"`
	Actions     []M                                          `json:"actions"`
}

func workflowDecode(v any) workflowGraph {
	var g workflowGraph
	if json.Unmarshal(must(json.Marshal(v)), &g) != nil {
		fail(422, "Invalid workflow graph")
	}
	ids := coreToolComponentIDs()
	for i := range g.Nodes {
		node := &g.Nodes[i]
		if id := ids[node.Type]; id != "" {
			node.Type = id
		}
	}
	return g
}
func workflowMap(v any) M { var m M; check(json.Unmarshal(must(json.Marshal(v)), &m)); return m }
func workflowClone(v M) M { return workflowMap(v) }
func workflowRecords(v any) []M {
	var result []M
	check(json.Unmarshal(must(json.Marshal(v)), &result))
	return result
}
func workflowJSON(v any) []byte { return must(json.Marshal(v)) }
func (g workflowGraph) node(id string) (workflowNode, bool) {
	for _, n := range g.Nodes {
		if n.ID == id {
			return n, true
		}
	}
	return workflowNode{}, false
}
func (g workflowGraph) ports(id string) [][]workflowConnection { return g.Connections[id]["main"] }
func (g workflowGraph) incoming(id string) []string {
	out := []string{}
	for _, n := range g.Nodes {
		for _, port := range g.ports(n.ID) {
			for _, c := range port {
				if c.Node == id {
					out = append(out, n.ID)
				}
			}
		}
	}
	return out
}
func workflowComponent(id, label string, outputs ...string) M {
	if id == "core.finish" {
		outputs = []string{}
	} else if len(outputs) == 0 {
		outputs = []string{"Далее"}
	}
	properties := M{}
	text := func(title string) M { return M{"type": "string", "title": title} }
	switch id {
	case "core.trigger":
		types := []string{}
		for kind := range workflowObjectLabels {
			types = append(types, kind)
		}
		sort.Strings(types)
		properties = M{"object_type": M{"type": "string", "title": "Тип объекта", "enum": types, "enumNames": workflowObjectLabels}, "source_ids": M{"type": "array", "title": "Источники (пусто — все)", "items": M{"type": "string"}}, "action": workflowActionSchema(), "object_types": M{"type": "array", "items": M{"type": "string"}}}
	case "core.optional":
		properties = M{"package_id": text("ID пакета плагина"), "capability_id": text("ID возможности (если есть)"), "component_id": text("ID компонента внутри пакета"), "component_version": M{"type": "integer", "title": "Версия компонента", "minimum": 1}, "config": M{"type": "object", "title": "Параметры вызываемого компонента"}}
	case "core.javascript":
		properties = M{"code": M{"type": "string", "title": "JavaScript: context и envelope; return context (необязательно)", "format": "textarea", "minLength": 1, "maxLength": 65536}, "timeout_ms": M{"type": "integer", "title": "Время выполнения, мс (по умолчанию 500)", "minimum": 10, "maximum": 2000}}
	case "core.send_mail":
		properties = M{"draft_only": M{"type": []string{"boolean", "string"}, "title": "Сохранить как черновик"}, "append_signature": M{"type": []string{"boolean", "string"}, "title": "Добавить общую подпись (по умолчанию да)"}, "inline_images": M{"type": []string{"array", "string"}, "title": "Встроенные изображения", "items": M{"type": "object"}}, "source_id": text("ID источника Exchange (пусто — единственный источник)"), "to": text("Кому (адреса или =context.to)"), "cc": text("Копия (адреса или =context.cc)"), "bcc": text("Скрытая копия (адреса или =context.bcc)"), "subject": text("Тема (по умолчанию title)"), "body": M{"type": "string", "title": "Текст Markdown (по умолчанию context.body)", "format": "textarea"}}
	case "core.confluence.publish":
		properties = M{"plugin_id": text("Источник Confluence"), "parent_page_id": text("ID родительской страницы"), "operation": M{"type": "string", "title": "Операция", "enum": []string{"upsert", "create", "update"}}, "page_id": text("ID обновляемой страницы (необязательно)"), "expected_version": M{"type": "integer", "minimum": 1, "title": "Ожидаемая версия страницы"}, "allow_updates": M{"type": "boolean", "title": "Разрешить обновление существующих страниц"}}
	case "core.review":
		properties = M{"title": text("Заголовок запроса"), "description": text("Описание запроса"), "source_url": text("Ссылка на первоисточник (необязательно, URL или =original.source_url)")}
	case "core.set":
		properties = M{"values": M{"type": "object", "title": "Изменяемые поля и значения"}}
	case "core.condition":
		properties = M{"path": text("Путь поля"), "operator": M{"type": "string", "title": "Оператор", "enum": []string{"equals", "not_equals", "contains", "exists", "greater"}}, "value": M{"title": "Значение (JSON)"}}
	case "core.wait":
		properties = M{"seconds": M{"type": "number", "title": "Ожидание, секунд", "minimum": 0, "maximum": 31536000}}
	case "core.create_task":
		properties = M{"source_event_id": text("ID исходного объекта (необязательно)"), "reuse_source_task": M{"type": "boolean", "title": "Обновить существующую задачу исходного объекта"}, "title": text("Название задачи"), "description": text("Описание"), "priority": text("Приоритет"), "due_at": M{"type": []string{"string", "null"}, "title": "Срок"}}
	case "core.create_assignment":
		properties = M{"title": text("Название поручения"), "description": text("Описание"), "expected_result": text("Ожидаемый результат"), "assignee_name": text("Исполнитель"), "assignee_email": text("Адрес исполнителя")}
	case "core.llm":
		properties = M{"purpose": text("Назначение анализа"), "prompt": text("Промпт"), "schema": text("Схема результата")}
	case "core.address_book.search":
		properties = M{"query": text("Имя, почта или логин адресата")}
	}
	if id == "core.review" {
		properties["answer_mode"] = M{"type": "string", "enum": []string{"confirmation", "single", "multiple", "text"}, "title": "Способ ответа"}
		properties["options"] = M{"type": []string{"array", "string"}, "title": "Варианты ответа или =context.options", "items": M{"type": "object", "required": []string{"id", "label", "value"}, "properties": M{"id": M{"type": "string"}, "label": M{"type": "string"}, "description": M{"type": "string"}, "value": M{}}}}
		properties["allow_text"] = M{"type": "boolean", "title": "Разрешить свободный ответ"}
		properties["proposal"] = M{"type": "array", "minItems": 1, "maxItems": 32, "title": "Конкретные параметры для подтверждения", "items": toolObject(M{"label": M{"type": "string", "minLength": 1, "maxLength": 100}, "value": M{"type": "string", "minLength": 1, "maxLength": 8000}}, "label", "value")}
	}
	component := M{"id": id, "name": label, "version": 1, "icon": "/admin/assets/workflow-icons/" + id + ".svg", "outputs": outputs, "parameters_schema": M{"type": "object", "properties": properties}, "builtin": true}
	if id == "core.llm" {
		component["llm_instructions"] = "Вызывает LLM с конвертом и инструкциями навыков, активированных core.skills.activate. Обычно пишет context.analysis по выбранной schema. Для ревью MR используй purpose=code_review после активации merge-request-review: полный original.content, original.complete=true и source.revision обязательны. Сервер дозагружает контекст той же ревизии через источник, перепроверяет замечания отдельным вызовом и пишет context.review (summary, revision, coverage, limitations, sources). Не создаёт задачу и не публикует ревью: это отдельные следующие шаги. Ошибка LLM останавливает шаг."
	}
	if id == "core.create_task" || id == "core.create_assignment" {
		component["tool"], component["side_effects"], component["idempotent"] = true, true, false
		component["output_schema"] = M{"type": "object"}
		component["llm_instructions"] = "Создаёт задачу или поручение по явному запросу пользователя. Используй фактический контекст объекта и подтверждённые адреса. Результат — созданная запись. Не считай создание поручения отправкой сообщения исполнителю: для связи нужен отдельный инструмент. При необходимости согласования задай require_review."
	}
	if id == "core.review" {
		component["tool"] = true
		component["output_schema"] = toolResultSchema(id)
		component["llm_instructions"] = "Для confirmation обязательно передай proposal: массив {label,value} с конкретными проверенными параметрами. Он показывается в чате перед кнопками; title и description не заменяют предложение. Для времени встречи укажи дату, начало, конец, часовой пояс и участников. Не проси подтверждать невидимые или ещё не определённые условия. Если пользователь просил только подобрать время, покажи найденное время в итоговом ответе; согласование создания встречи не заменяет этот результат. "
		component["llm_instructions"] = str(component, "llm_instructions") + "Запрашивает решение пользователя без занятого воркера. answer_mode: confirmation только для подтверждения уже известных параметров; text для свободного уточнения без известных вариантов, single/multiple для выбора найденных вариантов. Если результаты инструментов содержат несколько подходящих людей, адресов, календарей или времён, передай их в options: пользователь должен видеть, из чего выбрать. Для одноимённых людей добавь проверенный адрес, подразделение или должность в label/description; value возьми из фактического результата. При необходимости дополнительного свободного ответа вместе с выбором укажи allow_text=true. По умолчанию confirmation: текст ответа в нём не сохраняется. options: массив {id,label,description,value} либо =context.options. Результат context.review_answer всегда содержит status=APPROVED или REJECTED, включая простое подтверждение без вариантов, а также selected_ids, values, labels, text. Выход 0 — ответ, выход 1 — отмена; ветвление по значению делай core.condition. При единственном подходящем календаре не спрашивай выбор. Не считай решение подтверждением любых последующих действий."
	}
	if id == "core.trigger" {
		obj(component, "parameters_schema")["required"] = []string{"object_type"}
	}
	if id == "core.optional" {
		obj(component, "parameters_schema")["required"] = []string{"package_id", "component_id"}
	}
	if id == "core.javascript" {
		obj(component, "parameters_schema")["required"] = []string{"code"}
	}
	if id == "core.confluence.publish" {
		component["side_effects"] = true
		component["reads"] = []string{"title", "context.body"}
		component["writes"] = []string{"context.confluence_publication"}
		obj(component, "parameters_schema")["required"] = []string{"plugin_id", "parent_page_id"}
		obj(properties, "plugin_id")["minLength"] = 1
		obj(properties, "parent_page_id")["pattern"] = "^[1-9][0-9]{0,19}$"
	}
	if id == "core.send_mail" {
		component["side_effects"] = true
		component["reads"] = []string{"context.mail"}
		component["writes"] = []string{"context.mail", "context.mail_delivery", "context.simulated_action"}
	}
	if id == "core.address_book.search" {
		component["tool"] = true
		component["idempotent"] = true
		component["output_schema"] = toolResultSchema(id)
		component["llm_instructions"] = "Используй для поиска контактов и адресатов по поручению пользователя, в том числе перед подбором времени встречи или подготовкой письма. query — имя, логин или явно заданная почта, допускается =context.recipient_name. Исключённые адреса не возвращаются; автоматические имена авторов общего ящика с конфликтующими именами не считаются именами владельца ящика. Результат в context.address_book: items содержат проверенные email и сведения источников, complete и truncated обозначают полноту. Если задан preferred_person_id и запрос соответствует имени и фамилии, приоритет у этой подтверждённой персоны ближнего круга. Явный email пользователя не заменяй. При нескольких равнозначных адресах, неполном ответе или сомнении запроси выбор через core.review. Не выдумывай email и не отправляй письмо только на основании имени."
		component["writes"] = []string{"context.address_book"}
		obj(component, "parameters_schema")["required"] = []string{"query"}
	}
	return component
}
func workflowBuiltinComponents() []M {
	c := []M{workflowComponent("core.optional", "Опциональный вызов", "Далее", "Пропущено"), workflowComponent("core.javascript", "Выполнить JavaScript"), workflowComponent("core.send_mail", "Отправить письмо"), workflowComponent("core.trigger", "Стартовое событие"), workflowComponent("core.set", "Изменить контекст"), workflowComponent("core.condition", "Условие", "Да", "Нет"), workflowComponent("core.loop", "Цикл с ограничением"), workflowComponent("core.await_children", "Дождаться дочерних процессов"), workflowComponent("core.merge", "Объединение веток"), workflowComponent("core.review", "Подтверждение пользователем", "Согласен", "Отклонено"), workflowComponent("core.wait", "Ожидание"), workflowComponent("core.finish", "Завершение"), workflowComponent("core.create_task", "Создать задачу"), workflowComponent("core.create_assignment", "Создать поручение"), workflowComponent("core.task.confirm", "Подтвердить задачу"), workflowComponent("core.task.reject", "Отклонить задачу"), workflowComponent("core.assignment.confirm", "Подтвердить поручение"), workflowComponent("core.assignment.reject", "Отклонить поручение"), workflowComponent("core.plan", "Пересчитать план"), workflowComponent("core.llm", "Анализ LM"), workflowComponent("core.publish", "Внешнее действие"), workflowComponent("core.confluence.publish", "Сохранить в Confluence")}
	c = append(c, workflowComponent("core.address_book.search", "Найти адресатов"))
	c = append(c, calendarToolComponents()...)
	c = append(c, processingToolComponents()...)
	c = append(c, peopleToolComponents()...)
	c = append(c, systemDiagnosticComponent())
	c = append(c, localModelToolComponents()...)
	c = append(c, assignmentExplanationComponent())
	c = append(c, workflowSkillActivationComponent())
	c = append(c, skillToolComponents()...)
	c = append(c, memoryToolComponents()...)
	c = append(c, chatAIInstructionComponent())
	c = append(c, archiveToolComponents()...)
	c = append(c, knowledgeToolComponents()...)
	c = append(c, knowledgeExtractComponent())
	c = append(c, knowledgeObjectsComponent())
	c = append(c, contextLinkComponents()...)
	c = append(c, chatContextToolComponents()...)
	c = append(c, M{"id": "core.files.read_text", "icon": "/admin/assets/workflow-icons/core.review.svg", "name": "Прочитать текст файла", "llm_instructions": "Читает PDF и UTF-8 текст TXT, Markdown, CSV, YAML, JSON из хранилища ядра. YAML/JSON возвращаются как текст, без исполнения тегов или валидации структуры. Для Office используй инструмент установленного плагина из read_tools. Следующую страницу читай через next_offset.", "version": 1, "parameters_schema": toolObject(M{"file_id": M{"type": "string", "format": "uuid"}, "offset": M{"type": "integer", "minimum": 0}, "limit": M{"type": "integer", "minimum": 1, "maximum": 20000}}, "file_id"), "output_schema": M{"type": "object"}, "outputs": []string{"Далее"}, "reads": []string{}, "writes": []string{"context.tool_result"}, "tool": true, "builtin": true, "idempotent": true, "side_effects": false})

	c = append(c, M{"id": "core.files.list", "icon": "/admin/assets/workflow-icons/core.review.svg", "name": "Найти созданные файлы", "llm_instructions": "Показывает файлы, сохранённые ядром, и их file_id для вызовов обработки. Не сканирует источники или папки. Можно указать project_id. Следующую страницу запрашивай через next_offset.", "version": 1, "parameters_schema": toolObject(M{"offset": M{"type": "integer", "minimum": 0, "maximum": 100000}, "project_id": M{"type": "string", "format": "uuid"}}), "output_schema": M{"type": "object"}, "outputs": []string{"Далее"}, "reads": []string{}, "writes": []string{"context.tool_result"}, "tool": true, "builtin": true, "idempotent": true, "side_effects": false})
	c = append(c, workflowSaveTool())
	for _, stage := range []struct{ id, name string }{{"prepare", "Подготовка события и источников"}, {"analyze", "Анализ сообщения"}, {"tasks", "Выделение задач"}, {"meeting_summary", "Итоги встречи"}, {"save", "Сохранение результата"}, {"delegations", "Выделение поручений"}, {"plan", "Обновление плана"}} {
		c = append(c, workflowComponent("builtin.event."+stage.id, stage.name))
	}

	for _, step := range []struct{ id, name string }{{"builtin.chat.answer", "Поиск и подготовка ответа"}, {"builtin.chat.save", "Сохранение ответа"}, {"builtin.rag.lexical", "Разбиение и текстовый индекс"}, {"builtin.rag.analyze", "Анализ документа и обновление памяти"}, {"builtin.rag.embedding", "Поисковые векторы"}, {"builtin.focused_tasks", "Уточняющий анализ задач"}, {"builtin.thread.analyze", "Анализ тем переписки"}, {"builtin.thread.save", "Сохранение резюме переписки"}, {"builtin.context.analyze", "Подготовка контекста встречи"}, {"builtin.context.save", "Сохранение контекста встречи"}} {
		c = append(c, workflowComponent(step.id, step.name))
	}
	return c
}
func workflowLinear(types []string) workflowGraph {
	g := workflowGraph{Connections: map[string]map[string][][]workflowConnection{}, Actions: []M{}}
	catalog := map[string]M{}
	for _, c := range workflowBuiltinComponents() {
		catalog[str(c, "id")] = c
	}
	for i, t := range types {
		id := fmt.Sprintf("step-%d", i)
		g.Nodes = append(g.Nodes, workflowNode{ID: id, Name: str(catalog[t], "name"), Type: t, TypeVersion: 1, Position: []float64{float64(i * 240), 180}, Parameters: M{}})
		if t == "core.trigger" {
			g.Nodes[i].Parameters = M{"object_type": "message"}
		}
		if i > 0 {
			g.Connections[fmt.Sprintf("step-%d", i-1)] = map[string][][]workflowConnection{"main": {{{Node: id, Type: "main"}}}}
		}
	}
	return g
}
func workflowDefaults() []M {
	event := workflowLinear([]string{"core.trigger", "builtin.event.prepare", "builtin.event.analyze", "builtin.event.tasks", "builtin.event.meeting_summary", "builtin.event.save", "builtin.event.delegations", "builtin.event.plan", "core.finish"})
	for i := range event.Nodes {
		event.Nodes[i].Parameters["max_attempts"] = 8
	}
	event.Nodes[0].Parameters = M{"event_types": []string{"email", "message", "meeting_transcript", "meeting_invitation", "external_task"}}
	event, _ = workflowUpgradeObjectTriggers(event, "builtin.events")
	definitions := []M{{"id": "builtin.events", "name": "Обработка писем, сообщений и встреч", "description": "Перенесённые правила анализа источников, выделения задач и поручений", "graph": event}}
	calendar := workflowLinear([]string{"core.trigger", "core.finish"})
	calendar.Nodes[0].Parameters = M{"object_type": "meeting"}
	definitions = append(definitions, M{"id": "builtin.meetings", "name": "Обработка календарных встреч", "description": "Встреча уже сохранена в календаре при импорте приглашения; создание задачи не требуется", "graph": calendar})
	results := workflowLinear([]string{"core.trigger", "core.finish"})
	results.Nodes[0].Parameters = M{"object_type": "meeting_result"}
	definitions = append(definitions, M{"id": "builtin.meeting_results", "name": "Обработка результатов встреч", "description": "Результат сохранён в разделе встреч; задачи выделяются из исходного сообщения при анализе", "graph": results})
	definitions = append(definitions, workflowResultMailDefault())
	for _, kind := range []string{"task", "assignment"} {
		g := workflowLinear([]string{"core.trigger", "core.plan", "core.finish"})
		g.Nodes[0].Parameters = M{"object_type": kind}
		name := "Обработка задач"
		if kind == "assignment" {
			name = "Обработка поручений"
		}
		definitions = append(definitions, M{"id": "builtin." + kind + "s", "name": name, "description": "Обработка созданного объекта; подтверждение в карточке задачи или поручения", "graph": g})
	}
	return definitions
}
func (q *request) workflowSeed() {
	if !q.workflowSeeding {
		q.workflowMigrateOptionalDefinitions()
		q.workflowMigrateMeetingMailDefinitions()
		q.workflowMigrateObjectTriggers()
		q.workflowMigrateFallbackProcess()
		q.workflowSyncBuiltinTemplates()
		q.workflowMigrateMRSkill()
		q.workflowRetireImplicitReviews()
		q.workflowRetireEmptyMeetingTasks()
		q.workflowRefreshUnmodifiedUpdates()
	}
	if !q.workflowSeeding && len(q.wfRows(`SELECT id FROM wf_definitions WHERE id='builtin.meeting_mail' AND EXISTS(SELECT 1 FROM wf_sessions WHERE id='migration-v1')`)) > 0 {
		return
	}
	if q.workflowSeeding {
		return
	}
	q.workflowSeeding = true
	defer func() { q.workflowSeeding = false }()
	for _, d := range append(workflowDefaults(), workflowBackgroundDefaults()...) {
		q.wfExec(`INSERT INTO wf_definitions(id,name,description,draft,published_version,builtin) VALUES($1,$2,$3,$4,1,true) ON CONFLICT DO NOTHING`, d["id"], d["name"], d["description"], workflowJSON(d["graph"]))
		q.wfExec(`INSERT INTO wf_versions(definition_id,version,graph) SELECT id,1,draft FROM wf_definitions WHERE id=$1 ON CONFLICT DO NOTHING`, d["id"])
	}
	q.workflowMigrateExisting()
}
func (q *request) workflowCatalog() []M {
	items := workflowBuiltinComponents()
	items = append(items, artifactPreviewComponent())
	items = append(items, artifactFallbackComponents()...)
	items = append(items, q.workflowFunctionComponents()...)
	for _, p := range q.workflowProviderRows(`SELECT p.id,p.package_id,p.capability_id,p.package_sha256,p.package_manifest,p.permissions,p.source_id,coalesce(s.label,p.package_manifest->>'label',p.id) AS label FROM plugin_installations p LEFT JOIN communication_sources s ON s.id=p.source_id WHERE ((p.source_id IS NULL AND p.package_manifest->>'kind'='tools') OR (s.enabled AND NOT s.configuration_deleted)) AND (package_manifest->'workflow_components' IS NOT NULL OR package_manifest->'tools' IS NOT NULL) AND p.enabled AND permissions ? 'workflow.execute' AND NOT is_template AND NOT p.is_adapter`) {
		for _, raw := range pluginToolComponents(obj(p, "package_manifest")) {
			c := workflowClone(raw)
			if !slices.Contains(stringsArray(p["permissions"]), pluginFilesRead) && str(obj(p, "package_manifest"), "file_transport") != "binary" {
				delete(c, "file_reader")
			}
			c["id"] = str(p, "id") + ":" + str(c, "id")
			c["plugin_id"], c["digest"] = p["id"], p["package_sha256"]
			if inspection := qualifiedInspection(obj(c, "requires_inspection"), str(p, "id")); inspection != nil {
				c["requires_inspection"] = inspection
				c["llm_instructions"] = str(c, "llm_instructions") + " Ядро требует успешную инспекцию через " + str(inspection, "tool_id") + " для того же содержимого и версии перед запуском. Проверка схемы при сохранении её не заменяет."
			}
			c["package_id"], c["capability_id"] = p["package_id"], p["capability_id"]
			c["source_label"], c["source_id"] = p["label"], p["source_id"]
			c["hidden"] = p["package_id"] == "confluence_resources" && raw["id"] == "publish_page"
			c["icon"] = "/api/v1/admin/plugin-icons/" + str(p, "id")
			if !boolean(c, "tool") {
				c["icon"] = str(c, "icon") + "?component=" + str(raw, "id")
			}
			items = append(items, c)
		}
	}
	return append(items, q.mcpToolComponents()...)
}
func (q *request) validateWorkflow(g workflowGraph) { q.validateWorkflowDepth(g, 0) }
func (q *request) validateWorkflowDepth(g workflowGraph, depth int) {
	if depth > 16 {
		fail(422, "Nested workflow limit exceeded")
	}
	if len(g.Nodes) == 0 || len(g.Nodes) > 200 {
		fail(422, "Workflow requires 1–200 nodes")
	}
	catalog := map[string]M{}
	for _, c := range q.workflowCatalog() {
		catalog[str(c, "id")] = c
	}
	seen := map[string]bool{}
	starts := 0
	for _, n := range g.Nodes {
		if n.ID == "" || len(n.ID) > 100 || seen[n.ID] || len(n.Position) != 2 {
			fail(422, "Invalid or duplicate workflow node")
		}
		seen[n.ID] = true
		if n.Type == "core.chat_program" {
			fail(422, "Сохранённые программы чата больше не поддерживаются: шаги поручения выполняет модель. Пересоздайте функцию из инструментов каталога")
		}
		if catalog[n.Type] == nil {
			fail(422, "Workflow component unavailable: "+n.Type)
		}
		if n.TypeVersion != int(num(catalog[n.Type], "version")) {
			fail(422, "Unsupported workflow component version")
		}
		if n.Type == "core.optional" {
			q.workflowValidateOptional(n)
		}
		if n.Type == "core.javascript" {
			validateWorkflowScript(str(n.Parameters, "code"))
		}
		if n.Type == "core.trigger" {
			if len(workflowTriggerTypes(n)) == 0 {
				fail(422, "Укажите тип объекта стартового события")
			}
			starts++
		}
		if n.Type == "core.loop" {
			q.validateWorkflowDepth(workflowDecode(n.Parameters["body"]), depth+1)
		}
		validParameters := workflowValidateSchema(obj(catalog[n.Type], "parameters_schema"), workflowNodeParameters(n))
		if boolean(catalog[n.Type], "tool") {
			validParameters = workflowValidateToolParameters(obj(catalog[n.Type], "parameters_schema"), workflowNodeParameters(n))
		}
		if !validParameters {
			fail(422, "Component parameters do not match its schema")
		}
		if n.Type == "core.confluence.publish" {
			q.workflowConfluenceTarget(n)
		}
		if n.Type == "core.publish" {
			target := catalog[str(n.Parameters, "component")]
			if target == nil || !boolean(target, "side_effects") || boolean(target, "builtin") {
				fail(422, "Choose a declared external action component")
			}
		}
		if str(workflowNodeOptions(n), "on_error") == "continue" && !boolean(workflowNodeOptions(n), "optional") {
			fail(422, "A required step cannot be skipped on error")
		}
		parameterLimit := 256 << 10
		if n.Type == "core.chat_context.save" || n.Type == "core.chat_context.patch" || n.Parameters["context_patch"] != nil && str(n.Parameters, "context_id") != "" {
			parameterLimit = (32 << 20) + 4096
		}
		if len(workflowJSON(n.Parameters)) > parameterLimit {
			fail(422, "Node parameters too large")
		}
	}
	if starts == 0 {
		fail(422, "Start event is required")
	}
	for source, types := range g.Connections {
		if !seen[source] {
			fail(422, "Unknown connection source")
		}
		for typ, ports := range types {
			if typ != "main" {
				fail(422, "Unsupported connection type")
			}
			node, _ := g.node(source)
			count := len(stringsArray(catalog[node.Type]["outputs"]))
			if node.Type == "core.finish" {
				count = 0
			}
			if str(workflowNodeOptions(node), "on_error") == "branch" {
				count++
			}
			if len(ports) > count {
				fail(422, fmt.Sprintf("У этапа «%s» (%s) объявлено выходов: %d; в связях указано: %d. Индексы выходов начинаются с 0; несколько связей одного выхода должны находиться в одном массиве.", node.Name, node.Type, count, len(ports)))
			}
			if len(ports) > 16 {
				fail(422, "Too many output ports")
			}
			for _, port := range ports {
				for _, c := range port {
					if !seen[c.Node] || c.Index != 0 {
						fail(422, "Unknown connection target")
					}
					target, _ := g.node(c.Node)
					if target.Type == "core.trigger" {
						fail(422, "Start node cannot have an input")
					}
				}
			}
		}
	}
	visited, active := map[string]bool{}, map[string]bool{}
	var walk func(string)
	walk = func(id string) {
		if active[id] {
			fail(422, "Use a bounded loop component instead of cyclic connections")
		}
		if visited[id] {
			return
		}
		active[id] = true
		for _, p := range g.ports(id) {
			for _, c := range p {
				walk(c.Node)
			}
		}
		active[id] = false
		visited[id] = true
	}
	for _, n := range g.Nodes {
		if n.Type == "core.trigger" {
			walk(n.ID)
		}
	}
	for _, n := range g.Nodes {
		if !visited[n.ID] {
			fail(422, "Unreachable node: "+n.Name)
		}
	}
	actionIDs := map[string]bool{}
	for _, a := range workflowGraphActions(g) {
		n, ok := g.node(str(a, "node"))
		if !ok || n.Type != "core.trigger" || str(a, "id") == "" || actionIDs[str(a, "id")] || len(stringsArray(a["object_types"])) == 0 {
			fail(422, "Invalid workflow action")
		}
		for _, kind := range stringsArray(a["object_types"]) {
			switch kind {
			case "any", "event", "email", "message", "result", "meeting_result", "meeting_transcript", "meeting_invitation", "external_task", "merge_request", "meeting", "task", "assignment", "document", "thread":
			default:
				fail(422, "Unsupported action object type: "+kind)
			}
		}
		workflowValidateAction(a)
		actionIDs[str(a, "id")] = true
	}
}
func workflowParticipants(value any) []any {
	if value == nil {
		return []any{}
	}
	var items []any
	if json.Unmarshal(workflowJSON(value), &items) != nil {
		fail(422, "Participants must be an array")
	}
	for i, item := range items {
		if name, ok := item.(string); ok {
			items[i] = M{"name": name}
		}
	}
	if items == nil {
		return []any{}
	}
	return items
}
func workflowEventEnvelope(event M) M {
	participants := workflowParticipants(event["participants"])
	var sender any
	if str(event, "author") != "" || str(event, "author_address") != "" {
		sender = M{"name": event["author"], "address": event["author_address"]}
	}
	return M{"date": event["occurred_at"], "source": M{"id": event["source_id"], "kind": event["event_type"], "object_id": event["id"], "revision": event["content_hash"]}, "sender": sender, "participants": participants, "title": str(event, "subject"), "original": workflowClone(event), "context": M{}}
}
func validateWorkflowEnvelope(e M) {
	for _, k := range []string{"date", "source", "sender", "participants", "title", "original", "context"} {
		if _, ok := e[k]; !ok {
			fail(422, "Missing envelope field: "+k)
		}
	}
	if _, ok := e["title"].(string); !ok {
		fail(422, "Invalid title")
	}
	if e["date"] != nil && timestamp(e["date"]) == nil {
		fail(422, "Invalid event date")
	}
	if _, ok := e["context"].(map[string]any); !ok {
		if _, ok = e["context"].(M); !ok {
			fail(422, "Context must be an object")
		}
	}
	if _, ok := e["source"].(map[string]any); !ok {
		if _, ok = e["source"].(M); !ok {
			fail(422, "Source must be an object")
		}
	}
	if e["sender"] != nil {
		if _, ok := e["sender"].(map[string]any); !ok {
			if _, ok = e["sender"].(M); !ok {
				fail(422, "Sender must be an object or null")
			}
		}
	}
	var participants []any
	if e["participants"] == nil || json.Unmarshal(workflowJSON(e["participants"]), &participants) != nil {
		fail(422, "Participants must be an array")
	}
	for _, p := range participants {
		if _, ok := p.(map[string]any); !ok {
			fail(422, "Each participant must be an object")
		}
	}
	if len(workflowJSON(e)) > 64<<20 {
		fail(422, "Envelope too large")
	}
}
func workflowPath(e M, path string) any {
	var v any = e
	for _, key := range strings.Split(path, ".") {
		switch m := v.(type) {
		case M:
			v = m[key]
		case map[string]any:
			v = m[key]
		case []any:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(m) {
				return nil
			}
			v = m[index]
		case []M:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(m) {
				return nil
			}
			v = m[index]
		case []string:
			index, err := strconv.Atoi(key)
			if err != nil || index < 0 || index >= len(m) {
				return nil
			}
			v = m[index]
		default:
			return nil
		}
	}
	return v
}
func workflowSet(e M, path string, value any) {
	keys := strings.Split(path, ".")
	for _, key := range keys {
		if strings.TrimSpace(key) == "" {
			fail(422, "Путь изменяемого поля не должен содержать пустых частей")
		}
	}
	m := e
	for _, key := range keys[:len(keys)-1] {
		var next M
		switch existing := m[key].(type) {
		case M:
			next = existing
		case map[string]any:
			next = M(existing)
		}
		if next == nil {
			next = M{}
			m[key] = next
		}
		m = next
	}
	m[keys[len(keys)-1]] = value
}
func workflowDiff(before, after M) []M {
	changes := []M{}
	var walk func(string, any, any)
	walk = func(path string, a, b any) {
		am, aok := a.(map[string]any)
		bm, bok := b.(map[string]any)
		if av, ok := a.(M); ok {
			am = av
			aok = true
		}
		if bv, ok := b.(M); ok {
			bm = bv
			bok = true
		}
		if aok && bok {
			keys := map[string]bool{}
			for k := range am {
				keys[k] = true
			}
			for k := range bm {
				keys[k] = true
			}
			sorted := []string{}
			for k := range keys {
				sorted = append(sorted, k)
			}
			sort.Strings(sorted)
			for _, k := range sorted {
				childPath := path + "/" + strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
				av, hasA := am[k]
				bv, hasB := bm[k]
				if !hasA || !hasB {
					op := "add"
					if !hasB {
						op = "remove"
					}
					changes = append(changes, M{"path": childPath, "op": op, "before": av, "after": bv})
					continue
				}
				walk(childPath, av, bv)
			}
			return
		}
		if string(workflowJSON(a)) != string(workflowJSON(b)) {
			changes = append(changes, M{"path": path, "op": "replace", "before": a, "after": b})
		}
	}
	walk("", before, after)
	return changes
}
func workflowDate() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func workflowNodeOptions(n workflowNode) M {
	out := workflowClone(n.Parameters)
	if out == nil {
		out = M{}
	}
	for key, value := range n.Settings {
		out[key] = value
	}
	return out
}
func workflowNodeParameters(n workflowNode) M {
	out := workflowClone(n.Parameters)
	if out == nil {
		out = M{}
	}
	if n.Type == "core.trigger" && str(out, "object_type") == "" {
		if types := workflowTriggerTypes(n); len(types) > 0 {
			out["object_type"] = types[0]
		}
	}
	for _, key := range []string{"on_error", "error_output", "max_attempts", "optional", "require_review"} {
		delete(out, key)
	}
	return out
}
