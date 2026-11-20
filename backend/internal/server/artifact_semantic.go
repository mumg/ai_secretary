package server

import (
	"fmt"
	"mime"
	"path/filepath"
	"regexp"
	"strings"
)

const artifactSemanticPlanPrompt = `Составь смысловой план выполнения поручения. Верни goal и steps; у каждого шага только kind (llm или tool) и goal.
LLM создаёт, изменяет и анализирует содержание, оценивает результаты. Любая адресная правка текста, координат или размеров сохранённого макета — LLM-шаг с выдачей исправленного содержимого. Не планируй tool «применить правку»: исполнитель не передаёт придуманные параметры правки. Инструмент выполняет только свою автоматическую обработку (например, инспекцию или раскладку). Один tool-шаг выполняет одно действие: не объединяй сборку, чтение и показ в одном goal. Оценка и решение об исправлении — отдельный LLM-шаг. Чередование произвольное и определяется поручением и применимым навыком.
В available_actions перечислены доступные автоматические действия. Учитывай их назначение: просмотр не исправляет содержание, экспорт не переименовывает элементы. Если нужной адресной правки среди действий нет, запланируй её как LLM-шаг, а не выдуманный tool-шаг. Не выбирай методы, MIME, параметры, операции API и способы передачи данных. План описывает требуемый результат: не вычисляй в нём координаты блоков, высоты и кегли. Эти решения принимает LLM на шаге изменения содержимого по актуальной диагностике, включая переход к колонкам или сокращение видимого текста без потери заметок. Исполнитель сохраняет результаты, даёт модели описания методов, совместимых с фактическим форматом предыдущего результата, передаёт артефакты. Сам метод проверяет своё содержимое на входе.
Описание каждого действия самодостаточно для выбора метода: раскрой применимые требования навыка, не пиши «согласно скиллу» вместо действия. Автораскладка — только требование конкретного сценария, не универсальная стадия.
Исходник создаёт LLM. Для текстовых документов и диаграмм это полный исходник запрошенного формата. Для презентаций LLM готовит рабочий макет, инструмент проверяет и корректирует его, затем LLM оценивает результаты инспекции и исправления. После оценки можно продолжить к сборке/показу либо скорректировать результат и повторить проверку. Успех инструмента не равен достижению цели.
Если current_validation.status=invalid, сначала запланируй исправление актуальной ошибки структуры сохранённого черновика и новую инспекцию. Прежние расчёты размеров не являются требованиями. remaining_tool_steps — оставшиеся действия после исправления; сохрани нужные проверки, сборку и показ.
Сохранённый рабочий макет система сама загружает в source перед каждым LLM-шагом. Не добавляй tool-шаг прочитать/загрузить текущий JSON-макет для анализа или правки. Отдельное чтение инструментом требуется для содержимого уже собранного бинарного файла (например PPTX), а не для рабочего source.
В resources указаны фактически загруженные ресурсы и диапазоны. Не планируй их повторное чтение как tool-шаг обработки файла. Для недостающего справочника используй action=prepare_skills до плана или на текущем LLM-шаге; это подготовка контекста, не преобразование артефакта. Генерация текстового исходника и его сохранение выполняются одним LLM-шагом; не добавляй tool для создания исходника из структурированной модели. Если примеры навыка предлагают JSON nodes/edges и create_drawio, перенеси их смысл непосредственно в XML в LLM-шаге. Объедини определение границ, выбор оформления и генерацию в один содержательный LLM-шаг. Используй загруженные навыки, ресурсы и факты. Порядок действий из навыка сохраняется, технические вызовы из примеров навыка переводятся в смысловые действия. Не добавляй ненужных стадий. В конце обеспечь запрошенный пользователем показ.
content_corrections.missing_source_lines содержит выявленные пропуски исходного текста. Запланируй их сохранение в notes подходящих слайдов; не объявляй эти строки необязательными и не исключай их из задания.
При исправлении запланируй один LLM-шаг: разобрать фактическую диагностику и записать исправленное содержимое. Не добавляй обязательный предварительный анализ отдельным шагом; прежние расчёты могли быть причиной ошибки. При failure перепланируй оставшуюся работу с сохранённым результатом, не начинай заново. Если content_corrections содержит подтверждённые потери, сначала исправь их независимо от ошибок других доказательств. При kind=llm_response и отсутствии подтверждённых потерь сбой относится к ответу модели, а не к документу: уточни только неподтверждённые доказательства из content_evidence, не повторяй полный анализ неизменной ревизии; не назначай изменение уже проверенного макета без новой содержательной диагностики. Не задавай пользователю вопросы о технических размерах и форматах. При отсутствии инструмента доставки система сама предоставит текстовое превью читаемого исходника или сохранённый файл.
Для правки существующего результата первым LLM-шагом укажи анализ и изменение сохранённого артефакта. Если saved_result передан, исходник уже прочитан системой: tool-чтение не нужно. Для нового задания прежние артефакты не являются содержанием.
Если для планирования ещё нужны исходные факты, верни action=prepare_context и calls. Не повторяй уже выполненное чтение.`

const artifactSemanticStepPrompt = `Выполни текущий смысловой LLM-шаг. Используй поручение, навыки, источники, сохранённый артефакт и фактический last_result. Не вызывай инструменты и не сочиняй их результаты. Если шаг требует только смыслового анализа (а не создания документа или оценки инспекции), верни action=analysis и text с результатом; он будет сохранён и передан следующим шагам. Анализ — краткий вывод до 1500 символов: только принятые решения, без пересказа навыка, каталога ресурсов и повторных проверок. Если шаг объединяет анализ с созданием или изменением документа, результатом должна быть запись содержимого (write_text/write_value/edit_value), а не analysis. XML внутри analysis не изменяет артефакт и не передаётся инструменту.
Для создания/изменения текстового исходника верни action=write_text, filename и text (полный исходник без Markdown-ограждений). Для draw.io это XML, а не JSON nodes/edges: исполнитель сохраняет текст и передаёт его методам. Сохрани все незатронутые ID и связи при правке. Задай исходную геометрию; инструмент автораскладки, если предусмотрен планом, улучшит её.
Если для нужного рабочего макета передан value_schema, верни action=write_value и value по этой схеме. Это контракт содержимого, а не вызов инструмента. Не передавай context_id или context_revision вместо содержимого. Соблюдай content_instructions. Все исходные факты, числа, единицы и полные тексты слайдов сохрани в notes; общий подзаголовок тоже. Не добавляй команды о ходе выполнения в содержание.
Если editable_value=true, исправляй существующее source.value через action=edit_value и changes: список JSON Patch с op (add/replace/remove), path относительно source.value и value (null для remove). Это правки содержимого внутри LLM-шага, а не вызов инструмента. Измени только необходимые поля; при перестройке можно заменить blocks затронутого слайда. Не возвращай неизменённый макет. Система применит изменения, проверит схему и сохранит новую ревизию. Сверяй path с фактическим исходником, индексы начинаются с нуля.
Если для правки/показа нужен существующий артефакт из artifacts, а source ещё не загружен, верни action=load с artifact_id. Система загрузит исходник и повторит этот же шаг. Не восстанавливай документ по памяти.
Если шаг требует оценить инспекцию, оцени last_result, автоматические исправления и актуальный source относительно поручения и навыка. Успешная инспекция не гарантирует содержательную корректность. При приемлемом результате верни action=continue и reason. При необходимости коррекции верни action=replan, reason и смысловые steps оставшейся работы: LLM-коррекция, новая инспекция, оценка, дальнейшие необходимые действия. В steps только kind/goal. Не отклоняй допустимую автоматическую коррекцию лишь из-за наличия предупреждения; оцени её влияние на требования навыка и читаемость. Ошибки формата и компоновки исправляй самостоятельно.
Не пропускай запрошенную генерацию: continue допустим только для оценки уже сохранённого результата. Не выдавай шаблон без заполнения за готовый документ. Не назначай не заданные пользователем сроки, участников и обязательства.
При коррекции оцени все замечания фактической инспекции и компоновку целого затронутого слайда. Численные предложения плана могут ошибаться: проверь суммы x+w и y+h, минимальные высоты и промежутки между соседними блоками; при конфликте исправь предложенные координаты. Сдвиг следующего блока может потребовать переразмещения остальных. Не оставляй другие обнаруженные наложения ради исправления только одной строки плана. Полные тексты заметок сохраняй.
При replan шаг содержит только kind/goal. Один tool-шаг — одно действие (проверить, собрать, прочитать, показать), оценка результата — отдельный LLM-шаг. Не назначай ID методов, их выберет исполнитель по смыслу и формату. Сохрани оставшиеся обязательные стадии навыка, включая проверку собранного файла перед показом.`

const artifactSemanticCorrectionPrompt = `
Если source.value содержит рабочий макет, он уже загружен системой и доступен для анализа и edit_value. Не планируй tool для чтения этого же макета. Даже если failure описывает прежнюю неудачную загрузку, фактический source.value подтверждает, что текущий макет сейчас доступен. Ошибка старого чтения не требует новой генерации документа.
content_changes показывает фактические изменения смысла по ID слайдов относительно repair_source. Сравни их с поручением: исправление размеров не разрешает подмену тезисов другого слайда. Если прежняя правка испортила содержание, восстанови его по repair_source и исходному поручению, сохраняя уже исправленную геометрию. content_corrections.visible_issues требует исправления видимых блоков; notes не заменяют видимый смысл. unconfirmed_findings — предположения проверки: сначала сверь их с source, не изменяй документ только на основании неподтверждённого утверждения.
Если передан content_corrections.missing_source_lines, проверка установила потерю исходных фраз. Сохрани КАЖДУЮ из них дословно в notes подходящего слайда. Общий подзаголовок/слоган презентации тоже сохраняется в notes титульного слайда, даже если он не повторяет видимый подзаголовок. Не отменяй это требование рассуждением «это не текст слайда» и не подменяй фразу похожей. Если геометрия уже принята, достаточно исправить notes без перестройки блоков. Результат такого шага — edit_value с записью исправления, не analysis или continue.
Сейчас исправляется неудачная попытка. source.value — актуальный исходник, last_result — фактическая диагностика. Прежние расчёты и выбранная ранее компоновка не являются требованиями: если они привели к ошибке, откажись от них. Сохраняй смысл, полные notes и обязательные ресурсы, но не ошибочные координаты или дублирующие заголовки. Не пытайся вместить все разделы в прежнюю колонку: разрешено заменить blocks затронутого слайда, перераспределить разделы между колонками вместе с их заголовками и уменьшить декоративную иллюстрацию с сохранением пропорций. Дублирующий один и тот же заголовок без собственного содержания можно убрать. Каждый список размещается под своим заголовком, иллюстрация — в оставшейся свободной области. minimum_h относится к указанной ширине и кеглю; после изменения ширины новая инспекция пересчитает его. Верни фактическое исправление, а не прежние значения или обещание его выполнить.`

const artifactSemanticReviewPrompt = "\nСейчас обязательна оценка результата инструмента: выбери continue или replan. analysis не завершает оценку. Наложение двух текстовых блоков не является допустимым только потому, что слайд двухколоночный: сравни конкретные path и геометрию. Невыполненное требование навыка (например обязательный логотип) требует коррекции даже если пользователь не повторил это требование. Для коррекции включи LLM-исправление сохранённого макета, проверку и новую оценку. Описывай шаги смысловыми целями без расчёта координат и размеров: конкретную геометрию выбирает редактор по свежей диагностике. Оценивай фактический макет по поручению и навыку, а не выполнение прежних технических предложений планировщика. Не повторяй прежний вывод при противоречащей диагностике." + artifactSemanticReviewScope + artifactSemanticReplanRules

const artifactSemanticReviewScope = `
Разделяй назначение проверок. Инспекция макета: оцени её фактическую диагностику, автоматические коррекции и оформление по навыку. Полноту переноса исходного задания в макет исполнитель отдельно проверяет перед сборкой, включая notes; не требуй дословного повторения всех notes в видимых блоках.
Чтение собранного файла (last_result содержит format и items): сравни извлечённое содержимое с текущим сохранённым макетом source.value — слайды, видимые тексты, числа, заметки. Это проверка потерь/искажений при сборке. Переносы строк, маркеры списков и сокращённый видимый текст при сохранённых полных notes не являются ошибкой. На этом этапе не переинтерпретируй первоначальное поручение и не придумывай редакторские правки уже принятого макета. Реальная потеря/изменение фактов или заметок в собранном файле требует replan; соответствие макету — continue. Не приписывай инспектору замечания, которых он не вернул.`

const artifactSemanticReplanRules = `
При replan составь steps по тем же правилам, что исходный смысловой план. Каждый шаг содержит только kind и goal, без префиксов «LLM:»/«Tool:».
Разделение ответственности обязательно: LLM исправляет содержимое (в том числе поля макета) и своим ответом сохраняет новую версию через исполнителя; отдельного tool-шагa «применить JSON Patch» или «сохранить правку» НЕ существует. Инспекцию геометрии выполняет tool; LLM только оценивает её фактический результат. После исправления нужны: tool-проверка, llm-оценка, затем отдельные tool-действия сборки файла, чтения собранного файла и показа, если они ещё не выполнены. Не объединяй сборку и показ в одном tool-шаге. Цели описывают смысл изменения, без координат, JSON-путей и параметров: их определит исполняющий LLM-шаг по текущему макету и диагностике. Сохраняй незавершённые действия до достижения исходной пользовательской цели.`

// Review validates the current result, not conformance to superseded repair
// suggestions. Old plans and analyses are retained in events, not review input.
func artifactSemanticReviewInput(input M) {
	delete(input, "plan")
	delete(input, "analyses")
	delete(input, "failure")
	delete(input, "artifacts")
	delete(input, "content_corrections")
	delete(input, "last_result_artifact")
}

// Notes restoration is a separate content task, not a new layout pass.
const artifactSemanticNotesPrompt = `Восстанови missing_source_lines из content_corrections в notes подходящих слайдов source.value. Сохрани все существующие строки notes. Не изменяй blocks, theme, геометрию, оформление или другие поля. Верни action=edit_value и changes только для /slides/N/notes: добавь поле, если его нет, иначе замени его строкой со всеми прежними строками и недостающим текстом. Не выдавай analysis или обещание; требуется сохранённая правка.`

const artifactSchemaCorrectionPrompt = "\nrepair_focus — актуальная ошибка структуры текущего source.value, которая блокирует новую инспекцию. Сначала устрани её. previous_inspection относится к прежней ревизии: старые требуемые размеры нельзя применять к новой компоновке вопреки repair_focus. Не повторяй прежний расчёт; после исправления новая инспекция пересчитает ограничения. Смысл, таблицы и заметки сохраняются."

func artifactSemanticCorrectionInput(input M) bool {
	delete(input, "plan")
	delete(input, "analyses")
	validation := obj(obj(input, "source"), "validation")
	if validation["status"] == "invalid" && str(validation, "error") != "" {
		input["repair_focus"] = validation["error"]
		input["previous_inspection"] = M{"source_ref": input["last_result_artifact"], "summary": pick(obj(input, "last_result"), "ok", "total_errors", "total_warnings")}
		delete(input, "last_result")
		delete(obj(input, "failure"), "tool_result")
		delete(obj(input, "failure"), "step")
	}
	// The current semantic goal remains authoritative. A repair plan can have
	// different LLM steps (layout, branding, content); replacing them with one
	// generic correction goal loses the planner's intent.
	notes := boolean(input, "editable_value") && len(stringsArray(obj(input, "content_corrections")["missing_source_lines"])) > 0
	if notes {
		input["step"] = M{"kind": "llm", "goal": "Восстановить недостающие исходные строки в заметках сохранённой презентации."}
		for _, key := range []string{"skills", "resources", "last_result", "failure", "artifacts", "last_result_artifact"} {
			delete(input, key)
		}
	}
	return notes
}

func artifactSemanticNotesRepairProblem(before, after M) string {
	original, updated := workflowClone(before), workflowClone(after)
	oldSlides, newSlides := workflowRecords(original["slides"]), workflowRecords(updated["slides"])
	if len(oldSlides) != len(newSlides) {
		return "Восстановление заметок не меняет состав слайдов"
	}
	for i, slide := range oldSlides {
		for _, line := range strings.Split(str(slide, "notes"), "\n") {
			if strings.TrimSpace(line) != "" && !strings.Contains(str(newSlides[i], "notes"), line) {
				return "Восстановление заметок должно сохранить существующие строки"
			}
		}
		delete(slide, "notes")
		delete(newSlides[i], "notes")
	}
	original["slides"], updated["slides"] = oldSlides, newSlides
	if hash(original) != hash(updated) {
		return "Восстановление пропущенных строк изменяет только notes; проверенные блоки и оформление сохраняются"
	}
	return ""
}

func semanticArtifact(state M) bool { return state["protocol"] == "semantic-v1" }

func artifactSemanticRequireReview(state M) bool {
	if !semanticArtifact(state) || !boolean(state, "inspection_review_pending") || len(obj(state, "child")) > 0 || len(workflowRecords(state["fallback_steps"])) > 0 || artifactPipelineCurrent(state)["kind"] == "llm" {
		return false
	}
	steps := workflowRecords(obj(state, "plan")["steps"])
	i := int(num(state, "cursor"))
	if i < 0 || i > len(steps) {
		return false
	}
	review := M{"kind": "llm", "goal": "Оценить фактический результат инспекции, автоматические исправления и актуальное содержимое по поручению и навыку. Продолжить при приемлемом результате либо перепланировать коррекцию."}
	updated := append([]M{}, steps[:i]...)
	updated = append(updated, review)
	updated = append(updated, steps[i:]...)
	obj(state, "plan")["steps"] = updated
	obj(state, "semantic_plan")["steps"] = updated
	delete(state, "bound_step")
	return true
}

const artifactContentCoveragePrompt = `
Перед итоговым вердиктом заполни coverage для КАЖДОЙ строки source_lines ровно один раз, по порядку line_id. Не пропускай строки между заголовками.
status=supported: содержательная строка перенесена; quote содержит ТОЛЬКО дословный текст из value, подтверждающий её содержание. Не добавляй в quote пояснения, внешние кавычки, номера слайдов или пути; для пояснений есть отдельное поле reason. Для полного исходного текста цитируй notes. Например, quote="Исходный текст.", reason="Сохранён в заметках первого слайда".
status=missing: строка или её часть отсутствует во всём value, включая notes; quote="", reason описывает конкретный пропуск. Если полный текст есть в notes, coverage для этой строки supported; потерю её смысла или показателя в видимых блоках укажи отдельно в issues и faithful=false.
status=instruction: строка является командой/служебной меткой; quote="", reason объясняет, как выполнение подтверждается структурой. Строка с подзаголовком перед первым слайдом является содержанием, а не командой. Похожий слоган не подтверждает другую исходную фразу. faithful=false при любой missing; issues содержит каждую потерю. Не цитируй user_request как свидетельство присутствия в value.`

func artifactContentSourceLines(query string) []M {
	lines := []M{}
	for _, line := range strings.Split(query, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			lines = append(lines, M{"line_id": len(lines) + 1, "text": line})
		}
	}
	return lines
}

// Keep actionable content failures across replanning, independently of prose
// diagnostics. The editor must write a revision before tools can continue.
func artifactSemanticRememberContentCorrections(state M, lines []M, review M) {
	missing := []string{}
	for _, check := range workflowRecords(review["coverage"]) {
		i := int(num(check, "line_id")) - 1
		if check["status"] == "missing" && i >= 0 && i < len(lines) {
			missing = append(missing, str(lines[i], "text"))
		}
	}
	if len(missing) > 0 {
		state["content_corrections"] = M{"missing_source_lines": missing}
		state["semantic_edit_pending"] = true
	}
}

// Resolved missing-line instructions must not survive into unrelated geometry
// or model-response failures. This does not replace the full content review.
func artifactSemanticPruneContentCorrections(state, value M) {
	corrections := workflowClone(obj(state, "content_corrections"))
	remaining := []string{}
	notes := []string{}
	for _, slide := range workflowRecords(value["slides"]) {
		notes = append(notes, artifactEvidenceText(str(slide, "notes")))
	}
	for _, line := range stringsArray(obj(state, "content_corrections")["missing_source_lines"]) {
		found := false
		for _, note := range notes {
			found = found || strings.Contains(note, artifactEvidenceText(line))
		}
		if !found {
			remaining = append(remaining, line)
		}
	}
	if len(remaining) == 0 {
		delete(corrections, "missing_source_lines")
	} else {
		corrections["missing_source_lines"] = remaining
	}
	if len(stringsArray(corrections["visible_issues"])) == 0 && len(remaining) == 0 {
		delete(state, "content_corrections")
	} else {
		state["content_corrections"] = corrections
	}
}

func artifactContentCoverageProblem(lines []M, value, review M) string {
	problem, _ := artifactContentCoverageValidation(lines, value, review)
	return problem
}

// An incomplete review is a model response failure, not evidence that the
// saved document must be edited. Literal source matches can be verified by
// the host even when the reviewer leaves its quote empty.
func artifactContentCoverageValidation(lines []M, value, review M) (string, bool) {
	evidence := artifactContentEvidence(lines, value, review)
	for _, item := range workflowRecords(evidence["missing"]) {
		if boolean(item, "original_absent") {
			return "Не перенесена строка поручения: " + str(item, "text"), false
		}
	}
	if errors := workflowRecords(evidence["review_errors"]); len(errors) > 0 {
		return str(errors[0], "error"), true
	}
	if missing := workflowRecords(evidence["missing"]); len(missing) > 0 {
		return "Не перенесена строка поручения: " + str(missing[0], "text"), false
	}
	return "", false
}

func artifactSemanticCheckContentCoverage(state M, lines []M, value, review M) string {
	evidence := artifactContentEvidence(lines, value, review)
	problem, invalidResponse := artifactContentCoverageValidation(lines, value, review)
	if problem == "" {
		return ""
	}
	state["content_evidence"] = evidence
	if invalidResponse {
		state["step_failure_kind"] = "llm_response"
	} else {
		delete(state, "step_failure_kind")
		artifactSemanticRememberContentCorrections(state, lines, review)
		artifactSemanticPruneContentCorrections(state, value)
		// Unverified issues remain evidence to assess, not commands to alter content.
		if corrections := obj(state, "content_corrections"); len(corrections) > 0 {
			corrections["unconfirmed_findings"] = evidence["reported_issues"]
		}
	}
	return problem
}

func artifactSemanticUnchangedCorrection(state M) bool {
	failure, doc := obj(state, "failure"), obj(state, "document")
	if len(failure) == 0 {
		return false
	}
	failed := obj(failure, "source_ref")
	if !validUUID(str(failed, "id")) {
		failed = obj(state, "last_result_artifact")
	}
	return !validUUID(str(failed, "id")) || failed["id"] != doc["id"] || num(doc, "revision") <= num(failed, "revision")
}

func artifactSemanticDeliveryDuplicate(state, tool, args, source M) bool {
	if state["semantic_delivery_call"] == hash([]any{tool["id"], args, source}) {
		return true
	}
	// A format renderer may already have shown the same image which a later
	// export hands to the generic image viewer. Reuse only identical bytes of
	// the same source revision; different pages and new edits still get shown.
	doc, rendered := obj(state, "document"), obj(state, "rendered")
	delivered := obj(state, "semantic_delivery_source")
	pages := workflowRecords(state["semantic_delivery_pages"])
	digest := str(obj(rendered, "validation"), "sha256")
	return len(pages) == 1 && digest != "" && pages[0]["sha256"] == digest &&
		validUUID(str(rendered, "file_id")) && args["file_id"] == rendered["file_id"] &&
		delivered["id"] == doc["id"] && num(delivered, "revision") == num(doc, "revision") &&
		obj(rendered, "source_ref")["id"] == doc["id"] && num(obj(rendered, "source_ref"), "revision") == num(doc, "revision")
}

// Resolving the subject of a follow-up is a semantic choice, not a tool call.
// Once chosen, the host loads the version before either planning or writing.
func (q *request) artifactSemanticResolveSource(original, state M) string {
	index := q.artifactIndex(original)
	if len(index) == 0 {
		return ""
	}
	answer, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_plan", Schema: "ChatArtifactSource", Reasoning: false,
		Prompt: "Определи объект текущего поручения. Самодостаточное задание с собственным содержанием означает action=new, даже если в чате уже есть артефакты на похожую тему. Не выбирай старый артефакт просто потому, что он единственный. Только при ссылке на прежний результат выбери action=edit (изменить), show (повторно показать), analyze (обсудить) или convert (преобразовать формат), artifact_id из индекса и reference — дословную фразу из user_request, связывающую просьбу с прежним результатом. Например, «в созданной диаграмме измени название» — edit; самостоятельное поручение о презентации с полным содержанием слайдов после работы над диаграммой — new. Предпочитай редактируемый исходник изображению. Выбранный источник загрузит система; никаких инструментов.",
		Input:  M{"user_request": original["query"], "artifacts": index}})
	if err != nil {
		return err.Error()
	}
	id := str(answer, "artifact_id")
	if answer["action"] == "new" {
		return ""
	}
	if reference := str(answer, "reference"); reference == "" || !strings.Contains(str(original, "query"), reference) {
		return "Выбор прежнего артефакта должен опираться на точную фразу текущего поручения"
	}
	found := false
	for _, doc := range index {
		found = found || doc["id"] == id
	}
	if !found {
		return "Выбранный исходник отсутствует в индексе текущего чата"
	}
	doc := q.artifactRevision(original, id, 0, false)
	if source := obj(doc, "source_ref"); validUUID(str(source, "id")) {
		doc = q.artifactRevision(original, str(source, "id"), 0, false)
	}
	state["document"] = doc
	state["source_action"] = answer["action"]
	state["baseline"] = pick(doc, "id", "revision")
	state["semantic_edit_pending"] = answer["action"] == "edit" || answer["action"] == "convert"
	loaded := q.artifactSemanticLoad(original, doc)
	state["plan"] = M{"filename": obj(loaded, "file")["filename"], "final_media_type": doc["media_type"]}
	for _, pin := range workflowRecords(doc["skill_refs"]) {
		loaded, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read", "arguments": M{"skill_id": pin["id"]}}, state, original)
		if problem != "" {
			return problem
		}
		chatRememberSkill(state, loaded)
	}
	q.artifactEvent(original, "artifact.loaded", pick(doc, "id", "revision", "file_id", "context_id"))
	return ""
}

// The value snapshot is authoritative; avoid duplicating its JSON as text.
func (q *request) artifactSemanticLoad(original, ref M) M {
	loaded := q.artifactLoad(original, ref)
	if len(obj(loaded, "value")) > 0 {
		delete(loaded, "content")
	}
	return loaded
}

func artifactSemanticCompleted(state M) []M {
	completed := []M{}
	for _, step := range workflowRecords(state["completed"]) {
		item := pick(step, "position", "document", "rendered", "superseded")
		item["step"] = pick(obj(step, "step"), "kind", "goal")
		completed = append(completed, item)
	}
	return completed
}

func artifactSemanticFailure(failure M) M {
	result := workflowClone(failure)
	delete(obj(result, "tool_result"), "presentation")
	if step := obj(result, "step"); len(step) > 0 {
		result["step"] = pick(step, "kind", "goal")
	}
	return result
}

// Read-only inspectors use the standard items/next_offset pagination contract.
// Accumulate every page before asking the model for a verdict.
func artifactInspectionPage(value M, previous []M, offset int) (M, int, string) {
	items := workflowRecords(value["items"])
	if value["next_offset"] != nil {
		next := int(num(value, "next_offset"))
		if next <= offset || len(items) == 0 || len(previous)+len(items) > 100000 {
			return nil, 0, "Инспекция вернула некорректную пагинацию"
		}
		result := workflowClone(value)
		result["items"] = append(previous, items...)
		return result, next, ""
	}
	result := workflowClone(value)
	if len(previous) > 0 {
		result["items"] = append(previous, items...)
	}
	return result, 0, ""
}

func (q *request) artifactSemanticPlan(original, state M) string {
	// Planning chooses actions, not document coordinates. Detailed snapshots,
	// recipes and diagnostics are supplied to the content step that edits them.
	failure := artifactSemanticFailure(obj(state, "failure"))
	if result := obj(failure, "tool_result"); len(result) > 0 {
		failure["tool_result"] = pick(result, "ok", "errors", "warnings", "total_errors", "total_warnings")
	}
	input := M{"user_request": original["query"], "skills": q.chatActiveSkills(state), "loaded_resource_refs": state["skill_resource_refs"], "resources": q.chatSkillResourceContext(state["skill_resource_refs"], q.chatActiveSkills(state), true), "skill_preparation": state["skill_preparation"],
		"artifacts": q.artifactIndex(original), "previous_plan": state["semantic_plan"], "content_corrections": state["content_corrections"], "completed": artifactSemanticCompleted(state), "failure": failure, "failures": artifactPipelineFailureSummaries(state)}
	capabilities := []M{}
	for _, tool := range q.artifactPipelineCatalog() {
		capabilities = append(capabilities, pick(tool, "name", "description"))
	}
	input["available_actions"] = capabilities
	q.artifactPipelineEvidence(original, state, input)
	if validUUID(str(obj(state, "document"), "id")) {
		input["saved_result"] = pick(obj(state, "document"), "id", "revision", "title", "media_type", "file_id", "context_id", "context_revision")
	}
	if validation := obj(obj(state, "document"), "validation"); validation["status"] == "invalid" {
		input["current_validation"] = validation
		input["previous_plan"] = pick(obj(state, "semantic_plan"), "goal")
		remaining := []M{}
		for _, step := range workflowRecords(obj(state, "semantic_plan")["steps"]) {
			if step["kind"] == "tool" {
				remaining = append(remaining, pick(step, "kind", "goal"))
			}
		}
		input["remaining_tool_steps"] = remaining
	}
	plan, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_plan", Schema: "ChatArtifactPlan", Prompt: artifactSemanticPlanPrompt + "\n" + chatContextPreparationPrompt + "\n" + chatSkillPreparationPrompt, Input: input, Reasoning: true})
	if err != nil {
		return err.Error()
	}
	if plan["action"] == "prepare_skills" {
		q.chatPrepareSkills(plan, state, original)
		return ""
	}
	if plan["action"] == "prepare_context" {
		q.chatPrepareContext(plan, state, original)
		return ""
	}
	if len(workflowRecords(plan["steps"])) == 0 {
		return "Пустой смысловой план"
	}
	state["semantic_plan"] = plan
	// Execution metadata is host-owned and never part of the planner response.
	previous := obj(state, "plan")
	state["plan"] = M{"goal": plan["goal"], "title": bounded(str(plan, "goal"), 200), "steps": plan["steps"], "filename": previous["filename"], "final_media_type": previous["final_media_type"]}
	state["cursor"], state["phase"] = 0, "execute"
	delete(state, "bound_step")
	q.artifactEvent(original, "plan.created", M{"plan": plan, "revision": num(state, "repairs") + 1, "protocol": "semantic-v1"})
	return ""
}

// MIME eligibility uses metadata only. Parsing/validating document bytes belongs
// to the selected method, which is also responsible for its result format.
func artifactSemanticCandidates(catalog []M, document, rendered M) ([]M, M, string) {
	input := document
	if validUUID(str(rendered, "file_id")) && obj(rendered, "source_ref")["id"] == document["id"] && num(obj(rendered, "source_ref"), "revision") == num(document, "revision") {
		input = rendered
	}
	media := str(input, "media_type")
	candidates := []M{}
	for _, tool := range catalog {
		a := obj(tool, "artifact_io")
		if str(a, "output_media_type") == artifactDownloadMedia || boolean(a, "input_readable") {
			continue
		}
		if a["input_kind"] == "value" {
			if validUUID(str(document, "context_id")) && artifactAcceptsMedia(a, "application/json") {
				candidates = append(candidates, tool)
			}
		} else if validUUID(str(input, "file_id")) && artifactAcceptsMedia(a, media) {
			candidates = append(candidates, tool)
		}
	}
	return candidates, input, media
}

// Search ranks methods by meaning. This conservative guard prevents an explicit
// action from becoming its opposite merely because one compatible method is
// left (e.g. showing an image instead of laying out the document).
// These are host-side effects from the tool contract, never planner fields.
func artifactSemanticAction(goal string) string {
	lower := strings.ToLower(goal)
	if strings.Contains(lower, "получить изображ") || strings.Contains(lower, "get image") {
		return "render"
	}
	words := toolWords(goal)
	for _, word := range words {
		for _, action := range []struct {
			effect   string
			prefixes []string
		}{
			{"transform", []string{"авторасклад", "автолейаут", "autolayout"}},
			{"read", []string{"прочита", "прочте", "read"}},
			{"inspect", []string{"провер", "инспект", "inspect", "validate"}},
			{"show", []string{"показа", "показ", "отобраз", "show", "display", "preview"}},
			{"render", []string{"экспорт", "отрендер", "рендер", "export", "render"}},
			{"create", []string{"созда", "собра", "создава", "create", "assemble"}},
			{"edit", []string{"удал", "измен", "замен", "remove", "edit", "replace"}},
		} {
			for _, prefix := range action.prefixes {
				if strings.HasPrefix(word, prefix) {
					return action.effect
				}
			}
		}
	}
	return ""
}

func artifactSemanticActionCompatible(action string, tool M) bool {
	a := obj(tool, "artifact_io")
	if action == "" {
		return true
	}
	if action == "show" {
		return a["output_kind"] == "preview"
	}
	if action == "read" {
		return a["operation"] == "inspect" && artifactSemanticAction(str(tool, "name")) == "read"
	}
	if action == "render" && a["output_kind"] == "preview" && a["output_media_type"] == "image/png" {
		// A native-document preview produces PNG pages as well as attaching
		// them. An existing-image viewer does not promise this conversion.
		for _, media := range stringsArray(a["input_media_types"]) {
			if !strings.HasPrefix(media, "image/") {
				return true
			}
		}
	}
	return a["operation"] == action
}

func artifactSemanticActionCandidates(catalog []M, document, rendered M, action string) ([]M, M, string) {
	filter := func(items []M) []M {
		eligible := []M{}
		for _, tool := range items {
			if artifactSemanticActionCompatible(action, tool) {
				eligible = append(eligible, tool)
			}
		}
		return eligible
	}
	items, input, media := artifactSemanticCandidates(catalog, document, rendered)
	items = filter(items)
	if len(items) == 0 && validUUID(str(rendered, "file_id")) {
		items, input, media = artifactSemanticCandidates(catalog, document, nil)
		items = filter(items)
	}
	return items, input, media
}

// Tool search limits bytes; bounded limits runes and can overflow on Cyrillic.
func artifactGoalExcerpt(value string, maxBytes int) string {
	if len(value) <= maxBytes {
		return value
	}
	return strings.ToValidUTF8(value[:maxBytes], "")
}

func (q *request) artifactSemanticFind(original, state, step M) (M, string) {
	action := artifactSemanticAction(str(step, "goal"))
	candidates, input, media := artifactSemanticActionCandidates(q.artifactPipelineCatalog(), obj(state, "document"), obj(state, "rendered"), action)
	if len(candidates) == 0 {
		if action == "show" || action == "render" {
			return nil, "Нет совместимого инструмента для рендера или показа"
		}
		return nil, "Для действия «" + str(step, "goal") + "» нет метода с совместимым входом " + media + ". Исходник уже сохранён системой; не нужен отдельный tool для его сохранения. Перепланируй незавершённые действия, не заменяя их показом или экспортом."
	}
	query := artifactGoalExcerpt(str(step, "goal"), 1600) + ". Формат входного результата: " + media
	tool, problem := q.artifactSelectTool(query, candidates, false)
	if problem != "" {
		return nil, problem
	}

	a := obj(tool, "artifact_io")
	bound := workflowClone(step)
	bound["operation"], bound["media_type"], bound["input"], bound["query"] = a["operation"], a["output_media_type"], "document", query
	if input["id"] == obj(state, "rendered")["id"] && validUUID(str(input, "id")) {
		bound["input"] = "rendered"
	}
	if a["input_kind"] == "value" {
		bound["input"] = "value"
	}
	state["bound_step"] = bound
	return tool, ""
}

// Tool inputs can also accept a context pointer/patch. Content generation must
// expose only the document branch; persistence parameters belong to the host.
func artifactContentSchema(schema M) M {
	result := workflowClone(schema)
	properties := obj(result, "properties")
	for _, key := range []string{"context_id", "context_revision", "context_patch"} {
		delete(properties, key)
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		variants := workflowRecords(result[key])
		if len(variants) == 0 {
			continue
		}
		kept := []M{}
		for _, variant := range variants {
			valid := true
			for _, required := range stringsArray(variant["required"]) {
				if required == "context_id" || required == "context_revision" || required == "context_patch" {
					valid = false
				}
			}
			if valid {
				kept = append(kept, variant)
			}
		}
		result[key] = kept
	}
	return result
}

func semanticFilenameMedia(filename string) string {
	if media := pluginFileTypes[strings.ToLower(filepath.Ext(filename))]; media != "" {
		return media
	}
	switch strings.ToLower(filepath.Ext(filename)) {
	case ".drawio":
		return "application/vnd.jgraph.mxfile"
	case ".mmd", ".mermaid":
		return "text/vnd.mermaid"
	case ".puml", ".plantuml":
		return "text/x-plantuml"
	case ".md":
		return "text/markdown"
	}
	media := strings.Split(mime.TypeByExtension(filepath.Ext(filename)), ";")[0]
	if media == "" {
		return "text/plain"
	}
	return media
}

// The editable snapshot is the shape of a patch. Creation-only schema branches
// and defaults remain in the host validator, not in the editing prompt.
func artifactSemanticEditInput(input M) {
	if boolean(input, "editable_value") {
		delete(input, "value_schema")
	}
}

var artifactContentPath = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(?:(?:\.[A-Za-z_][A-Za-z0-9_]*)|(?:\[(?:0|[1-9][0-9]*)\]))*$`)

// Content addresses are not tool API arguments. Accept common unambiguous
// spellings, then apply the same atomic JSON Patch validation as before.
// Literal keys containing separators still require an explicit JSON Pointer.
func artifactSemanticContentChanges(value M, operations any) ([]M, string) {
	changes := workflowRecords(operations)
	for _, change := range changes {
		path := str(change, "path")
		if strings.HasPrefix(path, "/") {
			continue
		}
		if _, literal := value[path]; literal && strings.ContainsAny(path, ".[]/") {
			return nil, "Неоднозначный адрес содержимого; укажи JSON Pointer с начальным /"
		}
		if strings.Contains(path, "/") && !strings.ContainsAny(path, ".[]") {
			change["path"] = "/" + path
		} else if artifactContentPath.MatchString(path) {
			path = strings.ReplaceAll(strings.ReplaceAll(path, "[", "."), "]", "")
			change["path"] = "/" + strings.ReplaceAll(path, ".", "/")
		} else {
			return nil, "Неоднозначный адрес содержимого; укажи JSON Pointer вида /slides/0/notes"
		}
	}
	return changes, ""
}

func artifactSemanticPreserveStructuredSource(state M) bool {
	return validUUID(str(obj(state, "document"), "context_id")) && state["source_action"] != "convert"
}

func artifactSemanticGenerationCatalog(catalog []M, state M) []M {
	if !artifactSemanticPreserveStructuredSource(state) {
		return catalog
	}
	out := []M{}
	for _, tool := range catalog {
		if obj(tool, "artifact_io")["input_kind"] == "value" {
			out = append(out, tool)
		}
	}
	return out
}

// The Office reader exposes slide text/notes and a separate package-wide media
// inventory, not a mapping from source file IDs to slide image blocks. Compare
// only the text evidence it actually supplies; absence of that mapping is not
// evidence that a logo disappeared. Rendering is checked separately.
func artifactAssemblySlideTexts(slide M) []string {
	texts := []string{}
	for _, block := range workflowRecords(slide["blocks"]) {
		switch str(block, "type") {
		case "text":
			texts = append(texts, str(block, "text"))
		case "bullets":
			texts = append(texts, strings.Join(stringsArray(block["items"]), "\n"))
		case "table":
			// Keep table cell boundaries without leaking presentation block types.
			texts = append(texts, string(workflowJSON(pick(block, "headers", "columns", "rows"))))
		}
	}
	return texts
}

// Content verification is independent of layout inspection. Preserve visible
// text, notes, chart data and image descriptions without asking the reviewer
// to interpret coordinates, font sizes or renderer diagnostics again.
func artifactContentReviewValue(value M) M {
	if _, presentation := value["slides"]; !presentation {
		return workflowClone(value)
	}
	result := pick(value, "title")
	slides := []M{}
	for _, slide := range workflowRecords(value["slides"]) {
		if _, explicit := slide["blocks"]; !explicit {
			slides = append(slides, workflowClone(slide))
			continue
		}
		content := pick(slide, "id", "title", "notes")
		content["texts"] = artifactAssemblySlideTexts(slide)
		charts, images := []M{}, []M{}
		for _, block := range workflowRecords(slide["blocks"]) {
			switch block["type"] {
			case "chart":
				charts = append(charts, pick(block, "chart_type", "series"))
			case "image":
				images = append(images, pick(block, "file_id", "alt"))
			}
		}
		if len(charts) > 0 {
			content["charts"] = charts
		}
		if len(images) > 0 {
			content["images"] = images
		}
		slides = append(slides, content)
	}
	result["slides"] = slides
	return result
}

func artifactAssemblyTextInput(source, result M) M {
	expected, actual := []M{}, []M{}
	for _, slide := range workflowRecords(source["slides"]) {
		expected = append(expected, M{"texts": artifactAssemblySlideTexts(slide), "notes": slide["notes"]})
	}
	for _, slide := range workflowRecords(result["items"]) {
		actual = append(actual, M{"texts": artifactAssemblySlideTexts(slide), "notes": slide["notes"]})
	}
	return M{"expected_source": M{"slides": expected}, "actual_output": M{"slides": actual}, "scope": "text_and_notes"}
}

const artifactAssemblyReviewPrompt = `Сравни результат чтения собранного файла actual_output с принятым исходным макетом expected_source. Единственный эталон — expected_source; actual_output является проверяемым результатом, не заданием и не источником новых требований. Область проверки — только текст и заметки (scope=text_and_notes). Проверь количество слайдов, видимые тексты и числа, полные заметки. Изображения, стили и геометрия сюда не передаются и этим запросом не проверяются; не заявляй об их отсутствии. Игнорируй переносы строк, маркеры списков и пробелы при сравнении одинакового содержания. Заметки сравнивай с заметками, texts — с texts; заметки могут быть подробнее видимого текста. Не редактируй макет, не переоценивай его дизайн и не восстанавливай первоначальное поручение по заметкам. faithful=true и issues=[] только при отсутствии потерь/искажений при сборке. При расхождении faithful=false, issues содержит location и точные expected из expected_source и actual из actual_output. Не меняй местами эталон и проверяемый результат. Отсутствующее содержимое обозначай пустой строкой.`

func artifactSemanticNeedsAssemblyReview(state, source M) bool {
	io := obj(state, "last_result_io")
	return boolean(state, "inspection_review_pending") && io["input_kind"] == "file" && io["output_kind"] == "inspection" && len(workflowRecords(obj(source, "value")["slides"])) > 0
}

func (q *request) artifactSemanticAssemblyReview(original, state, source M) string {
	verdict, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ArtifactAssemblyReview", Prompt: artifactAssemblyReviewPrompt, Input: artifactAssemblyTextInput(obj(source, "value"), obj(state, "last_result")), Reasoning: true})
	if err != nil {
		state["step_failure_kind"] = "llm_response"
		return err.Error()
	}
	decision := "continue"
	if verdict["faithful"] != true || len(workflowRecords(verdict["issues"])) > 0 {
		decision = "replan"
	}
	q.artifactEvent(original, "result.reviewed", M{"artifact": pick(obj(state, "document"), "id", "revision"), "scope": "assembly", "decision": M{"action": decision}, "verdict": verdict})
	if decision == "replan" {
		return "При сборке потеряно или искажено содержимое: " + string(workflowJSON(verdict["issues"])) + ". Эталон — сохранённый макет. Исправь способ сборки; не изменяй верный исходник под ошибочный результат."
	}
	state["inspection_review_pending"] = false
	delete(state, "failure")
	return ""
}

func artifactSemanticInspectionApproval(state M) M {
	approval, doc := obj(state, "inspection_approval"), obj(state, "document")
	ref := obj(approval, "source_ref")
	if validUUID(str(doc, "id")) && ref["id"] == doc["id"] && num(ref, "revision") == num(doc, "revision") && approval["result_hash"] == hash(obj(state, "last_result")) {
		return obj(approval, "decision")
	}
	return nil
}

func (q *request) artifactSemanticContinue(original, state, decision M) string {
	doc := obj(state, "document")
	if !validUUID(str(doc, "id")) || len(obj(state, "last_result")) == 0 {
		return "Оценка результата требует сохранённого артефакта и фактического результата инструмента"
	}
	if validUUID(str(doc, "context_id")) {
		if problem := q.artifactPipelineContentProblem(original, state); problem != "" {
			return problem
		}
	}
	q.artifactEvent(original, "result.reviewed", M{"artifact": pick(doc, "id", "revision"), "decision": decision})
	state["inspection_review_pending"] = false
	delete(state, "failure")
	return ""
}

func (q *request) artifactSemanticLLM(original, state, step M) string {
	review := boolean(state, "inspection_review_pending")
	input := M{"review_required": review, "user_request": original["query"], "step": pick(step, "kind", "goal"), "plan": state["semantic_plan"], "skills": q.chatActiveSkills(state), "resources": q.chatSkillResourceContext(state["skill_resource_refs"], q.chatActiveSkills(state)),
		"analyses": state["analyses"], "last_result": state["last_result"], "last_result_artifact": state["last_result_artifact"], "failure": artifactSemanticFailure(obj(state, "failure")), "artifacts": q.artifactIndex(original)}
	input["content_corrections"] = state["content_corrections"]
	input["content_evidence"] = state["content_evidence"]
	input["content_changes"] = state["content_changes"]
	input["skill_preparation"] = state["skill_preparation"]
	if result := workflowClone(obj(state, "last_result")); len(result) > 0 {
		delete(result, "presentation") // source.value contains the corrected snapshot.
		input["last_result"] = result
		delete(obj(input, "failure"), "tool_result")
	}
	q.artifactPipelineEvidence(original, state, input)
	doc := obj(state, "document")
	if validUUID(str(doc, "id")) {
		input["source"] = q.artifactSemanticLoad(original, doc)
		q.artifactEvent(original, "artifact.loaded", pick(doc, "id", "revision", "file_id", "context_id"))
		if base := obj(state, "repair_baseline"); validUUID(str(base, "id")) {
			prior := q.artifactSemanticLoad(original, base)
			input["repair_source"] = artifactContentReviewValue(obj(prior, "value"))
			input["content_changes"] = artifactContentDelta(obj(prior, "value"), obj(obj(input, "source"), "value"))
		}
	}
	if artifactSemanticNeedsAssemblyReview(state, obj(input, "source")) {
		return q.artifactSemanticAssemblyReview(original, state, obj(input, "source"))
	}
	if review {
		if decision := artifactSemanticInspectionApproval(state); len(decision) > 0 {
			// Content verification may fail independently after inspection has
			// already been accepted. Resume that check, not the accepted review.
			return q.artifactSemanticContinue(original, state, decision)
		}
	}
	target := obj(state, "generation_target")
	if len(target) == 0 && !review {
		query := artifactGoalExcerpt(str(obj(state, "semantic_plan"), "goal"), 1000) + ". " + artifactGoalExcerpt(str(original, "query"), 700)
		var problem string
		target, problem = q.artifactSelectTool(query, artifactSemanticGenerationCatalog(q.artifactPipelineCatalog(), state), !artifactSemanticPreserveStructuredSource(state))
		if problem != "" {
			return problem
		}
		if obj(target, "artifact_io")["input_kind"] == "value" {
			state["generation_target"] = target
		} else {
			target = nil
		}

	}
	if !review && artifactSemanticPreserveStructuredSource(state) && len(target) == 0 {
		return "Не найден контракт редактирования сохранённого структурированного макета; его нельзя подменять обычным текстовым файлом"
	}
	if len(target) > 0 && !review {
		input["value_schema"], input["content_instructions"] = artifactContentSchema(obj(target, "input_schema")), obj(target, "artifact_io")["content_instructions"]
		input["editable_value"] = validUUID(str(doc, "context_id"))
		artifactSemanticEditInput(input)
	}
	prompt := artifactSemanticStepPrompt + "\n" + chatSkillPreparationPrompt
	if len(obj(state, "failure")) > 0 && !review {
		prompt += artifactSemanticCorrectionPrompt
	}
	if review {
		artifactSemanticReviewInput(input)
		result := workflowClone(obj(state, "last_result"))
		// The corrected document is supplied once, in source. Keep all diagnostics.
		delete(result, "presentation")
		input["last_result"] = result
		prompt = artifactSemanticReviewPrompt + "\n" + chatSkillPreparationPrompt
	}
	repair := len(obj(state, "failure")) > 0 && boolean(input, "editable_value")
	notesRepair := false
	if repair && !review {
		notesRepair = artifactSemanticCorrectionInput(input)
		if str(input, "repair_focus") != "" {
			prompt += artifactSchemaCorrectionPrompt
		}
		if notesRepair {
			prompt = artifactSemanticNotesPrompt
		}
	}
	// Editing an already loaded structured document is followed by tool
	// inspection and a separate semantic review. Live replay showed prolonged
	// self-revision in reasoning here, while content review benefits from it.
	answer, err := q.analysisValue(AnalysisRequest{Purpose: "artifact_generate", Schema: "ChatSemanticArtifactStep", Prompt: prompt, Input: input, Reasoning: !notesRepair && (review || len(target) == 0)})
	if err != nil {
		state["step_failure_kind"] = "llm_response"
		return err.Error()
	}
	if answer["action"] == "write_text" && artifactSemanticPreserveStructuredSource(state) {
		return "Сохранённый структурированный макет изменяется через edit_value; обычный текст не заменяет его"
	}
	if answer["action"] == "edit_value" {
		if !boolean(input, "editable_value") {
			return "Для правки нужен загруженный рабочий макет"
		}
		before := obj(obj(input, "source"), "value")
		changes, problem := artifactSemanticContentChanges(before, answer["changes"])
		if problem != "" {
			state["step_failure_kind"] = "llm_response"
			return problem
		}
		after := chatContextPatchedValue(before, changes)
		if notesRepair {
			if problem := artifactSemanticNotesRepairProblem(before, after); problem != "" {
				state["step_failure_kind"] = "llm_response"
				return problem
			}
		}
		answer = M{"action": "write_value", "value": after}
	}
	switch str(answer, "action") {
	case "prepare_skills":
		q.chatPrepareSkills(answer, state, original)
		state["semantic_repeat"] = true
		return ""
	case "load":
		if validUUID(str(doc, "id")) {
			return "Исходник уже загружен; выполни текущий смысловой шаг"
		}
		state["document"] = q.artifactRevision(original, str(answer, "artifact_id"), 0, false)
		for _, pin := range workflowRecords(obj(state, "document")["skill_refs"]) {
			loaded, problem := q.chatPrepareSkillCall(M{"tool_id": "core.skills.read", "arguments": M{"skill_id": pin["id"]}}, state, original)
			if problem != "" {
				return problem
			}
			chatRememberSkill(state, loaded)
		}
		if problem := q.chatPrepareRequiredSkillResources(state, original); problem != "" {
			return problem
		}
		source := q.artifactSemanticLoad(original, obj(state, "document"))
		obj(state, "plan")["filename"] = obj(source, "file")["filename"]
		obj(state, "plan")["final_media_type"] = obj(state, "document")["media_type"]
		state["semantic_repeat"] = true
		return ""
	case "analysis":
		state["analyses"] = append(workflowRecords(state["analyses"]), M{"step": pick(step, "kind", "goal"), "text": answer["text"]})
		q.artifactEvent(original, "analysis.completed", M{"step": pick(step, "kind", "goal"), "text": answer["text"]})
		return ""
	case "continue":
		if review && validUUID(str(doc, "id")) && len(obj(state, "last_result")) > 0 {
			state["inspection_approval"] = M{"source_ref": pick(doc, "id", "revision"), "result_hash": hash(obj(state, "last_result")), "decision": answer}
			q.artifactEvent(original, "inspection.accepted", obj(state, "inspection_approval"))
		}
		return q.artifactSemanticContinue(original, state, answer)
	case "replan":
		// The review decision is complete; the correction LLM must be able to
		// write a new revision before the next inspection asks for a decision.
		state["inspection_review_pending"] = false
		delete(state, "inspection_approval")
		q.artifactEvent(original, "result.reviewed", M{"artifact": pick(doc, "id", "revision"), "decision": answer})
		state["failure"] = M{"kind": "review", "message": answer["reason"], "tool_result": state["last_result"], "source_ref": pick(doc, "id", "revision")}
		delete(state, "analyses")
		plan := M{"goal": obj(state, "semantic_plan")["goal"], "steps": answer["steps"]}
		state["semantic_plan"] = plan
		obj(state, "plan")["steps"] = answer["steps"]
		state["cursor"], state["semantic_repeat"] = 0, true
		state["repairs"] = num(state, "repairs") + 1
		delete(state, "bound_step")
		q.artifactEvent(original, "plan.created", M{"plan": plan, "revision": num(state, "repairs") + 1, "protocol": "semantic-v1"})
		return ""
	case "write_text", "write_value":
		if answer["action"] == "write_text" && len(target) > 0 {
			return "Для этого артефакта нужен рабочий макет write_value по предоставленной схеме"
		}
		if answer["action"] == "write_value" && len(target) == 0 {
			return "Для текстового исходника используй write_text"
		}
	default:
		return "Неизвестный результат смыслового LLM-шага"
	}
	name, content, media := str(answer, "filename"), str(answer, "text"), "text/plain"
	value := obj(answer, "value")
	var working M
	if answer["action"] == "write_value" {
		if len(target) > 0 {
			q.chatSkillArgumentDefaults(workflowRecords(state["skills"]), obj(target, "input_schema"), value)
		}
		name, content, media = str(value, "filename"), string(workflowJSON(value)), "application/json"
		if validUUID(str(doc, "context_id")) && hash(value) == hash(obj(input, "source")["value"]) {
			q.artifactEvent(original, "content.unchanged", pick(doc, "id", "revision"))
			if artifactSemanticUnchangedCorrection(state) {
				return "Исправление не изменило сохранённый макет; используй фактическую диагностику и другую компоновку"
			}
			return ""
		}
	}
	if name == "" || filepath.Base(name) != name || strings.ContainsAny(name, "\\\r\n\x00") {
		return "Для сохранения содержимого нужно простое имя файла с расширением"
	}
	if len(content) == 0 || len(content) > 2<<20 {
		return "Пустое или слишком большое содержимое артефакта"
	}
	plan := obj(state, "plan")
	plan["filename"], plan["final_media_type"] = name, semanticFilenameMedia(name)
	format := artifactFormat(str(plan, "final_media_type"), q.artifactPipelineCatalog())
	validation := M{"status": "generated", "format": format}
	if answer["action"] == "write_value" {
		name += ".json"
		format = artifactFormat(media, q.artifactPipelineCatalog())
		validation["format"] = format
	}
	file := q.saveToolFileMedia(M{}, M{"filename": name, "destination": "temporary"}, []byte(content), nil, true, media)
	problem := ""
	if answer["action"] == "write_value" {
		if len(target) == 0 {
			problem = "Не найден контракт рабочего макета"
		} else {
			problem = workflowSchemaProblem(obj(target, "input_schema"), value)
		}
		if problem != "" {
			validation["status"], validation["error"] = "invalid", problem
		}
		// An invalid draft is still structured working content. Preserve its
		// editable context and immutable snapshot for the next correction;
		// validation failure prevents execution, not persistence of the draft.
		id := str(doc, "context_id")
		if !validUUID(id) {
			id = newID()
			q.exec("INSERT INTO chat_context_items(id,session_id,title,value,skill_refs) VALUES($1,$2,$3,$4,$5)", id, q.previewSession(original), plan["title"], workflowJSON(value), workflowJSON(workflowRecords(state["skills"])))
		} else {
			current := q.chatContextRecord(id, q.previewSession(original), true)
			if num(current, "revision") != num(doc, "context_revision") {
				return "Рабочий макет изменён другим запросом; нужна актуальная версия"
			}
			q.exec("UPDATE chat_context_items SET value=$2,revision=revision+1,updated_at=now() WHERE id=$1", id, workflowJSON(value))
		}
		working = q.chatContextRecord(id, q.previewSession(original), false)
	}
	if validUUID(str(doc, "id")) && len(value) > 0 && len(obj(obj(input, "source"), "value")) > 0 {
		if !validUUID(str(obj(state, "repair_baseline"), "id")) {
			state["repair_baseline"] = pick(doc, "id", "revision")
		}
		before := obj(obj(input, "source"), "value")
		state["content_changes"] = artifactContentDelta(before, value)
	}
	state["document"] = q.artifactPublish(original, str(doc, "id"), int(num(doc, "revision")), str(plan, "title"), media, file, working, nil, validation, workflowRecords(state["skills"]))
	if problem == "" {
		state["semantic_edit_pending"] = false
		artifactSemanticPruneContentCorrections(state, value)
	}
	state["shown"], state["inspection_review_pending"] = false, false
	delete(state, "inspection_approval")
	state["text_content_pending"] = boolean(format, "readable") && (media == "text/plain")
	delete(state, "rendered")
	delete(state, "delivery")
	if problem == "" && len(workflowRecords(state["content_changes"])) > 0 {
		// Geometry changes need no extra model call. Substantive edits are
		// assessed against the saved pre-repair source before tools can deliver.
		problem = q.artifactReviewEditConsequences(original, state, step)
	}
	// Retain diagnostics of the previous revision until a tool validates the
	// replacement. A following LLM step may still need them to finish a repair.
	return problem
}

// The fallback itself is an executable host plan; it cannot claim successful
// conversion or inspection of a format for which no method exists.
func (q *request) artifactSemanticFallback(original, state M) bool {
	doc := obj(state, "document")
	if !validUUID(str(doc, "file_id")) {
		return false
	}
	format := obj(obj(doc, "validation"), "format")
	media := str(doc, "media_type")
	path := artifactDeliveryPath(media, validUUID(str(doc, "context_id")), q.artifactPipelineCatalog(), format)
	if len(path) == 0 {
		return false
	}
	state["fallback_steps"] = path
	state["fallback_cursor"] = 0
	delete(state, "bound_step")
	q.artifactEvent(original, "delivery.fallback", M{"source_ref": pick(doc, "id", "revision"), "steps": path})
	return true
}

func semanticResultProblem(value M) string {
	if value["ok"] == false {
		return "Инструмент сообщил об ошибке; диагностика сохранена в tool_result"
	}
	if status := strings.ToLower(str(value, "status")); status == "failed" || status == "error" {
		return fmt.Sprintf("Инструмент завершился со статусом %s; диагностика сохранена в tool_result", status)
	}
	return ""
}
