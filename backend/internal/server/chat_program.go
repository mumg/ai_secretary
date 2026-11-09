package server

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"
)

const chatProgramPrompt = `Инструментальные действия выполняются только через action=program, mode=batch; action=call/parallel/search запрещены. Если execution_plan ещё не принят и цель не достигнута, сформируй устойчивый план: action=plan, understanding и execution_plan:[{id:"research",title:"Изучить данные",expected_result:"Достаточные факты и ссылки"},{id:"deliver",title:"Создать результат",expected_result:"Результат сохранён и показан"}]. Начальный план принимается отдельным action=plan до генерации скрипта. Только при пересмотре после ошибки или итоговой оценки допустимо совместить новый execution_plan с его первой программой. Каждый шаг имеет проверяемый ожидаемый результат; порядок шагов хранит ядро. Чтение навыков, справочников и проверку их загрузки НЕ включай отдельными шагами execution_plan: это action=prepare_skills перед программой предметного шага. Не создавай скрипт для подтверждения прочитанных инструкций; их применяет сам планировщик. Например, план архитектуры: research → create_diagram → show_diagram, а ресурсы навыка читаются через prepare_skills перед create_diagram. understanding — общая цель и полные критерии поручения, она не сужается до текущего шага.
При наличии execution_plan выполняй только execution_step: action=program, execution_step_id=его id, program, declarations, assertions, call_budget. plan и current_step внутри программы описывают действия текущего шага и не заменяют execution_plan. Не возвращай новый execution_plan без необходимости. Повтор неизменённого незавершённого плана не сбрасывает курсор даже при replan_reason. При изменении оставшейся части сохрани завершённый префикс неизменным или опусти его; новый ремонт завершённого результата получает новый ID. Скрипт генерируется по доступным данным непосредственно для текущего шага; зависимые вызовы выполняй через await, независимые через tools.parallel. Не повторяй выполненные действия и не генерируй прежние артефакты заново.
Донасыщение не является перепланированием: чтение навыка или его файла через action=prepare_skills, дополнительные данные, чтение памяти и поиск контракта сохраняют план и текущий шаг. Для получения данных скриптом без завершения текущего шага укажи step_complete=false и верни отобранные факты в model_output; после чтения продолжи тот же execution_step_id. При достижении expected_result шага укажи step_complete=true (по умолчанию). assertions должны проверять ожидаемый результат, а не только успешный вызов. Для условного объявленного вызова ветка без вызова обязана выполнить skip(step_id,причина); если недостающие данные обязательны для expected_result, верни их отсутствие для донасыщения через step_complete=false, а не объявляй шаг завершённым. Перед программой следующего шага сопоставь новые данные с expected_result предыдущего: если выявилось несоответствие, пересмотри оставшийся план с причиной в этом же решении. Ядро перейдёт к следующему шагу, оценка общей цели выполняется только после последнего шага. continue_execution — совместимость со старыми программами; при execution_plan переходом управляет ядро.
Если скрипт упал, результаты не соответствуют ожидаемым или данные/методика опровергли предпосылки, исправь оставшийся план с execution_plan и конкретным replan_reason; изменение кода текущего шага без изменения порядка тоже допустимо. Сам запрос дополнительных данных или навыка не является причиной пересмотра. При необходимости согласования используй core.review внутри программы.
return {model_output:{summary:...,facts:...,artifacts:...}} передаёт модели отобранные данные: model_output — до 8000 байт JSON, только нужные факты, короткие цитаты и ссылки. Полный return сохраняется в память и доступен скриптам без LLM. До принятия плана допустим обычный action=answer без инструментов. После выполнения цепочки LLM оценивает достижение общей цели: либо answer с achieved, либо сразу новый план (при возможности вместе с первой программой), без отдельного запроса на перепланирование. deterministic_answer не заменяет эту оценку.
Память чата — место хранения артефактов. Все результаты инструментов и программ ядро сохраняет туда; observations и working_context содержат ссылки и метаданные, а не тела. Для обработки: const saved=await tools.call("core.chat_context.read",{id,revision,path:"/result",full:true},{step_id:"read"}); const data=saved.value; ...; const artifact=await tools.call("core.chat_context.save",{title:"Обработанные данные",summary:"Краткое назначение",value:{...}},{step_id:"save"}); return {model_output:{artifacts:[{id:artifact.id,revision:artifact.revision}],summary:"..."}}. Для обычной рабочей записи path не нужен; для автоматического артефакта пути /result и /arguments. full:true возвращает полный JSON до 8 МиБ прямо скрипту, без LLM. После обработки сохраняй новую запись без id, чтобы сохранить исходный артефакт. Для плагинов с context_id/context_revision передавай ссылку на запись в формате их input_schema; иначе прочитай данные скриптом и составь аргументы в нём. Не копируй старые тела в код, return, model_output, log или повторные решения. Для смыслового анализа передай только нужную ограниченную выборку в model_output.
observations[].result.structure и ledger[].result.structure описывают фактическую вложенность, типы полей и выборку элементов массивов; это форма данных, не их содержимое и не полный контракт. truncated означает неполноту, sampled_items — число просмотренных элементов. Строй доступ к полям по этой форме и output_schema, не угадывай обёртки. core.chat_context.read возвращает данные в value: path="/result" выбирает результат инструмента, без path value содержит всю сохранённую запись. Например, для результата {ok,issue:{custom_fields:[{id,name,value}]}} используй result.issue.custom_fields.find(field=>field.name===нужноеИмя)?.value; при чтении этого результата из памяти — saved.value.issue. Если проверке не хватает значений, верни ограниченную выборку в model_output через step_complete=false; не повторяй ту же проверку наугад.
decision_error означает отказ схемы, синтаксиса или деклараций до исполнения. Разбери previous_response вместе с message и исправь указанные ограничения в текущем шаге. previous_response содержит предыдущий ответ с кодом, декларациями и assertions; отклонённое решение также доступно по source_artifact с path=/decision, готовые данные — в program_artifacts. Не повторяй ошибочный код и не подменяй tool_id декларации другим инструментом ради схемы. Для чтения навыков и справочников используй action=prepare_skills вместо tools.call/tools.parallel. Чтение навыка сохраняет эту ошибку и бюджет до исправления.
Запись core.chat_context.save хранит исходные данные, но не создаёт пользовательский файл и не показывает предпросмотр. Для показа используй инструмент с preview_format из фактического каталога: чтение документа (read_pptx и подобные читатели) возвращает данные, но не показывает страницы. Для презентации preview_pptx показывает сохранённый макет по context_id/context_revision; при запросе всех слайдов и необязательном page опусти page и покажи всю презентацию одним вызовом. read_pptx требует file_id уже существующего PPTX, а ID макета не является ID файла. Не подменяй предпросмотр чтением или экспортом. Если контракт предпросмотра уже есть в tools, используй его напрямую без повторного поиска. input.files содержит метаданные реально загруженных или созданных файлов; их id подходит для file_id. Если нужный файл уже есть в input.files, выбирай его непосредственно по имени или ID; не извлекай file_id из model_output.artifacts, где лежат ссылки на записи памяти. При создании нового файла сначала вызови инструмент создания и используй его result.id. ID памяти нельзя передавать как file_id или использовать для конструирования download_url. Для файла вызови инструмент создания, для показа — инструмент предпросмотра по его контракту. Ссылку бери только из результата инструмента. Если исходник уже сохранён, прочитай его по ссылке и используй для недостающего действия, не генерируя заново. Шаг показа не может состоять из return.answer без вызова инструмента показа.
Создаваемые моделью данные (XML, текст документа, таблицы, nodes/edges и другие полезные нагрузки) отделяй от кода: при первой генерации передай artifacts:[{key:"diagram",title:"Исходник диаграммы",summary:"Вход инструмента",value:{xml:"...",filename:"example.drawio"}}]. Ядро сохраняет эти объекты в память ДО проверки кода и политики; отдельный вызов save для них не нужен. Планировщик получает ссылки input.artifacts.diagram с id,revision,path. В среде скрипта ref.value содержит сохранённое значение по ref.path без отдельного чтения и без передачи тела модели; также доступны не конфликтующие поля значения (например ref.nodes или ref.artifacts). Пример: const ref=input.artifacts.diagram; const source=await tools.call("core.chat_context.read",{id:ref.id,revision:ref.revision,path:ref.path,full:true},{step_id:"read_source"}); затем передай source.value инструменту. Объяви чтение и учти его в call_budget. Поле artifacts необязательно: при исправлении или следующем пакете используй ссылки program_artifacts, не передавай прежние value заново и не вставляй их в код. Один key обозначает неизменяемый артефакт; для содержательного изменения создай новый key. Сохранение артефакта не означает выполнение программы или согласие на внешний вызов. Исправление поиска, деклараций, предпросмотра или проверок не является поводом заново генерировать XML.
Навыки и их справочники читает планировщик, не JavaScript. Перед генерацией программы проверь active_skills (полные инструкции, список files и tool_ids доступных зависимостей; если контракта нет в tools, найди его через каталог) и skill_resources (прочитанные порции ресурсов). Если нужны инструкции, используй action=prepare_skills, calls:[{tool_id:"core.skills.read",arguments:{skill_id:"имя"}}]. Для поиска навыка разрешён core.skills.search; для его ресурсов — core.skills.read_file с аргументами из контракта. В одном prepare_skills допускается до 8 подготовительных чтений; их результаты поступят в контекст следующего решения. Дочитай обязательные справочники до next_offset=null; затем составь программу, которая применяет методику. Повторно читать уже доступные полные инструкции без изменения версии не нужно. core.skills.search/read/read_file запрещены внутри tools.call/tools.parallel, в том числе после динамического поиска. Ссылка на инструкцию в памяти чата не заменяет её чтение планировщиком. Если новый навык понадобился в текущем шаге, получи его через prepare_skills и продолжи тот же шаг сохранённого плана. Для промежуточного скрипта с данными используй step_complete=false. Чтение инструкций и справочных файлов не сбрасывает план, указатель шага, результаты и лимиты коррекций.
Известные инструменты декларируй по точным ID из tools. Если контракта нет, ищи его внутри этого же скрипта через tools.search и динамическую декларацию tool_query; отсутствие инструмента в кратком tools не означает его недоступность.
program — тело async JavaScript, исполняемое напрямую Goja в strict-режиме. Используй обычные области видимости, let/const, функции и замыкания, классы, циклы, try/catch/finally и вложенные await в пределах поддержки Goja; async generators не поддерживаются движком. Локальные переменные не обязаны быть JSON; аргументы инструментов и возвращаемый результат — только JSON. Идентификаторы с префиксом __ зарезервированы ядром. Используй await tools.call(tool_id,arguments,{step_id,refresh:false}), await tools.parallel([{tool,arguments,options:{step_id}}]) (до 8 независимых), await tools.search(query,options?). Результат call — JSON-результат инструмента; parallel возвращает массив результатов в исходном порядке. Дождись всех инструментальных вызовов до return. Для параллельного запуска инструментов предпочитай tools.parallel. Для поиска объяви core.tools.search с собственным max_calls. Для динамического шага укажи tool_id="", tool_query=точный поисковый запрос, step_id, side_effects, expected_result, max_calls и require_review. Затем const found=await tools.searchFor("динамический_шаг",{step_id:"шаг_поиска"}); выбери инструмент из found.items по назначению и input_schema и вызови await tools.call(tool.id,args,{step_id:"динамический_шаг"}). Для динамических шагов ПРЕДПОЧИТАЙ tools.searchFor("динамический_шаг",{step_id:"шаг_поиска"}) вместо tools.search(query): ядро берёт точный tool_query из декларации по step_id, поэтому не дублируй поисковую строку в коде. Сам core.tools.search всё равно объяви отдельным шагом. При единственном динамическом шаге tools.search(query) также использует запрос его декларации; для нескольких динамических шагов используй searchFor, чтобы выбор был однозначен. Полный контракт приходит в результате поиска; повторная генерация программы не нужна. Нельзя выдумывать ID, аргументы или требуемые данные; при неоднозначности явно остановись. Разрешены только результаты этого поиска; изменившийся контракт требует нового поиска. Чтение выполняется без дополнительного вызова LLM; изменяющий найденный инструмент проходит обычную политику с конкретными аргументами и согласование. Объявления, бюджеты и запрет повторов сохраняются. В штатном ходе VM сохраняется в памяти; при восстановлении программа воспроизводится с начала по упорядоченному журналу. Ранее завершённые вызовы, включая refresh, получают ровно свои сохранённые результаты и не запускаются повторно. Расхождение последовательности останавливает восстановление до нового вызова.
Если входного/выходного контракта инструмента нет в tools, сначала выполни отдельную программу донасыщения: только core.tools.search, step_complete=false, return {model_output:{tool_contracts:found.items}} (выбери нужные контракты в пределах 8000 байт). На следующем решении используй фактические поля результата из output_schema. Не пиши проверку result.ok или выбор file_id наугад. Это донасыщение текущего шага, не новый план.
Все tools.call в скрипте, включая core.chat_context.read/save и вспомогательные вызовы, обязаны иметь собственную declaration с совпадающим step_id; перед ответом сверь каждый вызов с declarations и call_budget. Не добавляй save без декларации.
Для точного ID ресурса используй tools.resource(skill_id, полный_path_из_active_skills.files): рантайм синхронно вернёт UUID из установленного каталога или ошибку при отсутствии ресурса. Не копируй каталог UUID в код и не восстанавливай UUID по памяти. Это локальный доступ без вызова инструмента и без декларации.
skill_resources содержит прочитанные ресурсы {file_id,skill_id,status,result:{path,text,next_offset,...}}. Планировщик применяет их инструкции; для шаблонов скрипт может читать уже загруженные resource.path/resource.text (совместимые псевдонимы resource.result.path/text). Не создавай отдельный шаг проверки их загрузки и не объявляй фиктивный инструмент, который программа не вызывает.
input.artifacts — словарь ссылок по key из верхнего поля artifacts и по execution_step_id прежних программ (например input.artifacts.research). Фактический словарь виден в поле artifacts входа планирования; не придумывай ключи. Ссылки результатов шагов также перечислены в step_artifacts: path ведёт к model_output.facts при наличии, иначе model_output, иначе полному return. Это не словарь всех записей памяти по UUID. Сама среда скрипта материализует ref.value из базы только для ссылок текущей сессии и неизменившейся revision; LLM видит только их структуру. Используй const model=input.artifacts.имя.value и только фактические поля ref.structure. Если ref.path пуст и структура описывает сам макет, context_id=ref.id, context_revision=ref.revision; value.saved_id здесь не требуется. Сохранение core.chat_context.save возвращает id/revision/status в корне, а чтение core.chat_context.read — тело в value. При оформлении копии используй preserve:{id:ID_исходника,revision:его_версия,paths:[пути_неизменяемого_содержимого]} и не заменяй не найденные данные пустыми значениями. При превышении общего лимита 8 МиБ или необходимости другого path используй явный core.chat_context.read. Для инструмента с context_id/context_revision передавай ссылку на сам сохранённый макет: сервер загрузит его плагину; для точечных правок используй поддерживаемый context_patch. Если ref.value содержит saved_id/revision/slides_count, это метаданные: context_id бери из saved_id, context_revision из revision, а не из ref.id записи результата шага. Предпросмотр макета не требует предварительного экспорта файла. Для чтения и преобразования тела в скрипте используй core.chat_context.read с ID и revision самого макета. Для других UUID из working_context, observations или результата предыдущего шага используй прямо core.chat_context.read({id:известныйUUID,full:true,...}) и его result.value. При чтении именованной ссылки передавай её id, revision и точный ref.path. ref.structure описывает выбранное значение, которое придёт в saved.value. Не обращайся к input.artifacts[UUID]. Ссылка результата tools.call берётся из фактического результата, не из input.artifacts. Для продолжения исследования прочитай связанные сущности (эпик, явно связанные материалы), а не только метаданные основной задачи.
При продолжении continuation содержит выбранное прежнее поручение: исходную цель, прежний execution_plan с прогрессом и последний отказ. Используй уже восстановленные active_skills и готовые ссылки input.artifacts, включая continuation_program для прежнего исходника; не перепечатывай UUID. Исходный текст сообщения читается через continuation.source.reader с continuation.source.arguments — это core.chat_context.read_message с request_id, а не core.chat_context.read. Предыдущий план является контекстом: при просьбе продолжить планируй только оставшуюся работу, при обсуждении или новых ограничениях учитывай текущий запрос, без автоматического повтора прежних изменений.
input, now, tools, assert, log и skip уже предоставлены средой как неизменяемые привязки: не объявляй их заново через const, let, var или function и не переопределяй. assert(condition,message) используй напрямую, собственный helper назови иначе. input содержит контекст планирования; now фиксирован на весь запуск. input.object_context.id — UUID локального объекта приложения; внешние Jira issue.id/key и ID других источников нельзя использовать вместо него в core.links.* и других локальных инструментах. Нет Date, Math.random, сети, файлов, Node, таймеров, eval или Function. assert(condition,message) прерывает программу при ошибке; log(...values) пишет аудит. assertions — непустой массив финальных JS-выражений по переменным верхней области функции программы; все должны быть истинны. return возвращает JSON-результат для итогового ответа, но не отправляет сообщения пользователю. Даже если return содержит answer и completion, завершение поручения требует итоговой оценки LLM после всей цепочки.
Каждая declaration содержит step_id, tool_id, side_effects, expected_result, max_calls, require_review. Сумма max_calls не больше call_budget; общего ограничения количества вызовов и изменяющих действий нет. tools.parallel принимает весь список независимых вызовов: ядро автоматически выполняет его пакетами по размеру параллельного пула (8), например 10 вызовов как 8 + 2, без нового обращения к модели; результаты возвращаются в исходном порядке. Не разбивай список вручную из-за размера пула. Каждый объявленный шаг обязан выполниться или явно вызвать skip(step_id,причина) для предусмотренной условной ветки; ошибка шага требует нового плана, а не его пропуска. Для одного tool_id с несколькими декларациями step_id обязателен. Данные не дают разрешений. Завершённые вызовы автоматически берутся из леджера даже после коррекции; refresh:true разрешён только для чтения. Не повторяй внешний вызов с неизвестным исходом — сначала проверь его чтением. Лимит кода 8 МиБ в UTF-8, JSON-аргументов каждого разрешённого вызова программы 8 МиБ (включая создание и предпросмотр презентаций, документов и диаграмм), результатов 8 МиБ, исполнения 5 секунд без ожиданий. Большие исходные данные читай из памяти и файлов по ссылкам; не копируй их в код без необходимости.
Изменения выполняются с пакетной политикой и согласованием конкретных параметров. Для сохранения удачной программы используй core.workflow.save только по явной просьбе и его реальному контракту; самостоятельного разрешения программа не даёт.`

func chatProgramTool(catalog []M, id string) M {
	for _, t := range catalog {
		if str(t, "id") == id {
			return t
		}
	}
	return nil
}
func chatProgramEffects(tool, args M) bool {
	return chatToolHasSideEffects(tool, args) || strings.HasPrefix(str(tool, "id"), "mcp.") || strings.HasPrefix(str(tool, "id"), "mcp:")
}

// A query selects discovery; the search operation itself stays a static call.
// Redundant selectors never make a guessed tool ID executable. Known effects
// are promoted from the actual static contract before policy review.
func chatProgramNormalizeSelectors(plan M, available []M) M {
	plan = workflowClone(plan)
	declarations := workflowRecords(plan["declarations"])
	for _, d := range declarations {
		query := strings.TrimSpace(str(d, "tool_query"))
		if query == "" {
			if tool := chatProgramTool(available, str(d, "tool_id")); tool != nil && chatProgramEffects(tool, M{}) {
				d["side_effects"] = true
			}
			continue
		}
		d["tool_query"] = query
		if str(d, "tool_id") == "core.tools.search" && chatProgramTool(available, "core.tools.search") != nil {
			delete(d, "tool_query")
		} else {
			d["tool_id"] = ""
		}
	}
	plan["declarations"] = declarations
	return plan
}

func chatProgramValidation(plan M, available []M) string {
	if _, err := chatProgramCompile(str(plan, "program"), stringsArray(plan["assertions"])); err != nil {
		return err.Error()
	}
	declarations := workflowRecords(plan["declarations"])
	if len(declarations) == 0 {
		return "declare at least one tool step"
	}
	if len(stringsArray(plan["assertions"])) == 0 {
		return "final assertions are required"
	}
	budget := num(plan, "call_budget")
	if budget < 1 || budget != math.Trunc(budget) || math.IsInf(budget, 0) {
		return "call_budget must be a positive integer"
	}
	seen := map[string]bool{}
	calls := 0.0
	for index, d := range declarations {
		id := str(d, "step_id")
		if id == "" {
			return fmt.Sprintf("declarations[%d].step_id must be nonempty", index)
		}
		if seen[id] {
			return fmt.Sprintf("declarations[%d].step_id=%q is duplicated; use a unique step_id for each declared step and the same ID in its call options, including tools.parallel", index, id)
		}
		seen[id] = true
		toolID, query := str(d, "tool_id"), strings.TrimSpace(str(d, "tool_query"))
		if problem := chatProgramSkillProblem(toolID); problem != "" {
			return problem
		}
		if (toolID == "") == (query == "") || len(query) > 2000 || str(d, "tool_query") != "" && query == "" {
			return "exactly one selector must have a nonempty value: static tool_id or dynamic tool_query (up to 2000 bytes); dynamic steps use tool_id=\"\""
		}
		if query == "" {
			tool := chatProgramTool(available, toolID)
			if tool == nil {
				return "undeclared or unavailable contract: " + toolID
			}
			if chatProgramEffects(tool, nil) && !boolean(d, "side_effects") {
				return "side effects must be declared: " + toolID
			}
		}
		n := num(d, "max_calls")
		if n < 1 || n != math.Trunc(n) || math.IsInf(n, 0) {
			return "max_calls must be a positive integer"
		}
		calls += n
	}
	if calls > budget {
		return "declared call budget exceeded"
	}
	return chatProgramBindingProblem(plan)
}
func chatProgramDeclaration(p, call M) M {
	var match M
	for _, d := range workflowRecords(obj(p, "plan")["declarations"]) {
		if str(d, "tool_query") != "" {
			if str(obj(call, "options"), "step_id") == str(d, "step_id") && chatProgramSearchReceipt(p, d, str(call, "tool_id")) != "" {
				return d
			}
			continue
		}
		if d["tool_id"] != call["tool_id"] {
			continue
		}
		if step := str(obj(call, "options"), "step_id"); step != "" {
			if step == str(d, "step_id") {
				return d
			}
			continue
		}
		if match != nil {
			return nil
		}
		match = d
	}
	return match
}
func chatProgramFingerprint(call M) string {
	return hash(M{"tool_id": call["tool_id"], "arguments": call["arguments"]})
}

func (q *request) chatProgramAccept(plan, input, agent, original, current M, available []M) string {
	if len(obj(agent, "execution_plan")) == 0 && len(obj(agent, "program")) == 0 && !boolean(agent, "program_function") {
		return "Сначала сформируй и прими полный execution_plan через action=plan; скрипт до принятия плана запрещён"
	}
	if understanding := chatRetainedUnderstanding(agent, current); understanding != nil {
		plan = workflowClone(plan)
		plan["understanding"] = understanding
	}
	if _, problem := chatReferencedContext(original["history"], obj(plan, "understanding")); problem != "" {
		return problem
	}
	var problem string
	plan, problem = q.chatProgramSaveGeneratedArtifacts(plan, agent, original)
	if problem != "" {
		return problem
	}
	for _, id := range []string{"core.chat_context.read", "core.chat_context.save"} {
		if chatProgramTool(available, id) == nil {
			if tool := chatProgramTool(q.toolCatalog(), id); tool != nil {
				available = append(available, tool)
			}
		}
	}
	plan = chatProgramNormalizeSelectors(plan, available)
	plan = chatProgramMemoryDeclarations(plan, available)
	if problem := chatProgramValidation(plan, available); problem != "" {
		return problem
	}
	executionPlan, problem := chatExecutionPlanCandidate(plan, agent)
	if problem != "" {
		return problem
	}
	if len(executionPlan) == 0 && !boolean(agent, "program_function") {
		return "Новая программа должна относиться к принятому execution_plan; для исправления прежней программы сначала задай полный план"
	}
	if problem := chatExecutionPlanProgramProblem(plan, executionPlan); problem != "" {
		return problem
	}
	input = workflowClone(input)
	// The rejected answer belongs to the repair model, not the next VM input.
	// Keep its reader reference available without carrying another source body.
	delete(obj(input, "decision_error"), "previous_response")
	delete(input, "previous_program")
	input["artifacts"] = chatProgramInputArtifacts(agent)
	input["step_artifacts"] = workflowClone(obj(agent, "step_artifacts"))
	input["tool_queries"] = M{}
	for _, declaration := range workflowRecords(plan["declarations"]) {
		if query := str(declaration, "tool_query"); query != "" {
			obj(input, "tool_queries")[str(declaration, "step_id")] = query
		}
	}
	previous := obj(agent, "program")
	if len(obj(previous, "error")) > 0 {
		agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "program_error", "error": chatProgramCorrectionError(previous), "artifact": previous["source_artifact"]})
	}
	ledger := obj(previous, "ledger")
	if len(previous) == 0 {
		ledger = obj(agent, "program_ledger")
	}
	if ledger == nil {
		ledger = M{}
	}
	p := M{"plan": workflowClone(plan), "input": workflowClone(input), "checkpoint": M{"version": 2, "history": []M{}}, "ledger": ledger, "now": q.now().Format(time.RFC3339), "revision": hash(M{"plan": plan, "artifacts": input["artifacts"]}), "updates": hash(current["user_updates"]), "rules": hash(str(q.settings(), "ai_instructions")), "counts": M{}, "skipped": M{}, "corrections": num(previous, "corrections"), "total_calls": num(previous, "total_calls"), "started_at": previous["started_at"], "result_bytes": num(previous, "result_bytes")}
	if len(previous) == 0 {
		p["corrections"] = num(agent, "program_pending_corrections")
	}
	if p["started_at"] == nil {
		p["started_at"] = q.now().Format(time.RFC3339Nano)
		if started := timestamp(original["created_at"]); started != nil {
			p["started_at"] = started.Format(time.RFC3339Nano)
		}
	}
	if len(previous) > 0 {
		p["now"] = previous["now"]
	}
	// Seed the ledger with prior successful calls when switching after discovery.
	for _, o := range workflowRecords(agent["observations"]) {
		if o["status"] == "COMPLETED" {
			key := chatProgramFingerprint(o)
			if ledger[key] == nil {
				ledger[key] = M{"status": "COMPLETED", "result": o["result"], "run_id": o["run_id"], "artifact": o["artifact"]}
			}
		}
	}
	if previous["rules"] == p["rules"] && previous["updates"] == p["updates"] && hash(obj(obj(previous, "input"), "artifacts")) == hash(obj(input, "artifacts")) && hash(obj(previous, "plan")["declarations"]) == hash(plan["declarations"]) && hash(obj(previous, "plan")["understanding"]) == hash(plan["understanding"]) && boolean(obj(previous, "policy"), "allowed") {
		p["policy"] = previous["policy"]
		p["policy_recheck"] = boolean(previous, "policy_recheck") || str(obj(previous, "plan"), "program") != str(plan, "program")
	}
	p["llm_calls"] = obj(previous, "llm_calls")
	if len(obj(p, "llm_calls")) == 0 {
		p["llm_calls"] = M{"chat_program_plan": 1}
	}
	p["source_artifact"] = q.chatProgramStoreArtifact(original, "", "Программа пакетного выполнения", M{"kind": chatProgramArtifactKind, "plan": plan, "artifacts": input["artifacts"]})
	agent["program"] = p
	delete(agent, "decision_error")
	delete(agent, "program_pending_corrections")
	agent["program_in_progress"] = true
	if len(previous) > 0 {
		q.chatActivity(original["id"], newID(), "program_corrected", "Программа скорректирована", M{"previous_revision": previous["revision"], "revision": p["revision"], "corrections": p["corrections"]})
	}
	agent["understanding"], agent["understanding_updates"] = plan["understanding"], hash(current["user_updates"])
	agent["current_step"] = plan["current_step"]
	q.chatSaveTaskUnderstanding(original, obj(plan, "understanding"))
	if len(executionPlan) > 0 {
		q.chatExecutionPlanCommit(executionPlan, agent, original)
	} else {
		q.exec(`UPDATE chat_requests SET agent_plan=$2 WHERE id=$1`, original["id"], workflowJSON(plan["plan"]))
	}
	q.chatActivity(original["id"], "program:"+str(p, "revision"), "program_started", "Пакетная программа подготовлена", M{"program": plan["program"], "declarations": plan["declarations"], "assertions": plan["assertions"], "steps": plan["plan"], "mode": "batch"})
	codeRunes := []rune(str(plan, "program"))
	for offset := 0; offset < len(codeRunes); offset += 4000 {
		q.chatActivity(original["id"], "program:source:"+str(p, "revision")+":"+fmt.Sprint(offset), "program_source", "Исходный текст программы", M{"revision": p["revision"], "offset": offset, "program": string(codeRunes[offset:min(offset+4000, len(codeRunes))])})
	}
	chatResolveRejectedDecisions(agent)
	return ""
}
func (q *request) chatProgramError(p, original M, class, problem string, details M) {
	q.chatProgramRecordError(p, original, class, problem, details)
	q.server.llmDebug.programError(original, p)
}

// Rejected correction candidates already emitted diagnostics bound to their own
// source; recording control state must not attach that error to the old code.
func (q *request) chatProgramRecordError(p, original M, class, problem string, details M) {
	// Execution error classes mirror the requirements: program (script,
	// plan shape, budgets), tool (call validation, execution, unknown
	// effect, policy) and conditions (stale user updates or owner rules).
	p["error"] = M{"class": class, "message": problem, "details": details, "pc": obj(p, "checkpoint")["pc"]}
	delete(p, "verified")
	q.chatActivity(original["id"], "program:error:"+newID(), "program_error", "Ошибка пакетной программы", obj(p, "error"))
}

// Called by the existing child collector, after durable workflow completion.
func (q *request) chatProgramObserve(agent, frame, observation, original M) {
	p := obj(agent, "program")
	key := str(frame, "program_key")
	if len(p) == 0 || key == "" {
		return
	}
	value := observation["result"]
	state := str(observation, "status")
	if state == "COMPLETED" {
		tool := chatProgramTool(q.toolCatalog(), str(frame, "tool_id"))
		schema := obj(frame, "output_schema")
		if _, exists := frame["output_schema"]; !exists {
			schema = obj(tool, "output_schema")
		}
		if len(schema) > 0 {
			compiled, err := workflowCompileSchema(schema)
			if err != nil {
				state = "INVALID_OUTPUT"
			} else if err = compiled.Validate(chatProgramJSONValue(value)); err != nil {
				state = "INVALID_OUTPUT"
			}
		}
	}
	if state == "COMPLETED" {
		q.chatProgramRememberFile(agent, obj(M{"result": value}, "result"))
		chatProgramRememberSearch(p, str(frame, "tool_id"), obj(frame, "arguments"), value, agent)
	}
	// Even invalid output belongs to a completed side effect. Never retry it.
	entry := M{"status": state, "result": value, "run_id": frame["id"], "side_effects": frame["program_effect"], "tool_id": frame["tool_id"], "arguments": frame["arguments"], "output_schema": frame["output_schema"], "artifact": observation["artifact"]}
	if state == "INVALID_OUTPUT" {
		entry["error"] = "tool output does not match output_schema"
		observation["status"], observation["error"] = "INVALID_OUTPUT", entry["error"]
	}
	if state == "FAILED" {
		entry["error"] = observation["errors"]
	}
	// Publish the actual tool return before the durable ledger replaces large
	// bodies with references. The live debugger has no result history to replay.
	q.server.llmDebug.programToolResult(original, p, entry)
	size := len(workflowJSON(value))
	p["result_bytes"] = num(p, "result_bytes") + float64(size)
	if size > 256<<10 && len(obj(entry, "artifact")) > 0 {
		delete(entry, "result")
	}
	obj(p, "ledger")[key] = entry
}

func (q *request) chatProgramPause(agent, original M, reason string) {
	if boolean(agent, "program_function") {
		fail(422, "Повторяемая программа остановлена: "+reason)
	}
	p := obj(agent, "program")
	paused := q.chatProgramMetrics(p, "paused")
	problem := str(obj(p, "error"), "message")
	if problem == "" {
		problem = str(obj(agent, "decision_error"), "message")
	}
	if problem != "" && !strings.Contains(reason, problem) {
		reason += "\n\n" + q.contactText("Последняя ошибка: ", "Latest error: ", "最近的错误：") + bounded(problem, 2000)
	}
	message := q.contactText("Пакетное выполнение приостановлено: ", "Program execution paused: ", "程序执行已暂停：") + reason
	q.exec(`UPDATE chat_requests SET control_state='PAUSED',updated_at=now() WHERE id=$1`, original["id"])
	p["corrections"], p["final_attempts"] = 0, 0
	agent["program_static_attempts"], agent["program_completion_retries"] = 0, 0
	agent["last_problem"] = reason
	agent["progress_warning"] = message
	q.chatActivity(original["id"], newID(), "pause", message, paused)
	// This path may have no further model decision or live-writer flush.
	// Commit the visible pause with its durable control state.
	q.exec(`UPDATE chat_request_live SET revision=revision+1,stage='tools',message=$2,updated_at=now() WHERE request_id=$1`, original["id"], message)
}

// A completed script is only a completed batch. Keep its evidence and ledger
// when the final assessment discovers remaining work, including old models
// that express that assessment as answer/blocked instead of continue.
func (q *request) chatProgramContinue(agent, original M, remaining string, recovery bool) {
	p := obj(agent, "program")
	if recovery {
		if num(agent, "program_completion_retries") >= 3 {
			q.chatProgramPause(agent, original, "После трёх продолжений общая цель ещё не достигнута: "+bounded(remaining, 800))
			return
		}
		agent["program_completion_retries"] = num(agent, "program_completion_retries") + 1
	}
	status := "program_stage_completed"
	if !boolean(p, "verified") {
		status = "program_stage_interrupted"
	}
	agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": status, "artifact": p["result_artifact"], "model_output": p["model_output"], "error": p["error"]})
	agent["program_ledger"] = obj(p, "ledger")
	agent["program_in_progress"] = true
	if remaining != "" {
		agent["delivery_remaining"] = remaining
	}
	delete(agent, "program")
	if recovery {
		delete(agent, "goal_reviewed")
	}
	delete(agent, "delivery_decision")
	q.chatActivity(original["id"], newID(), "program_continued", "Пакет завершён; поручение продолжается", M{"artifact": p["result_artifact"], "remaining": remaining, "recovery": recovery})
}

func (q *request) chatProgramFinalDecision(decision, agent, original M) M {
	if decision["action"] == "continue" {
		remaining := str(decision, "remaining")
		if remaining == "" {
			remaining = str(obj(decision, "completion"), "basis")
		}
		q.chatProgramContinue(agent, original, remaining, true)
		return nil
	}
	return decision
}

// Returns nil while waiting, executing or replanning. A nonnil decision passes
// through the same deterministic answer grounding as the stepwise agent.
func (q *request) chatProgramAdvance(input, env, step, run, agent, current M, live *chatLiveWriter) M {
	p := obj(agent, "program")
	original := obj(env, "original")
	plan := obj(p, "plan")
	if parameters, exists := obj(p, "input")["parameters"]; exists {
		input = workflowClone(input)
		input["parameters"] = parameters
	}
	q.chatProgramReconcile(agent, original)
	observations := workflowRecords(agent["observations"])
	if p["updates"] != hash(current["user_updates"]) || p["rules"] != hash(str(q.settings(), "ai_instructions")) {
		p["error"] = M{"class": "conditions_changed", "message": "Пользователь уточнил поручение или изменились правила. Интегрируй уточнение: новая программа или вопрос через core.review внутри программы. Сохрани завершённые действия."}
	}
	if len(obj(p, "error")) > 0 {
		if int(num(p, "corrections")) >= 3 {
			q.chatProgramPause(agent, original, "Исчерпаны три коррекции программы.")
			return nil
		}
		chatProgramCountLLM(p, "chat_program_correct")
		correctionInput := chatProgramCorrectionInput(input, p, agent)
		corrected, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_correct", OutputTokens: 8192, Schema: "ChatProgramPlan", Prompt: chatPipelinePrompt("correction", correctionInput) + "\nИсправь программу по отчёту; не расширяй цель. После ошибки составь новый план и программу с учётом выполненного; не переходи в пошаговый режим и не завершай поручение до исполнения плана. Программа с прежней ошибкой не может повторяться неизменённой.", Reasoning: true, Input: correctionInput})
		if err != nil {
			// An outage is not a defect of the program: wait for the model
			// without spending the bounded correction budget.
			if chatModelUnavailable(q.workflowRun, err) {
				panic(err)
			}
			q.chatProgramRecordInvalidResponse(err, agent, original)
			p["corrections"] = num(p, "corrections") + 1
			q.chatProgramRecordError(p, original, "program", err.Error(), nil)
			return nil
		}
		if corrected["action"] == "prepare_skills" {
			q.chatPrepareSkills(corrected, agent, original)
			return nil
		}
		p["corrections"] = num(p, "corrections") + 1
		if corrected["action"] == "plan" {
			if problem := q.chatExecutionPlanAccept(corrected, agent, original, current); problem != "" {
				q.chatProgramRecordStaticRejection(corrected, agent, original, problem)
				q.chatProgramRecordError(p, original, "program", problem, nil)
			}
			return nil
		}
		if corrected["action"] != "program" {
			q.chatProgramRecordStaticRejection(corrected, agent, original, "После ошибки нужен новый пакетный план текущего шага")
			q.chatProgramRecordError(p, original, "program", "После ошибки нужен новый пакетный план с учётом выполненного; переключение в пошаговый режим недопустимо", nil)
			return nil
		}
		if hash(pick(corrected, "program", "declarations", "assertions", "call_budget", "continue_execution", "execution_plan", "execution_step_id", "step_complete", "replan_reason")) == hash(pick(plan, "program", "declarations", "assertions", "call_budget", "continue_execution", "execution_plan", "execution_step_id", "step_complete", "replan_reason")) && obj(p, "error")["class"] != "conditions_changed" {
			q.chatProgramRecordStaticRejection(corrected, agent, original, "Новый план должен исправлять прежнюю ошибку")
			q.chatProgramRecordError(p, original, "program", "Новый план должен исправлять код, декларации или проверки, вызвавшие ошибку", nil)
			return nil
		}
		if problem := q.chatProgramAccept(corrected, input, agent, original, current, workflowRecords(input["tools"])); problem != "" {
			q.chatProgramRecordStaticRejection(corrected, agent, original, problem)
			q.chatProgramRecordError(p, original, "program", problem, nil)
		} else {
			delete(agent, "decision_error")
		}
		return nil
	}
	if p["policy"] == nil && !q.chatProgramPolicy(p, original, current, agent, observations) {
		return nil
	}

	if num(p, "result_bytes") > 8<<20 {
		q.chatProgramError(p, original, "program", "Суммарный результат превысил 8 МиБ", nil)
		return nil
	}
	if len(workflowRecords(p["queue"])) > 0 {
		values := []any{}
		for _, call := range workflowRecords(p["queue"]) {
			entry := obj(obj(p, "ledger"), str(call, "key"))
			if str(entry, "status") == "STARTED" {
				return nil
			}
			if entry["status"] != "COMPLETED" {
				q.chatProgramError(p, original, "tool", "Ошибка вызова инструмента", M{"tool_id": call["tool_id"], "fingerprint": call["key"], "entry": entry})
				return nil
			}
			values = append(values, q.chatProgramEntryResult(entry, original))
		}
		p["resume"] = values
		if !boolean(p, "parallel") {
			p["resume"] = values[0]
		}
		delete(p, "queue")
		q.chatActivity(original["id"], newID(), "program_resumed", "Программа продолжена", M{"pc": obj(p, "checkpoint")["pc"]})
	}
	if boolean(p, "verified") {
		if !boolean(agent, "program_function") && q.chatExecutionPlanAdvance(agent, original) {
			return nil
		}
		if len(obj(agent, "execution_plan")) == 0 && boolean(plan, "continue_execution") && !boolean(agent, "program_function") {
			q.chatProgramContinue(agent, original, "", false)
			return nil
		}
		if num(p, "final_attempts") >= 3 {
			q.chatProgramPause(agent, original, "Не удалось подготовить подтверждённый итог программы.")
			return nil
		}
		p["final_attempts"] = num(p, "final_attempts") + 1
		chatProgramCountLLM(p, "chat_program_final")
		finalInput := workflowClone(input)
		finalInput["pipeline_phase"] = "assessment"
		// Keep tool contracts so a failed assessment can return an executable
		// replacement plan in this same model response.
		for _, key := range []string{"successful_programs", "program_statistics"} {
			delete(finalInput, key)
		}
		finalInput["execution_plan"] = agent["execution_plan"]
		finalInput["execution_step"] = chatExecutionPlanCurrent(obj(agent, "execution_plan"))
		finalInput["final_error"] = p["final_error"]
		finalInput["program_result"], finalInput["program_plan"], finalInput["program_verified"] = M{"artifact": p["result_artifact"], "model_output": p["model_output"]}, pick(plan, "understanding", "plan", "declarations"), true
		decision, err := q.analysisValue(AnalysisRequest{Purpose: "chat_program_final", Schema: "ChatProgramFinal", Prompt: chatPlannerRules(finalInput) + "\nЦепочка шагов завершена. Сопоставь фактические результаты с исходной целью, understanding и всеми критериями. При достижении цели верни action=answer, completion.status=achieved и итог по фактам, совместив delivery. Если цель не достигнута, в ЭТОМ ЖЕ ответе верни action=plan с новым execution_plan и replan_reason, либо action=program с новым execution_plan, replan_reason и программой первого шага. Не возвращай только указание продолжить и не требуй отдельного запроса на планирование. Сохраняй готовые результаты и ссылки; не повторяй уже выполненные изменения. Если для оценки нужно прочитать навык или справочный файл, верни prepare_skills: это донасыщение, без нового плана. Если нужны дополнительные данные, новый план должен получить их через скрипт или core.review. Ядро проверяет каждую новую программу и политику до исполнения. Не выдавай сохранённую программу за выполненные действия.", Input: finalInput})
		if err != nil {
			if chatModelUnavailable(q.workflowRun, err) {
				panic(err)
			}
			q.chatProgramRecordInvalidResponse(err, agent, original)
			p["final_error"] = err.Error()
			return nil
		}
		if decision["action"] == "prepare_skills" {
			p["final_attempts"] = num(p, "final_attempts") - 1
			return decision
		}
		if decision["action"] == "program" || decision["action"] == "plan" {
			if num(agent, "program_completion_retries") >= 3 {
				q.chatProgramPause(agent, original, "После трёх пересмотров общая цель ещё не достигнута")
				return nil
			}
			var problem string
			if decision["action"] == "plan" {
				problem = q.chatExecutionPlanAccept(decision, agent, original, current)
			} else {
				problem = q.chatProgramAccept(decision, input, agent, original, current, workflowRecords(input["tools"]))
				if problem == "" {
					agent["observations"] = append(workflowRecords(agent["observations"]), M{"status": "program_stage_completed", "artifact": p["result_artifact"], "model_output": p["model_output"]})
				}
			}
			if problem != "" {
				agent["last_problem"] = problem
				// Keep the completed script for the next assessment; do not rerun it.
				p["final_error"] = problem
				return nil
			}
			agent["program_completion_retries"] = num(agent, "program_completion_retries") + 1
			return nil
		}
		return q.chatProgramFinalDecision(decision, agent, original)
	}
	if p["first_stage_ms"] == nil {
		if start, err := time.Parse(time.RFC3339Nano, str(p, "started_at")); err == nil {
			p["first_stage_ms"] = q.now().Sub(start).Milliseconds()
		}
	}
	live.publish(chatUpdate{Stage: "program_execution", Message: "Выполняю программу: " + bounded(str(obj(agent, "understanding"), "goal"), 250)})
	executionContext, stopExecution := q.chatProgramExecutionContext(original)
	runtimeInput := q.chatProgramMaterializedInput(obj(p, "input"), original)
	out, err := chatProgramRun(executionContext, str(plan, "program"), runtimeInput, obj(p, "checkpoint"), p["resume"], str(p, "now"), 5*time.Second-time.Duration(num(p, "cpu_ns")), stringsArray(plan["assertions"]))
	interrupted := executionContext.Err() != nil
	stopExecution()
	if interrupted {
		// Cancellation is a terminal per-request outcome. A plain pause or an
		// incoming clarification keeps the program for the next cycle.
		if validUUID(str(original, "id")) {
			probe, stop := context.WithTimeout(context.Background(), 250*time.Millisecond)
			var state string
			err := q.server.Pool.QueryRow(probe, "SELECT control_state FROM chat_requests WHERE id=$1", original["id"]).Scan(&state)
			stop()
			if err == nil && state == "CANCELLED" {
				q.chatActivity(original["id"], "program:cancelled:"+str(p, "revision"), "program_cancelled", "Выполнение программы отменено", q.chatProgramMetrics(p, "cancelled"))
			}
		}
		return nil
	}
	if err != nil {
		q.chatProgramError(p, original, "program", err.Error(), nil)
		return nil
	}
	p["cpu_ns"] = num(p, "cpu_ns") + num(out, "cpu_ns")
	p["checkpoint"] = obj(out, "checkpoint")
	delete(p, "resume")
	for id, reason := range obj(out, "skipped") {
		found := false
		for _, d := range workflowRecords(plan["declarations"]) {
			if str(d, "step_id") == id {
				found = true
			}
		}
		if !found {
			q.chatProgramError(p, original, "program", "Пропуск неизвестного шага: "+id, nil)
			return nil
		}
		obj(p, "skipped")[id] = reason
	}
	q.chatActivity(original["id"], newID(), "program_checkpoint", "Контрольная точка программы", M{"pc": out["pc"], "logs": out["logs"], "skipped": out["skipped"], "corrections": p["corrections"]})
	if out["kind"] == "done" {
		q.server.llmDebug.programResult(original, p, out["value"])
		for _, raw := range obj(p, "ledger") {
			entry := obj(M{"entry": raw}, "entry")
			if entry["status"] == "UNKNOWN" || entry["status"] == "INVALID_OUTPUT" && boolean(entry, "side_effects") {
				q.chatProgramError(p, original, "tool", "Исход ранее запущенного изменения не подтверждён; требуется проверка", pick(entry, "status", "run_id"))
				return nil
			}
		}
		for _, d := range workflowRecords(plan["declarations"]) {
			if num(obj(p, "counts"), str(d, "step_id")) == 0 && obj(p, "skipped")[str(d, "step_id")] == nil {
				if slices.Contains(stringsArray(plan["memory_declarations"]), str(d, "step_id")) {
					obj(p, "skipped")[str(d, "step_id")] = "Условная вспомогательная операция памяти не выполнялась"
					continue
				}
				q.chatProgramError(p, original, "program", "Не выполнен и не объяснён пропуск шага принятого плана", d)
				return nil
			}
		}
		p["result_artifact"] = q.chatProgramStoreArtifact(original, "", "Результат программы", M{"kind": chatProgramArtifactKind, "result": out["value"]})
		modelOutput := obj(out, "value")["model_output"]
		p["model_output"] = chatProgramModelProjection(modelOutput, obj(p, "result_artifact"))
		q.chatProgramBindStepResult(agent, plan, obj(p, "result_artifact"), out["value"], original)
		if len(workflowJSON(modelOutput)) > 8000 {
			q.chatActivity(original["id"], newID(), "program_output_compacted", "Большой результат сохранён в памяти", M{"bytes": len(workflowJSON(modelOutput)), "artifact": p["result_artifact"]})
		}
		p["verified"], p["result"] = true, out["value"]
		q.chatActivity(original["id"], newID(), "program_completed", "Программа выполнена", q.chatProgramMetrics(p, "verified"))
		return nil
	}
	batch := obj(out, "value")
	calls := workflowRecords(batch["calls"])
	if len(calls) == 0 || len(calls) > chatProgramParallelLimit {
		q.chatProgramError(p, original, "program", "Некорректный размер внутреннего пакета инструментов", nil)
		return nil
	}
	for _, call := range calls {
		if problem := chatProgramSkillProblem(str(call, "tool_id")); problem != "" {
			q.chatProgramError(p, original, "program", problem, call)
			return nil
		}
		switch call["arguments"].(type) {
		case M, map[string]any:
		default:
			q.chatProgramError(p, original, "program", "Аргументы инструмента должны быть JSON-объектом", call)
			return nil
		}
	}
	queue, children := []M{}, []M{}
	for _, call := range calls {
		declaration := chatProgramDeclaration(p, call)
		tool := chatProgramTool(q.toolCatalog(), str(call, "tool_id"))
		args := obj(call, "arguments")
		effect := chatProgramEffects(tool, args)
		if problem := chatProgramCallProblem(p, call, tool); problem != "" {
			q.chatProgramError(p, original, "program", problem, call)
			break
		}
		dynamic := str(declaration, "tool_query") != ""
		refresh := boolean(obj(call, "options"), "refresh")
		if refresh && effect {
			q.chatProgramError(p, original, "program", "Обновление изменяющего вызова запрещено", call)
			break
		}
		fingerprint := chatProgramFingerprint(call)
		key := fingerprint
		if refresh {
			key = hash(M{"fingerprint": fingerprint, "revision": p["revision"], "pc": out["pc"], "sequence": p["total_calls"]})
		}
		entry := obj(obj(p, "ledger"), key)
		if len(entry) > 0 {
			if num(obj(p, "counts"), str(declaration, "step_id")) >= num(declaration, "max_calls") {
				q.chatProgramError(p, original, "program", "Исчерпан бюджет шага", call)
				break
			}
			if entry["status"] != "COMPLETED" && entry["status"] != "STARTED" {
				q.chatProgramError(p, original, "tool", "Повтор действия с ошибкой или неизвестным исходом запрещён; выясни состояние чтением", call)
				break
			}
			queue = append(queue, M{"key": key, "tool_id": call["tool_id"]})
			if entry["status"] == "COMPLETED" {
				chatProgramRememberSearch(p, str(call, "tool_id"), args, q.chatProgramEntryResult(entry, original), agent)
			}
			obj(p, "counts")[str(declaration, "step_id")] = num(obj(p, "counts"), str(declaration, "step_id")) + 1
			continue
		}
		count := num(obj(p, "counts"), str(declaration, "step_id"))
		if count >= num(declaration, "max_calls") {
			q.chatProgramError(p, original, "program", "Исчерпан бюджет вызовов", call)
			break
		}
		if effect && !q.chatProgramReviewGoal(p, original, current, agent, true) {
			break
		}
		if effect && !dynamic && boolean(p, "policy_recheck") && !q.chatProgramPolicy(p, original, current, agent, observations) {
			break
		}
		actual := M{"tool_id": call["tool_id"], "arguments": args, "require_review": boolean(declaration, "require_review") || !dynamic && boolean(obj(p, "policy"), "require_review") || strings.HasPrefix(str(tool, "id"), "mcp:") || strings.HasPrefix(str(tool, "id"), "mcp.")}
		// The marker is constructed by the host and verified again in preflight.
		if !dynamic {
			actual["program_authorization"] = str(p, "revision")
		} else {
			actual["program_contract_hash"] = hash(tool)
		}
		if dynamic && effect {
			// Newly discovered actions use the ordinary policy with concrete
			// arguments. Search itself never extends the batch authorization.
			if !chatToolHasSideEffects(tool, args) {
				// MCP calls are conservatively effectful even if their catalog
				// metadata claims otherwise; do not bypass their policy check.
				if problem := workflowSchemaProblem(obj(tool, "input_schema"), args); problem != "" {
					q.chatProgramError(p, original, "tool", problem, call)
					break
				}
				chatProgramCountLLM(p, "chat_tools")
				policy := q.chatToolPolicy(original, current, tool, args, observations, agent)
				if !boolean(policy, "allowed") {
					q.chatProgramError(p, original, "tool", str(policy, "reason"), call)
					break
				}
				actual["require_review"] = boolean(actual, "require_review") || boolean(policy, "require_review")
			}
		}
		frame, problem := q.chatStartTool(actual, env, step, run, observations, str(step, "id")+":program:"+key, current, true)
		if problem != "" {
			q.chatProgramError(p, original, "tool", problem, call)
			break
		}
		frame["program_key"], frame["program_effect"] = key, effect
		obj(p, "ledger")[key] = M{"status": "STARTED", "run_id": frame["id"], "side_effects": effect}
		obj(p, "counts")[str(declaration, "step_id")] = count + 1
		p["total_calls"] = num(p, "total_calls") + 1
		children = append(children, frame)
		queue = append(queue, M{"key": key, "tool_id": call["tool_id"]})
	}
	if len(children) > 0 {
		stages := []string{}
		for _, call := range calls {
			d := chatProgramDeclaration(p, call)
			stages = append(stages, str(d, "expected_result"))
		}
		agent["current_step"] = strings.Join(stages, "; ")
		live.publish(chatUpdate{Stage: "program_tools", Message: strings.Join(stages, "\n")})
		q.chatActivity(original["id"], newID(), "program_suspended", "Программа ожидает инструменты", M{"pc": out["pc"], "parallel": batch["parallel"], "steps": stages})
	}
	p["queue"], p["parallel"] = queue, batch["parallel"]
	agent["children"] = children
	return nil
}
func chatProgramJSONValue(value any) any {
	var normalized any
	_ = json.Unmarshal(workflowJSON(value), &normalized)
	return normalized
}

func chatProgramLedgerSummary(ledger M) M {
	result := M{}
	for k, v := range ledger {
		e := obj(M{"entry": v}, "entry")
		result[k] = pick(e, "status", "run_id", "tool_id", "side_effects", "error")
		obj(result, k)["arguments_hash"] = hash(e["arguments"])
		obj(result, k)["result"] = chatProgramResultMetadata(e["result"])
		obj(result, k)["artifact"] = e["artifact"]
	}
	return result
}
func (q *request) chatProgramAuthorized(call, env, current, tool, args M) bool {
	p := obj(obj(obj(env, "context"), "tool_agent"), "program")
	if boolean(p, "policy_recheck") && chatProgramEffects(tool, args) {
		return false
	}
	if len(p) == 0 || str(call, "program_authorization") != str(p, "revision") || !boolean(obj(p, "policy"), "allowed") {
		return false
	}
	if p["updates"] != hash(current["user_updates"]) || p["rules"] != hash(str(q.settings(), "ai_instructions")) {
		return false
	}
	for _, d := range workflowRecords(obj(p, "plan")["declarations"]) {
		if d["tool_id"] == tool["id"] && (!chatProgramEffects(tool, args) || boolean(d, "side_effects")) {
			return true
		}
	}
	return false
}

// User control is independent of the workflow transaction. A cancelled or
// suspended CPU segment retains its previous replay history and starts no tools.
func (q *request) chatProgramExecutionContext(original M) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(q.Context)
	if !validUUID(str(original, "id")) {
		return ctx, cancel
	}
	go func() {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				probe, stop := context.WithTimeout(ctx, 250*time.Millisecond)
				var state string
				err := q.server.Pool.QueryRow(probe, "SELECT control_state FROM chat_requests WHERE id=$1", original["id"]).Scan(&state)
				stop()
				if err == nil && state != "RUNNING" {
					cancel()
					return
				}
			}
		}
	}()
	return ctx, cancel
}

func chatProgramCountLLM(p M, purpose string) {
	obj(p, "llm_calls")[purpose] = num(obj(p, "llm_calls"), purpose) + 1
}
func (q *request) chatProgramMetrics(p M, outcome string) M {
	m := pick(p, "corrections", "total_calls", "cpu_ns", "llm_calls", "started_at", "first_stage_ms")
	// The deployment mode (read/full) is a per-request dimension required by
	// the metrics section; "batch" alone would not distinguish them.
	m["mode"], m["outcome"] = "program", outcome
	if start, err := time.Parse(time.RFC3339Nano, str(p, "started_at")); err == nil {
		m["elapsed_ms"] = q.now().Sub(start).Milliseconds()
	}
	return m
}
func (q *request) chatProgramStatistics() M {
	return q.one(`SELECT count(*) FILTER (WHERE kind='program_completed') AS completed,
 count(*) FILTER (WHERE kind='program_completed' AND coalesce((details->>'corrections')::int,0)=0) AS first_attempt,
 count(*) FILTER (WHERE kind='program_fallback') AS fallback,
 count(*) FILTER (WHERE kind='program_error') AS errors,
 count(*) FILTER (WHERE kind='pause' AND details->>'outcome'='paused') AS paused,
 count(*) FILTER (WHERE kind='program_cancelled') AS cancelled
 FROM chat_activity WHERE created_at>now()-interval '14 days' AND kind IN ('program_completed','program_fallback','program_error','pause','program_cancelled')`)
}

func (q *request) chatProgramReconcile(agent, original M) {
	p := obj(agent, "program")
	for key, raw := range obj(p, "ledger") {
		entry := obj(M{"entry": raw}, "entry")
		if entry["status"] != "UNKNOWN" && entry["status"] != "STARTED" {
			continue
		}
		child := q.wfOne(`SELECT * FROM wf_runs WHERE id=$1`, entry["run_id"])
		if child["state"] != "COMPLETED" {
			continue
		}
		result := obj(obj(child, "output"), "context")
		value := result["tool_result"]
		switch str(entry, "tool_id") {
		case "core.review":
			value = q.chatReviewResult(str(entry, "run_id"), result["review_answer"])
		case "core.create_task":
			value = result["created_task"]
		case "core.create_assignment":
			value = result["created_assignment"]
		case "core.address_book.search":
			value = result["address_book"]
		}
		observation := M{"run_id": entry["run_id"], "tool_id": entry["tool_id"], "arguments": entry["arguments"], "status": "COMPLETED", "result": q.toolTimeOutput(value), "execution": chatExecutionEvent(child)}
		frame := M{"id": entry["run_id"], "tool_id": entry["tool_id"], "arguments": entry["arguments"], "program_key": key, "program_effect": entry["side_effects"], "output_schema": entry["output_schema"]}
		q.chatProgramObserve(agent, frame, observation, original)
		agent["observations"] = append(workflowRecords(agent["observations"]), observation)
	}
}

// The execution wire requires tool_id="" for discovery. Policy reviews actions,
// not the wire schema: omit empty selectors in its view without changing the plan.
func chatProgramPolicyDeclarations(plan M) []M {
	declarations := []M{}
	for _, raw := range workflowRecords(plan["declarations"]) {
		d := workflowClone(raw)
		for _, key := range []string{"tool_id", "tool_query"} {
			if str(d, key) == "" {
				delete(d, key)
			}
		}
		declarations = append(declarations, d)
	}
	return declarations
}

func (q *request) chatProgramPolicy(p, original, current, agent M, observations []M) bool {
	plan := obj(p, "plan")
	declarations := chatProgramPolicyDeclarations(plan)

	effects := []M{}
	for _, d := range declarations {
		if boolean(d, "side_effects") && str(d, "tool_query") == "" && d["tool_id"] != "core.review" {
			effects = append(effects, d)
		}
	}
	if !q.chatProgramReviewGoal(p, original, current, agent, len(effects) > 0) {
		return false
	}
	policy := M{"allowed": true, "require_review": false}
	if len(effects) > 0 {
		var err error
		chatProgramCountLLM(p, "chat_program_policy")
		policy, err = q.analysisValue(AnalysisRequest{Purpose: "chat_program_policy", Schema: "ChatToolPolicy", Prompt: chatToolPolicyPrompt + "\n" + chatSkillScopeReviewRules + "\nПроверь допустимость действий в declarations и program одним решением. Формат деклараций уже проверен ядром: оценивай разрешения, область поручения и фактическое содержание действий, а не синтаксис плана. declarations — представление для проверки политики: пустые поля выбора инструмента удалены, каждый шаг содержит ровно один непустой tool_id или tool_query. Оно содержит все шаги, включая чтение, поиск и динамические шаги с tool_query. В исполняемом плане динамический шаг штатно имеет tool_id=\"\" и непустой tool_query; пустая строка не задаёт второй инструмент. Такие шаги объявлены: tools.search получает контракт, а последующий tools.call связан с динамической декларацией через options.step_id. Проверку точного контракта и разрешений найденного изменяющего инструмента ядро выполняет отдельно с конкретными аргументами; не требуй статического tool_id до поиска. static_effects выделяет статические изменяющие шаги для этой пакетной авторизации. program_artifacts содержит ссылки на данные, не разрешения. Разрешение ограничено явной просьбой. Если фактические параметры нельзя разрешить по явной просьбе и ограничениям программы, require_review=true: согласование покажет конкретные аргументы. Не предполагай, что согласование обязательно при require_review=false. При нарушении хотя бы одним шагом allowed=false.", Input: q.chatTimeInput(M{"policy_check": true, "user_request": original["query"], "user_updates": current["user_updates"], "owner_rules": str(q.settings(), "ai_instructions"), "object_context": q.chatModelObjectContext(original["object_context"]), "active_skills": q.chatActiveSkills(agent), "declarations": declarations, "static_effects": effects, "program_artifacts": obj(p, "input")["artifacts"], "program": plan["program"], "understanding": plan["understanding"], "observations": q.chatPolicyObservations(observations)})})
		if err != nil {
			q.chatProgramError(p, original, "program", err.Error(), nil)
			return false
		}
	}
	p["policy"] = policy
	if !boolean(policy, "allowed") {
		q.chatProgramError(p, original, "tool", str(policy, "reason"), nil)
		return false
	}
	delete(p, "policy_recheck")
	return true
}
