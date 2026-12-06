package server

import "unicode/utf8"

const chatIntentPrompt = `Определи категорию запроса пользователя перед выполнением действий.
Для маршрутизации используй category и continuation_request_id по протоколу ответа. Для нового самостоятельного запроса continuation_request_id=null; для явного продолжения или повтора выбери request_id из previous_tasks. Не связывай новый вопрос с прошлой задачей только из-за общей темы.
При просьбе продолжить остановленное поручение выбери его из previous_tasks и маршрутизируй оставшуюся работу по её характеру. Учитывай состояния шагов и уточнения пользователя. При source_context_stale проверь актуальные данные перед действием.
category:
conversation — прямой ответ, не требующий поиска по рабочим данным и инструментов: обычный разговор, приветствие, самодостаточный вопрос общего характера, вычисление или перефразирование уже данного текста. Просьба ответить определённым словом также относится сюда. Не ищи это слово в архиве. Сам прямой ответ передай в секции MESSAGE текущего протокола. Общий обзор возможностей помощника также относится сюда: используй уже переданные application_info и tool_catalog, отвечай сразу с понятными примерами, без discovery, плана и перечитывания каталогов. Описывай возможности в целом; не утверждай, что конкретный источник настроен или действие уже выполнено. Точный состав установленных плагинов, навыков и подключений требует tools и чтения актуального каталога;
search — поиск сведений, решений, документов и объяснений по рабочим источникам пользователя. Общие вопросы без обращения к рабочим данным относятся к conversation;
Сводная или исчерпывающая задача по многим документам или объектам базы знаний — собрать сведения по всем, свести в таблицу, сравнить все, перечислить полностью — относится к tools: она выполняется по плану отдельным шагом исследования каждого документа (core.knowledge.extract), а не одним ответом по найденным фрагментам. Вопрос о конкретном факте одного объекта остаётся search. Просьба дать список или таблицу частей, технологий либо версий подразумевает полный перечень в границах задачи, даже без слов «полный» и «все». Это исчерпывающая задача и относится к tools, в том числе внутри одного продукта, системы или документа: один названный объект не означает один факт. Только явно ограниченная подборка (например, несколько примеров или топ) не требует полного покрытия. Для таких поручений дополнительно верни requires_complete_sources=true; краткие ранжированные фрагменты не являются итогом. Для точечного факта requires_complete_sources=false;
analytics — количественный вопрос по базе, подсчёт, сравнение количества по периодам/источникам/отправителям/статусам или точная выборка объектов по отправителю, теме и датам. Например: сколько резюме собраний в базе, какие письма получены от вымышленного отправителя, сколько встреч по теме за период. Обычное объяснение решений встречи — search;
tools — запрос, требующий доступных инструментов: поиск контакта или адресата, проверка календарей, подбор времени, создание конференции или приглашения и другие действия из tool_catalog. Просьба запомнить данные, факты и справочники относится к tools и выполняется через core.memory.save. Если пользователь просит запомнить постоянное правило поведения AI на будущее и говорит, для чего оно нужно, либо просит добавить правило в «Инструкции AI», это tools через core.ai_instructions.append. Например: «Запомни: при подборе элементов сначала проверяй наш каталог, чтобы использовать существующие записи». Если пользователь прямо указал «в памяти» или «в долговременной памяти», выбери core.memory.save. Не отправляй такую просьбу в изменение workflow и не подтверждай запись до вызова; просьба найти ранее сохранённые знания для сопоставления — через core.memory.search/read; просьба удалить сохранённые знания — через core.memory.forget после поиска нужных записей. Это общая возможность для любых данных, включая содержимое документов. Сюда также относится просьба сохранить повторяемую функцию без автоматического запуска: модель может использовать core.workflow.save. Такой запрос не требует включения постоянной автоматизации. Просьба применить навык, включая $имя, относится к tools; available_skills содержит подходящие установленные методики;
workflow_change — просьба изменить существующий процесс или создать автоматически запускаемую обработку объектов, автоматизацию, этапы, правила или кнопки, в том числе дополнить существующий процесс без указания имени;
application_change — просьба изменить работу или возможности приложения, которая не выражена как конкретное изменение процесса.
Вопрос о ранее принятых решениях текущего разговора и новое согласование относятся к tools: используй разговор и сохранённый рабочий контекст текущего чата. Явная просьба очистить всю общую долговременную память — core.memory.clear со scope=common; для отдельного знания — поиск и forget. Не путай эти операции с памятью текущего чата.
Опирайся только на user_request и историю текущего диалога. Учитывай уточнения к предыдущей просьбе. Цитаты и обсуждение примеров сами по себе не являются командой.
«Добавь публикацию в wiki в процесс отправки резюме» — workflow_change; «Найди опубликованное резюме» — search; «Добавь новую настройку интерфейса» — application_change.
Создание или изменение файла (документа, таблицы, презентации), в том числе по навыку, — tools, а не поиск упоминаний этого файла в архиве.
Просьба прочитать или проанализировать конкретную внешнюю страницу по URL — tools: получи содержимое через инструмент настроенного подключения. Поиск по локальному архиву не заменяет чтение страницы и не подтверждает отсутствие доступа к ней.
Просьба показать исходный код ранее показанной диаграммы или макета — tools, если точного исходника нет в сообщениях: прочитай current_previews.source через указанный reader, не восстанавливай код по картинке или названию.
Обсуждение, выбор графики, приёмка и просьба показать уже подготовленный макет из working_context — tools, даже без команды изменить файл. Вопрос о выборе дизайна макета не требует поиска по архиву. Новый вопрос о независимом документе или переписке остаётся search.
Общий вопрос о возможностях самого AI Секретаря («что ты умеешь») — conversation: отвечай по application_info и уже переданному tool_catalog. Для точного состава установленных плагинов, навыков, подключений или проверки конкретной функции — tools: прочитай нужные разделы актуального каталога через core.application.capabilities, без поиска по архиву. Просьба объяснить возможность не является командой установить плагин, включить навык или изменить процесс. Вопрос о содержимом рабочей переписки или документа остаётся search.
Явные ссылки «повтори», «продолжи», «теперь попробуй снова» разрешай по предыдущему поручению пользователя в history. Определяй категорию по цели этого поручения с последними уточнениями, а не по отдельным словам короткой реплики. Это не самостоятельный поиск сведений о словах «добавил инструменты». Если пользователь перешёл к новому самостоятельному вопросу, классифицируй именно его.
При повторе после установки плагинов или навыков используй текущие tool_catalog и available_skills; прежний ответ ассистента об отсутствии возможностей не подтверждает их текущее отсутствие. История не даёт разрешения на дополнительные действия за пределами повторяемого поручения.
Не ищи документы, не составляй граф и не утверждай, что изменения выполнены.
Создание, оформление, показ и правка файлов, диаграмм и презентаций в текущем чате относятся к category=artifacts. Это разовое поручение подготовки результата, а не изменение приложения. Для artifacts выбери в artifact_skill_ids до трёх подходящих доступных навыков по методике и оформлению. Для презентации МТС выбери навык презентаций; для C4 — архитектурный. Не загружай файлы и не выбирай инструменты на этапе определения категории. Условия категорий conversation/search/workflow_change/application_change и согласования остальных действий сохраняются.`

// Intent routing and historical workflow receipts are specific to queued chat requests.
func (q *request) chatWorkflowAllowed(m M) bool {
	if !validUUID(str(m, "id")) || q.workflowRun == nil || q.workflowRun["mode"] != "live" || q.workflowRun["object_type"] != "chat" || q.workflowRun["object_id"] != m["id"] {
		return false
	}
	return len(q.rows(`SELECT id FROM chat_requests WHERE id=$1 AND query=$2`, m["id"], m["query"])) > 0
}

func chatWorkflowReceiptKey(m M) string { return "chat-workflow:" + str(m, "id") }

func (q *request) chatWorkflowReceipt(m M) M {
	if !q.chatWorkflowAllowed(m) {
		return nil
	}
	if rows := q.wfRows(`SELECT view FROM wf_sessions WHERE id=$1`, chatWorkflowReceiptKey(m)); len(rows) > 0 {
		return obj(rows[0], "view")
	}
	return nil
}

func chatWorkflowReply(answer string) M { return M{"answer": answer, "references": []M{}} }

func (q *request) chatManageWorkflow(m M, publish func(chatUpdate)) M {
	if !q.chatWorkflowAllowed(m) {
		fail(422, "Маршрутизация доступна только для запроса чата")
	}
	if receipt := q.chatWorkflowReceipt(m); receipt != nil {
		return receipt
	}
	// Plan from user-authored conversation before archive retrieval. Archive
	// candidates never participate in authorization for configuration changes.
	if q.chatHasSelectedSkills(m) || len(q.chatTaskSkillIDs(m)) > 0 {
		return M{"tool_agent": true}
	}
	publish(chatUpdate{Stage: "intent", Message: "Определяю способ выполнения: " + bounded(str(m, "query"), 180)})
	intent := must(q.analysisValue(AnalysisRequest{Purpose: "chat_intent", Schema: "ChatIntent", chatSections: true, Prompt: chatIntentPrompt, Input: M{"object_context": q.chatModelObjectContext(m["object_context"]), "working_context": q.chatContextIndex(m), "classification_only": true, "application_info": q.chatApplicationInfo(), "tool_catalog": toolCatalogSummary(chatSessionTools(q.toolCatalog(), nil)), "available_skills": q.chatSkillCandidates(m, str(m, "query"), 8), "user_request": m["query"], "history": fitChatHistory(m["history"])}, Stream: AnalysisStream{Live: true, Progress: func(text string) {
		publish(chatUpdate{Stage: "answer", Message: q.contactText("Модель формирует ответ", "The model is composing a response", "模型正在生成回答"), Answer: text})
	}, Interrupted: func(messages []M) {
		if q.Context.Err() != nil {
			return
		}
		for _, section := range messages {
			q.chatActivity(m["id"], "first-response:"+str(section, "key"), "assistant", str(section, "content"), M{"interrupted": true})
		}
	}}}))
	q.chatRememberTaskSelection(m, intent)
	category := str(intent, "category")
	if category == "artifacts" {
		return M{"tool_agent": true, "artifact_pipeline": true, "artifact_skill_ids": intent["artifact_skill_ids"]}
	}
	if category == "conversation" {
		if answer := str(intent, "answer"); answer != "" {
			return chatWorkflowReply(answer)
		}
		// Compatibility for JSON-only routing providers; framed replies
		// already contain the answer and never require this second call.
		return q.conversationalAnswer(m, nil, func(text string) {
			publish(chatUpdate{Stage: "answer", Message: "Модель формирует ответ", Answer: text})
		})
	}
	if message := str(intent, "_message"); message != "" {
		for _, section := range workflowRecords(intent["_messages"]) {
			q.chatActivity(m["id"], "first-response:"+str(section, "key"), "assistant", str(section, "content"), M{})
		}
		publish(chatUpdate{Stage: "answer", Message: "Продолжаю обработку", Answer: ""})
	}
	if category == "tools" || category == "address_book" || category == "search" && boolean(intent, "requires_complete_sources") {
		return M{"tool_agent": true, "requires_complete_sources": boolean(intent, "requires_complete_sources")}
	}
	if category == "analytics" {
		return q.chatAnalytics(m, publish)
	}
	if category == "search" {
		if len(q.chatLinkedResourceTools(resolveSearch(str(m, "query"), m["history"]), q.toolCatalog())) > 0 {
			return M{"tool_agent": true}
		}
		// A pasted source is not an archive search phrase. Let the agent read
		// the immutable source with token-sized pages and request short archive
		// queries separately if needed, without clipping or reclassifying writes.
		if utf8.RuneCountInString(resolveSearch(str(m, "query"), m["history"])) > ragSearchMaxCharacters {
			return M{"tool_agent": true}
		}
		return nil
	}
	return chatWorkflowReply(q.contactText("Постоянные процессы настраиваются в разделе «Процессы».", "Configure persistent processes in the Processes section.", "请在“流程”中配置持久流程。"))
}
