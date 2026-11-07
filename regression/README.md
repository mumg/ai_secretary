# Регрессионная проверка анализа писем

`cases/editor-response-truncated.json` — исправлена неполная передача PNG при завершении скрытого редактора. На синтетической диаграмме воспроизведён обрезанный JSON; после исправления получен и визуально проверен полный PNG. Добавлена локальная регрессия реального Electron-исполнителя с ответами 16 КиБ и 1 МиБ; автоматический набор пока не запускался.

`cases/llm-versioned-api.json` — исправлено добавление лишнего `/v1` к API с собственной версией. Регрессия проверяет генерацию, список моделей и диагностику на одном адресе; целевой набор прошёл.

`cases/folder-knowledge-repeated-resource.json` — исправлено повторное чтение
справочников при анализе папок. Добавлена исполняемая проверка сохранения памяти
после повторов в одном и нескольких ответах модели и исправления цитат; тесты
пока не запускались. После локальной установки исходные проблемные документы
обработаны успешно, статус папки сменился на ожидание индексации без ошибок.

`cases/mail-ticket-thread-retrieval.json` — ожидает исправления. Письма одной заявки
с разными исходными ID цепочки не связываются; требуется поиск кандидатов по
номеру и через RAG с проверкой связи. Исполняемая регрессия пока не добавлена,
сценарий пропускается и не считается пройденным.

`cases/chat-reaction-created-task.json` — реализован, включён в обязательный прогон. Разговорная реакция
создавала задачу на подтверждение. Добавлена независимая LLM-проверка кандидатов
батча и сохранение решения для анализа назначения; настоящая просьба вопросом
не отсекается произвольным порогом confidence. Исполняемые проверки перечислены
в сценарии и подключены к `TestReportedProcessingRegressions`. Новые серверные
проверки прошли отдельно и в полном серверном наборе с детектором гонок.

`cases/editor-save-chat-preview-stale.json` — ожидает проверки. После сохранения
в редакторе обновлялась отдельная миниатюра, а основной предпросмотр чата оставался
старым. Добавлены проверки обновления карточки/скачивания/ревизии, ожидания PNG
и отсутствия дубликата. Автоматические проверки веба и серверного API прошли при подготовке выпуска;
живая проверка редактора после установки ещё требуется.
Добавлены проверки передачи ошибки рендеринга при сохранении с закрытием и
автоматического рендера отсутствующего PNG, индикатора и компактной панели действий.
Эти новые проверки ещё не запускались.

`cases/local-embedding-http400-diagnostics.json` — ожидает проверки. Добавлены
сценарии диагностики HTTP 400, проверки GPU, очередей и безопасного ремонта
в `local-maintenance.test.cjs`, `embedding.test.cjs`, `local-models.test.cjs`
и `local_model_tools_test.go`. Автоматические проверки прошли при подготовке
выпуска; причина HTTP 400 на сообщённой установке пока не установлена.

`cases/calendar-invitation-occurrence-list-duplicate.json` —
письмо-приглашение серии и конкретный экземпляр календаря Exchange отображаются
одной встречей в списке, плане, мобильной реплике и аналитике. Исходные записи
и привязанные итоги сохраняются, прежние ссылки открывают календарный экземпляр.
Добавлены `TestCalendarInvitationAliasesRequireVerifiedOccurrence` и
`TestCalendarInvitationDuplicatesAcrossListsAndResultLinks`; проверки не запускались
по указанию пользователя, прохождение регрессионного набора пока не подтверждено.
После локальной установки API показывает по одному экземпляру для двух
сообщённых пар; прежние ссылки приглашений открывают календарные записи.

`cases/chat-confluence-url-read.json`: анализ страницы по URL использует
настроенное подключение Confluence, даже когда в локальном архиве нет копии.
Проверяются передача вызова плагину, доступность читателя в большом каталоге,
изоляция подключений, полное постраничное чтение и смена версии
(`TestChatConfluenceURLReadsPluginBeforeArchive`, `plugins/confluence/reading.test.mjs`).

`cases/generated-outgoing-mail-reanalysis.json`: копии отправленных Секретарём
писем повторно проходили анализ. Проверки исключения, возобновлённых этапов,
загрузки метки Exchange и входящих копий покрывают удалённые квитанции,
пересмотр фильтров, миграцию старых записей и сохранение обработки независимых
ответов. Полные имена проверок перечислены в сценарии; они включены в локальный
набор `TestReportedProcessingRegressions`.

Подтверждение уже сохранённых изменений процесса в прошедшем времени:
`cases/workflow-saved-confirmation.json`
(`TestChatWorkflowSummaryPublicationRoutesBeforeArchive`, отдельный браузерный
прогон `TestWorkflowBrowserJourney`).

`cases/chat-preview-source.json`: после показа схемы исходник доступен на следующем ходе через ссылку предпросмотра. Проверяются точное чтение, пагинация и изоляция разговоров.

## Случаи живой проверки AI-чата

`cases/chat-memory-forget.json`: живой прогон выявил отсутствие инструмента
удаления знаний. Отдельные проверки покрывают удаление выбранной записи,
актуальную версию, область проекта, очистку индекса и запрет восстановления.
Полный цикл на подключённой модели проверяется сценарием памяти
`TestLiveChatUserJourneys/memory_save_recall_forget`.

`cases/chat-memory-targeted-read.json`: адресное чтение факта за первой
страницей памяти без последовательного перечитывания всей записи; читатель
возвращает подсказку с идентификатором записи, а не запуска другого инструмента.

`cases/chat-long-source-search-limit.json`: длинное сообщение ошибочно
передавалось целиком в поиск с пределом 8000 символов. Проверяется переход
к чтению исходника инструментальным процессом без обрезки текста.

`cases/chat-auto-compaction.json`: удержание старых фактов, поздних исправлений и
ограничений в длинном разговоре, последовательное чтение, перезапуск, сброс и
изоляция сессий. Реальная выбранная модель проверяется тестом
`TestLiveChatCompactionRetainsFactsAndLaterCorrection` с тегом `live_llm`; рабочая
база приложения используется только для чтения профиля подключения.

`cases/chat-preview-context-memory.json`: рендеринг до выбора имени PPTX,
идемпотентные правки рабочей памяти, изоляция сессий и отдельный вызов сборщика.
Автоматический набор проверяет контракт и оркестрацию; реальные ответы LLM
проверяются отдельно через опциональный тег `live_llm`.

## Случаи, о которых сообщил пользователь

`cases/chat-architecture-format-selection.json`: ожидает проверки выбора формата
реальной LLM после установки архитектурного навыка. Пропуск навыков в составе
настольной поставки исправлен; одна успешная установка не подтверждает
устранение подмены архитектурной диаграммы презентацией.

`cases/chat-tool-grammar.json`: отказ грамматики Ollama после рассуждений;
проверяются транспортная совместимость, исходные серверные ограничения и
классификация ошибки. `cases/chat-first-response-sections.json` также
проверяет сохранение всех публичных секций между повторами и после ошибки
следующего вызова.

`cases/chat-discovery-latency.json`: готовый шаг discovery мог ожидать
резервный таймер после отката конкурентной попытки без NOTIFY. Проверяются
продолжение после снятия блокировки, отсутствие быстрого опроса в простое
и при паузе, реальное асинхронное чтение возможностей и прямой маршрут
общего обзора. Классификация подключённой моделью проверяется отдельно;
проверка полного установленного состава сохраняет чтение каталогов.

`cases/chat-processing-isolation.json`: чат задерживался общей фоновой
обработкой. Проверяются отдельные исполнители и подключения БД при насыщении
фонового пула, скользящее пенальти на 30 секунд после выделения слота и
завершения вызова чата, продление при следующем обращении, автоматическое
возобновление фона после истечения срока и независимость подключений LLM.

`cases/chat-first-response-sections.json`: самодостаточная просьба проходила
ненужный поиск перед коротким ответом. Проверяются прямой маршрут, один
успешный вызов с потоковыми публичными секциями, уникальные разделители
попыток, границы UTF-8 и сетевых фрагментов, экранирование буквальных маркеров,
скрытие управляющего JSON и завершение по END без закрытия сокета провайдером.
Подключённая модель проверяется отдельно на вымышленном запросе, без изменения
данных установленного приложения.

`cases/chat-review-missing-candidates.json`: вопрос о нескольких найденных людях
не показывал самих кандидатов. Проверяются различимые подписи и описания в
диалоге и кнопках, выбор сохранённого значения и свободное уточнение условий.
Решение модели проверяется отдельно `TestLiveChatAmbiguousPeopleOffersKnownCandidates`
на вымышленных контактах; исполняемый сценарий включён в
`TestReportedProcessingRegressions`.

`cases/macos-chat-worker-priority.json`: чат оставался на начальном этапе
при свободной модели из-за класса `Background` у службы worker.
Проверка определения LaunchAgent в `platforms/macos/tests/services.test.cjs`
требует обычный класс `Standard`, сохраняя независимость служб и секреты в
отдельных файлах. Включена в `TestReportedProcessingRegressions`.

`cases/chat-notify-delivery.json`: готовый ответ задерживался при доставке в чат.
Проверяются отсутствие опроса состояния в простое, `COMMIT`/`ROLLBACK`, адресная
доставка двум клиентам, изоляция схем, восстановление после разрыва `LISTEN`,
точный срок запланированного продолжения и немедленное выполнение готового шага
агента. Сценарий включён в `TestReportedProcessingRegressions`.

`cases/chat-latest-meeting-chronology.json`: последнее заседание определяется
по дате первичной расшифровки, а не пересылки старого решения. Хронология
первичных источников сохраняется при сокращении фрагментов. Предупреждение
о смысловом поиске учитывает успешные уточняющие запросы после отказа первого.
Проверки включены в `TestReportedProcessingRegressions`; подключённая модель
проверяется через `TestLiveChatLatestMeetingUsesPrimaryChronology` на вымышленных
данных в отдельной базе.

`cases/chat-ambiguous-abbreviation-and-empty-context.json`: уточнение сокращения
проверяется поиском по архиву и базе знаний в выбранном проекте. Пустой контекст
чата не заменяет сведения о выполненном поиске и не доказывает отсутствие
документов в системе. Проверки включены в `TestReportedProcessingRegressions`.
Живой сценарий `TestLiveChatAbbreviationAndEmptySearchStayGrounded` проверяет
на подключённой модели ответ по источнику и ответ без подходящих материалов
в изолированной базе с вымышленными данными.

`cases/chat-delete-restores-prompt.json`: после удаления последнего разговора
старый промпт больше не восстанавливается в поле ввода. Проверки отправки,
явного создания чата, ошибок и сохранности черновиков других разговоров
включены в `TestReportedProcessingRegressions`.

`cases/confluence-pptx-ole-extraction.json`: индексация Confluence получала
HTTP 502 на PPTX со встроенными OLE-объектами. Обезличенная проверка
`Confluence PPTX extraction` извлекает текст и заметки, пропускает бинарные
объекты и проверяет сохранение защиты архива; включена в локальный набор
`TestReportedProcessingRegressions`.

Ожидает полного живого прогона `cases/presentation-native-line-spacing.json`:
PPTX должен использовать тот же абсолютный межстрочный шаг, что и предпросмотр.
Пятистрочный блок с минимальной рекомендованной высотой не выходит за границы
фона и внутренних отступов; кегль и текст сохраняются.

Ожидает полного живого прогона `cases/presentation-filled-callout.json`:
плашка не должна подменяться жирным текстом, а отсутствие полей заливки в
контракте не должно вести к повторению неподдерживаемого действия. Автоматически
проверяются видимая заливка, отступы и вписывание текста в PNG и редактируемом PPTX.

Ожидает повторной живой проверки `cases/presentation-text-fit-retry.json`:
при отказе рендера модель меняла соседние блоки, оставляя высоту проблемного
неизменной. Office должен сообщать пригодное вычисленное `h`, а навык —
направлять к адресному исправлению отказавшего поля.

Ожидает повторного полного живого прогона `cases/presentation-style-confirmation.json`:
пробный рендер другого оформления не должен обходить отдельное согласование
отступления от методики MWS. Проверка C-gradient контролирует тему, версию
рабочего макета и отсутствие незапрошенного предпросмотра.

Ожидает повторного полного живого прогона `cases/presentation-explicit-title-duplication.json`:
явный заголовок 26 pt и заголовок ниже верхней полосы не должны дублироваться
автоматическим в PNG и PPTX.
Проверяется сам рендерер Office без частных правил оформления в ядре.

Ожидает полного живого прогона `cases/chat-completion-without-progress.json`:
обычное чтение и отказ инструмента не должны тратить время на повторные
проверки завершённости при неизменном подтверждённом результате.

Ожидает повторной живой проверки `cases/plugin-input-diagnostics.json`: SDK
скрывал безопасную причину отказа рендерера, и чат повторял неудачные вызовы.
Проверяется исправление макета по конкретной ошибке без потери исходных данных.

`cases/generic-preview-source-contract.json`: общий контракт изображений проверен
на реальных PlantUML и Mermaid, передаче PNG в другой плагин, сохранении исходников
и продолжении диалога. Одностраничный PNG проверен как самостоятельный итог.
Проверки транспорта и жизненного цикла входят в исполняемую регрессию.

Ожидает полного живого прогона `cases/presentation-minimum-font-and-image-fit.json`:
минимальный шрифт и пропорции проверяет Office, значения задаёт навык.
Частные правила оформления в ядро не добавляются.

Ожидают повторной живой проверки: `cases/chat-invalid-continuation.json` —
ошибочная ссылка модели на прежнее поручение прерывала уточнение после
компактификации; `cases/presentation-unrendered-design-description.json` —
объяснение приписывало пустому слайду список и таблицу из заметок.
Проверки ссылок покрывают оба транспорта и сохранность границ чата;
окончательная проверка описания макета выполняется в полном плане презентаций.

Ожидает полного живого подтверждения различение исходной жалобы и нового
замечания после применённой правки: `cases/chat-applied-change-replayed.json`.
Проверяются причинная версия указаний, поздние результаты и фактический выбор
следующего действия подключённой моделью.

Ожидает подтверждения полного живого прогона исправление цепочки сохранений
координат без показа: `cases/presentation-edit-save-loop.json`. Узкое
воспроизведение — `TestLiveChatLayoutCorrectionReachesPreview`; успешная
проверка одного хода не заменяет `tests/plans/presentations.md`.

Ожидает живой проверки сохранность всех пунктов при подготовке презентации:
`cases/chat-presentation-source-coverage.json`. Полный текст в заметках
проверяется на уровне PPTX, но это ещё не подтверждает точность работы LLM.

Повторное чтение индекса большого макета вызывало паузу без ответа:
`cases/chat-context-overview-loop.json`. Проверяются графика в индексе,
переход к чтению страницы и сохранность параллельно прочитанных частей.

Диаграммы использовали цвета вне заданной темы:
`cases/presentation-chart-theme-palette.json`. Проверяются SVG предпросмотра
и реальные цветовые элементы PPTX.

Презентация бесконечно ожидала принятия файла из-за разных лимитов JSON:
`cases/chat-presentation-file-transport.json`. Проверяются совместимость старого
результата больше 4 МиБ, передача ровно 2 ГиБ через папку, независимая копия
ядра, изоляция плагинов и очистка с учётом ссылок сессий.

Продолжение подготовки презентации теряло методику навыка:
`cases/chat-presentation-skill-continuation.json`. Проверяются сохранение связи
методики с макетом, восстановление после перезапуска, отключение навыка и
изоляция разговоров.

Просьба показать одну страницу сокращала весь порученный макет до неё:
`cases/chat-partial-preview-full-draft.json`. Проверка завершения получает
актуальный индекс сохранённого макета отдельно от успешного результата рендеринга.

Сводка чата МТС Линк сливалась в один длинный абзац:
`cases/mts-chat-summary-markdown.json`. Проверяются форматирование модельного
результата, сохранение Markdown, совместимое отображение старых сводок и
отрисовка заголовков и списков. Примеры обезличены.

Повтор создания файла после подключения инструментов уходил в поиск по архиву:
`cases/chat-retry-after-tools-installed.json`. Проверяются сохранение длинного
поручения на кириллице, связанные пары истории и маршрутизация явного повтора;
новые самостоятельные поручения не наследуют старую цель.

В карточке переписки оставался встроенный AI-чат:
`cases/thread-chat-navigation.json`. Проверяется переход по кнопке в новую
контекстную сессию, защита от двойного нажатия и сохранение предыдущих чатов.

Markdown в сообщениях пользователя и репликах чата показывался исходным текстом:
`cases/chat-message-markdown.json`. Браузерная проверка покрывает заголовки,
списки, таблицы, цитаты, код, повторное открытие и безопасное отображение.

Презентация содержала наложенные заголовки и выдавала рекомендации за поручения:
`cases/office-presentation-generation.json`. Проверяются XML слайдов и передача
первичного текста в обе проверки документа, даже при ошибочном резюме.

Файл открывал диалог скачивания вместо редактора:
`cases/generated-file-native-open.json`. Проверяются отдельные временные версии,
открытие рабочей копии системным приложением и защита нативного интерфейса.

Созданный файл показывался текстом Markdown с неработающей ссылкой:
`cases/chat-generated-file-link.json`. Проверяется кликабельное имя файла,
убранная подпись и защита от произвольных относительных и опасных URL.

Счётчик времени продолжал идти в приостановленном чате:
`cases/chat-paused-clock.json`. Проверяются время приостановки в live-событии,
заморозка счётчика при тиках и повторном рендеринге и продолжение отсчёта
после возобновления.

Повторное чтение ресурсов навыка вместо создания презентации:
`cases/skill-resource-read-loop.json`
(`TestSkillUnicodeResourcePagesReachChatWithoutReadLoop`,
`TestSkillOldResourcePageRetainsFileCursor`,
`TestSkillLargeInventoryRemainsAvailableToChat`). Проверяются длинные русские
порции, переход по курсору без потери текста и сохранение исходного file_id
при сворачивании старой страницы.

Приоритет свежих цепочек после полной первичной загрузки с обработкой начала
перед ответами: `cases/mail-newest-thread-first.json`. Проверяются полный и
прерванный backfill, цепочки с перемежающимися датами, новые ответы, родительские
ссылки и параллельные обработчики. Прежний `chronological-mail-import.json`
сохраняет барьер загрузки, а общий порядок по источнику заменён приоритетом цепочек.

Нечитаемый JSON знаний и отсутствие возврата к AI-чату:
`cases/knowledge-analysis-presentation.json`
(`TestKnowledgeAnalysisMarkdownPreservesRawAndPagination`,
`TestKnowledgeMarkdownMeetingAndOrdinaryDocuments`, браузерные сценарии
`knowledge` в `platforms/web/tests/ui.test.cjs`). Проверяются читаемые разделы,
пагинация без потерь, сохранение исходного индекса, безопасный Markdown,
возврат через оригинал к тому же чату, черновику и позиции чтения.

Цикл успешных ответов резюме чата из-за ложного сброса watchdog:
`cases/chat-summary-watchdog-loop.json`
(`TestSlowChatSummarySurvivesWatchdogRecovery`,
`TestNewChatMessageDuringSummaryRemainsPendingForNextWholePass`). Проверяются
активный долгий ответ, единственная фиксация снимка без повторной генерации,
сохранение новых сообщений и восстановление действительно потерянного владельца.

Прежняя настройка LLM не видна в списке подключений после обновления:
`cases/llm-legacy-connection-migration.json`
(`TestLegacyLLMConnectionSurvivesHistoricalUpgrade`,
`TestLegacyLLMConnectionSurvivesDefaultSwitch`,
`TestLegacyLLMConnectionPreservesFileInheritance`,
`TestLegacyLLMConnectionEditScopesCredentials`,
`TestLegacyLLMDefaultsStayVisibleWithBundledRuntime`). Проверяются настоящие
миграции со схем 0058, 0062, 0076 и 0099, сохранение параметров и ключа, отсутствие
фонового копирования настроек, редактирование и запрет переноса ключа на другой
API-адрес. Браузерный прогон проверяет карточку и единственный вариант default
в каскаде (`platforms/web/tests/llm-routing.test.cjs`).

Ложное устаревание фоновой обработки при занятом обслуживании очередей:
`cases/worker-main-stale-maintenance-heartbeat.json`
(`TestWorkerMainStatusUsesIndependentHeartbeat`,
`TestWorkerWatchdogStatusDoesNotReportMissingHeartbeatHealthy`). Проверяются
единая карточка со свежим независимым heartbeat, работа без старой записи
обслуживания и сохранение предупреждений при настоящем сбое или потере связи.

Массовые короткие таймауты каталога, ошибочно подписанные индексацией базы знаний:
`cases/tool-catalog-embedding-short-timeout.json`
(`TestToolCatalogSlowEmbeddingMakesProgress`,
`TestToolCatalogColdSearchDoesNotBuildVectors`,
`TestToolSearchIndexesIncrementallyAndReusesContractVectors`). Проверяются
медленный успешный ответ, сохранение векторов, пауза после завершения партии,
отсутствие холодной индексации при поиске и отдельные виды запросов в истории.

Windows Support отклоняет обновлённую схему БД и неверно считает очередь резюме:
`cases/windows-support-schema-compatibility.json`
(`TestDiagnosticQueriesAgainstSyntheticDatabase`, `tools/support/test-database.py`).
Проверяются настоящие схемы `0092`–`0099`, текущие и ожидающие резюме переписок,
синхронизация источника, отказ от неизвестных и некорректных ревизий, только
чтение и отсутствие личных данных в агрегатах.

Лишнее создание конференции, повторная передача расшифровки и неточный итог:
`cases/chat-followup-meeting-efficiency.json`
(`TestChatFollowupReviewContextsRetainGroundingWithoutTranscript`,
`TestChatCompactMeetingSourceRemainsReadableOnDemand`, отдельно включаемый
`TestLiveChatFollowupUsesExistingLinkAndHonestDraftResult`). Проверены краткий
контекст всех проверяющих, сохранение исходника для чтения и семантический выбор
на настроенной модели с обезличенными данными. Живой тест не исполняет
предлагаемые внешние действия; его время не является гарантией скорости
произвольного пользовательского запроса.

Нечитаемая повестка календарного события: `cases/calendar-markdown-body.json`
(`TestCalendarEventMarkdownSurvivesEWS`,
`TestCalendarEventPlainAndEmptyBodyRemainReadable`,
`TestCalendarDraftRuleOverridesInvitationsAtEveryStage`). Проверяются HTML в
запросе Exchange, Markdown, экранирование, оба режима доставки и простой текст.

Организатор пропадает из получателей резюме:
`cases/meeting-summary-organizer-recipient.json`
(`TestMeetingSummaryRecipientsIncludeOrganizerExceptSender`,
`TestMeetingSummaryManualMailSendsRegardlessOfAutomation`). Проверяются организатор,
отличный от отправителя, единственный адресат, повторы и фактический запрос Exchange.

Приглашения обходят правило черновиков и получают неявную зону UTC:
`cases/calendar-drafts-timezone.json`
(`TestCalendarDraftRuleOverridesInvitationsAtEveryStage`,
`TestWindowsTimeZoneUsesCLDRAndAliases` в пакете адаптера). Проверяются подготовка,
согласование, очередь, изменение настройки перед записью и корректный XML зоны.

Сводный подбор времени для 50 участников:
`cases/calendar-ranked-daily-search.json`
(`TestCalendarBestDayUsesExactBoundariesAndReportsBlockers`,
`TestCalendarFindTimeRanksFiftyPeopleAndResumesWithoutRawCalendars`). Проверяются
точные границы, ранжирование, список занятых, ранняя остановка, перезапуск,
лимит ответа и отсутствие полной сетки календарей в результате.

Пустое подтверждение создания встречи: `cases/calendar-approval-details.json`
(`TestCalendarApprovalShowsEffectiveParametersAndBindsExecution`,
`TestDynamicChatCalendarGatePresentsDetailsInDialogue`, проверка карточки в
`platforms/web/tests/ui.test.cjs`). Проверяются серверные параметры, местное
время, приглашения, старые карточки, сохранение выбранного времени и отказ от
исполнения изменённых после согласования параметров.

Отказ до исполнения ошибочно запрещает повтор после согласия, а `blocked`
отклоняется из-за недостижения цели: `cases/chat-preflight-retry-blocked.json`
(`TestDynamicChatDeniedActionCanRetryAfterApprovalButExecutedActionCannot`,
`TestDynamicChatBlockedCompletionChecksBlockerInsteadOfAchievement`,
`TestChatCompletionFeedbackRevisionRetiresOldIssuesOnce`). Проверяются новый
контроль разрешений после согласия, одно фактическое выполнение, запрет
дублирования и однократное обновление устаревшей обратной связи.

Ложный конфликт соседних встреч и потеря обычного подтверждения:
`cases/calendar-boundary-confirmation-loop.json`
(`TestCalendarCreationIgnoresAdjacentEventsButBlocksOverlap`,
`TestChatConfirmationReturnsExplicitDecisionAcrossRestart`). Соседние события
не мешают записи; фактическое пересечение и неизвестная занятость блокируют её.
Подтверждение и отказ возвращаются явно; старый пустой результат восстанавливается
только из сохранённого решения, без повторного согласования и отправки.

Неполные вызовы без `tool_id` и скрытая причина блокировки:
`cases/chat-tool-call-contract-and-blocked-reason.json`
(`TestDynamicChatPlanRequiresExecutableAction`,
`TestDynamicChatRequiresModelCompletionAssessment`,
`TestDynamicChatBlockedShowsBasis`, `TestDynamicChatNoProgressPausesAcrossRestart`).
Проверяются отдельные формы действий, доступные идентификаторы, пояснение `basis`
в ответе и фактическая ошибка в сообщении защитной паузы.

Ложное отсутствие адресной книги при сокращённой выборке инструментов:
`cases/chat-tool-discovery-subset.json`
(`TestDynamicChatDiscoversAddressBookOutsideToolSubset`). Проверяются постоянно
доступный поиск полного каталога, общий исполнитель workflow, передача найденных
контрактов следующему шагу и настоящий поиск синтетического контакта.

Модель расширяет запрос дополнительным действием, а ядро заранее определяет
предметные критерии вместо анализа моделью: `cases/chat-model-defined-objective.json`
(`TestDynamicChatPlanRequiresExecutableAction`,
`TestDynamicChatRejectsExpandedGoalBeforeExecuting`,
`TestDynamicChatModelDefinesGoalAndCriteriaAcrossRestart`,
`TestDynamicChatRequiresModelCompletionAssessment`,
`TestDynamicChatCorrectionRevisesModelUnderstanding`,
`TestDynamicChatChecksActionScopeWithoutOwnerRules`,
`TestChatCalendarAvailabilityUsesToolsWithoutInvitations`). Проверяются исходный
запрос, определяемые моделью критерии, первый исполняемый шаг, восстановление,
оценка завершения и отклонение незаказанных внешних действий.

AI-чат бесконечно повторяет план вместо выполнения инструментов:
`cases/chat-agent-planning-loop.json` (`TestDynamicChatNoProgressPausesAcrossRestart`,
`TestDynamicChatProgressWarningRecoversWithTool`, `TestDynamicChatAwaitsCorrelatedRepliesAcrossRestart`).
Проверяются одинаковые и меняющиеся планы, повторный поиск и недопустимые вызовы,
обратная связь модели, защитная пауза, восстановление после перезапуска и продолжение
через единое поле чата; ожидания не расходуют лимит решений без продвижения.

Ответ об отсутствии доступа к календарям из устаревшей установленной сборки: `cases/chat-calendar-access.json` (`TestChatCalendarAvailabilityUsesToolsWithoutInvitations`, `TestExchangeAvailabilityPartialUnknownAndDeterministicSlots`). Проверяются обнаружение инструментов, определение владельца календаря, чтение занятости трёх участников, расчёт общих окон и отсутствие записи событий и приглашений. Версию запущенного приложения и наличие каталога проверяют после установки.

Поиск адресатов через Exchange и плагины: `cases/address-book-recipients.json` (`TestAddressBook*`, `TestPluginAddressBook*`). Проверяются локальный приоритет, все источники, тёзки, неполные результаты, ручные имена, приватный обработчик SDK и поиск контактов AI-чатом без генерации почты.

Застрявшее на вид определение категории AI-чата при занятом провайдере: `cases/chat-intent-provider-wait.json` (`TestChatIntentReportsProviderQueueAndResumes`, `TestFixedLLMQueueObserverStopsOnCancellation`, `TestChatLLMPriorityAcrossProcessesAndDocumentStages`). Проверяются явное ожидание слота, восстановление этапа при допуске, завершение ответа, приоритет и отмена.

Контроль зависших обработчиков и готовой очереди: `cases/worker-watchdog-recovery.json` (`TestWorkerWatchdog*`, `TestWorkerSupervisor*`, браузерная проверка `watchdog status`). Проверяются восстановление без повтора готового анализа, отдельный пул БД, защищённые строки, пауза, внешние эффекты, активная LLM, независимость провайдеров, отмена и замена не отвечающего дочернего процесса.

Пустая LLM и очередь писем за прерванным завершающим шагом: `cases/workflow-abandoned-claim.json` (`TestWorkflowAbandonedClaimRecoversWithoutRepeatingCompletedSteps`, `TestWorkflowActiveTransactionPreventsLeaseRecovery`, `TestWorkflowFreshClaimBoundedAndFormerOwnerCannotRecordFailure`). Проверяются короткие новые аренды, восстановление старой получасовой или отсутствующей аренды, сохранение завершённых результатов, защита живого исполнителя блокировкой строки и отсечение ошибок прежнего владельца.

Застрявший баннер «Нет соединения» при живой статистике после возврата в окно: `cases/realtime-offline-banner.json` (`platforms/web/tests/ui.test.cjs`: `fresh status after returning`, `initial page checks status`, `brief reconnects`, `suspending a hidden page`). Свежий статус текущего сокета синхронно восстанавливает индикатор и скрывает баннер; устаревшие кадры и посторонние REST-ответы не маскируют настоящий обрыв.

Ожидание LLM после сна компьютера: `cases/llm-wake-timeout.json` (`TestLLMIdleTimeoutAfterSleep`, `TestLLMWakeTimeoutReleasesProviderSlot`, существующие проверки активного потока и отмены). Моделируется прошедшее время сна при будущем монотонном дедлайне: зависший HTTP-запрос отменяется, следующий запрос того же провайдера выполняется без перезапуска; поздние данные и перевод часов назад не продлевают ожидание.

Переполнение группового чата из-за повторяющихся списков участников: `cases/chat-context-repeated-participants.json` (`TestConversationContextPreservesParticipantsWithoutRepeatedEnvelope`, `TestConversationContextOverflowSplitsAndResolvesAcrossMessages`). Проверяются точное восстановление участников и ролей, исходные отправители и ID, отказ сервера, адаптивное разбиение, полное покрытие сообщений, совместная проверка удалённой отмены и завершение очереди без ложной задачи.

Склонение несклоняемых фамилий в заголовках личных чатов: `cases/personal-chat-surname-inflection.json` (`platforms/web/tests/plugin-person-names.test.cjs`, `plugins/mts_link/chat.test.mjs`, `TestPluginConversationTitlesPreserveContentSourceAndAnalysis`). Проверяются роли частей ФИО, женские фамилии на согласную, русские окончания `-ых`/`-их`, составные фамилии, неизвестный грамматический класс, упаковка правил SDK и исправление старых заголовков без повторного анализа сообщений.

Независимые очереди провайдеров без глобальной блокировки ожидающим чатом: `cases/llm-provider-queues.json` (`TestProviderQueuesDoNotBlockOtherProviders`, `TestQueuedLLMUsesCurrentDefaultWithoutInterruptingRunningRequest`, `TestChatLLMPriorityAcrossProcessesAndDocumentStages`). Проверяются одинаковые и разные протоколы, отдельные процессы, этапы документа и общий лимит явного подключения с его псевдонимом по умолчанию.

Отказ Ollama с `exceeds the available context size` и другие конверты ошибок провайдеров: `cases/llm-provider-context-refusal.json` (`TestProviderContextErrorEnvelopes`, `TestProviderContextRefusalRecoversWholeDocument`). Проверяются точные коды, HTTP 400/413/422/500, JSON/NDJSON/SSE HTTP 200, переход к обработке полного документа и отсутствие повторов исходного отказавшего запроса; квоты, память, обрезанный выход и отражённый вход не должны запускать разбиение.

Общий батч МТС Линк и других провайдеров с отправителями и проверенными ID всех сообщений-оснований для задач и поручений: `cases/chat-batch-message-sources.json` (`TestConversationBatchesKeepSendersAndAllTaskAssignmentSources`, `TestConversationSenderUsesSourceIdentityWithoutMergingNamesakes`, проверки SDK и переходов к исходникам в веб-интерфейсе). ID из старого контекста и неизвестные ID не создают новых результатов.

Целое резюме чата и backfill до добавления источника без процессов отдельных сообщений: `cases/chat-conversation-backfill.json` (`TestChatHistoryBackfill*`, `TestNewChatMessageDuringSummary*`, `TestWholeChat*`, отображение в `platforms/web/tests/ui.test.cjs`). Проверяются 160 сообщений одним запросом, ошибка незавершённой загрузки, новые и поздние сообщения, отсутствие повторов на релизе и переименовании, источники задач, фильтры и переход со старых процессов.

Чат с AI получает следующий свободный слот раньше фона, включая внутренние этапы длинного документа и отдельные процессы API/worker: `cases/ai-chat-priority.json` (`TestChatLLMPriorityAcrossProcessesAndDocumentStages`, `TestChatWorkflowPriorityAndPauseExemption`, `TestExpiredOrCancelledChatDoesNotBlockBackgroundLLM`). Выполняющийся запрос сохраняется, пауза фона не останавливает чат.

Личные переписки МТС Линк получают готовое название от плагина по человеческому имени: `cases/mts-personal-chat-titles.json` (`plugins/mts_link/chat.test.mjs`, `TestPluginConversationTitlesPreserveContentSourceAndAnalysis`). Проверяются логин и ID в метаданных, неизменность групп, обновление заголовка без повторной загрузки и анализа, изоляция источников.

Очередь выбирает текущую модель при запуске, включая смену модели и каскада во время ожидания и паузы: `cases/llm-queue-current-model.json` (`TestQueuedLLM*`, `TestPausedLLMResolvesModelAfterResume`). Выполняющийся запрос не прерывается; отмена ожидания не оставляет занятого слота.

Контекст задаётся сервером; полный документ при переполнении проходит перекрывающиеся части, общее сопоставление и совместную проверку оригиналов: `cases/llm-document-context-overflow.json` (`TestDocumentOverflow*`). Проверяются удалённая отмена первоначального предложения, полное покрытие исходного текста, защита цитат и ссылок, иерархическое объединение и восстановление checkpoints. Новое требование заменяет автоматическое расширение окна из прежних случаев.

Имена разных авторов у служебного ящика не создают ложную неоднозначность с личным адресом: `cases/person-directory-shared-mailbox.json` (`TestPersonDirectorySharedMailboxDoesNotIdentifyAuthors`). Сохраняются настоящие однофамильцы, исходные сведения и ручные подтверждения.

Сопоставленная по почте запись и неоднозначная запись с тем же именем показывают основания и кандидатов без автоматического объединения персон: `cases/person-directory-resolution-details.json` (`platforms/web/tests/persons.test.cjs`).

Долгая обработка остаётся диагностическим счётчиком и не вызывает общую ошибку без полезного действия для пользователя: `cases/stalled-processing-diagnostic.json` (`TestStalledProcessingRemainsDiagnostic`). Ошибки других компонентов продолжают влиять на общий статус.

Ожидание возобновлённых процессов в очереди не считается зависанием обработки: `cases/queued-workflow-processing-status.json` (`TestQueuedWorkflowIsNotStuckProcessing`).

Превышение загруженного контекста LM Studio внутри успешного HTTP-ответа: `cases/lmstudio-stream-context-error.json` (`TestLMStudioContextErrorInSuccessfulHTTPStream`); причина сохраняется в статистике без выдачи исходного текста и без повторов неизменённого запроса.

Завышенная оценка входа не ограничивает ответ удалённой модели и не блокирует её запрос: `cases/llm-unbounded-output.json` (`TestRemoteLLMDoesNotCapAnswerOrRejectEstimatedContext`, `TestLLMAutomaticTokenLimitDoesNotRestartGeneration`).

Только явные запросы процессов в «Рецензии», без дублирования задач и поручений по статусам: `cases/review-workflow-only.json` (`TestReviewContainsOnlyExplicitWorkflowConfirmations`, `TestImplicitReviewMigrationPreservesTasksAndExplicitReviews`).

Варианты произношения терминов в транскрипте без пополнения словаря:
`cases/terminology-pronunciation.json` (`TestTermCorrectionPreservesTranscriptStructure`,
`TestGeneratedPronunciationOnlySuggestsNearMatch`,
`TestTerminologyCorrectionDoesNotLearnFromTranscript`).

Единое окно отладки LLM в реальном времени без собственного буфера воспроизведения (отдельный журнал ошибок описан ниже):
`cases/llm-live-debug.json` (`TestLLMDebugHubHasNoHistoryAndNeverBlocksModel`,
`TestLLMDebugLiveStreamIncludesAllCallsAndPersistsNothing`).

Поток рассуждений LM Studio виден до завершения ответа и не подмешивается в
структурированный результат: `cases/lmstudio-live-reasoning.json`
(`TestLMStudioDebugStreamsReasoningBeforeAnswer`, `platforms/web/tests/chat-debug.test.cjs`).

Создание и изменение процессов из основного чата, поиск по назначению,
уточнения, активация и защита от повторов:
`cases/chat-workflow-management.json` (`TestChatWorkflow*`, включая прямую маршрутизацию дополнения отправки резюме
публикацией в wiki до обращения к архиву).

Редактор не распознаёт кнопку на стартовом событии и запрашивает её ID
вместо изменения правил применимости:
`cases/workflow-prompt-object-action-rules.json` (`TestWorkflowPromptDiscoversObjectActionRules`,
`TestWorkflowActionAppearanceAndUnavailableRules`, `TestWorkflowMeetingSummaryButtonUsesGenericProcess`).

Выдуманные роли и принадлежность участников встречи к командам:
`cases/meeting-participant-roles.json` (`TestMeetingSummaryDoesNotInferParticipantRoles`).

Публикация останавливается при изменении заголовка конверта:
`cases/workflow-publication-set-fields.json` (`TestWorkflowSetEnvelopeFields`,
`TestWorkflowConfluencePermanentPaletteAndConnection`).

Ложный выход узла завершения и неприменимое предложение LLM:
`cases/workflow-prompt-undeclared-output.json` (`TestWorkflowPromptOutputRepair`,
`TestWorkflowPromptOutputRepairBounded`, `TestWorkflowPromptOutputNormalize` и
браузерный `TestWorkflowBrowserJourney`).

Диалоговое редактирование процессов, автоматический выбор единственного
источника и потоковый ответ: `cases/workflow-prompt-chat-discovery.json`
(`TestWorkflowPromptChatSourcesAndStreaming`, `TestWorkflowPromptChatCancellation`,
`TestWorkflowPromptPartialSummary`, `workflow-prompt-chat.test.cjs` и браузерный
сценарий `TestWorkflowBrowserJourney`).

Кнопка процесса на результатах встречи и обновление открытой карточки:
`cases/meeting-result-workflow-action-visibility.json` (`TestWorkflowMeetingResultActionPublicationNotification` и браузерная проверка в `ui.test.cjs`).

Изменение набора конфликтов при слиянии процесса:
`cases/workflow-update-conflict-set-changes.json` (`TestWorkflowUpdateStructuralConflictPreviewAndApply`).

Удаление пользовательского процесса с сохранением истории и защитой базовых:
`cases/workflow-user-process-deletion.json` (`TestWorkflowDeleteUserProcessAndProtectBase`).

Пакетный процесс MR и базовая обработка объектов без подписчиков:
`cases/object-fallback-package-process.json`
(`TestWorkflowFallbackOnlyForUnsubscribedObjectsAndNoTaskRecursion`,
`TestWorkflowMRProcessInstalledWithPackageAndFallbackAfterRemoval`).

Таймаут активного потока LLM: `cases/llm-active-stream-idle-timeout.json`
(`TestLLMGenerationUsesInactivityTimeout`,
`TestLLMIdleTimeoutPreservesParentCancellation`).

Превышение контекста модели отображается отдельно от ошибки JSON:
`cases/llm-context-limit-status.json` (`TestLLMContextLimitOutcome`).

Прерванная индексация после перезапуска: `cases/embedding-request-stale-after-restart.json`
(`TestLLMRecentLeaseSurvivesRestartAndSeparatesProcesses`). Проверяются раздельные
исполнители API/worker, остановка таймера и успешная повторная обработка.

Возврат общего сервиса llama.cpp на GPU после перехода на CPU:
`cases/llama-runtime-gpu-recovery.json`. Проверяются общий монитор, очереди,
ошибки запуска и вычисления, подтверждение размещения слоёв, увеличение интервала
повторов, режим CPU и остановка. Исполняемые проверки находятся в
`platforms/macos/tests/{llama-runtime,embedding,local-models}.test.cjs` и
запускаются также локальным набором сообщённых регрессий.

Обезличенные случаи ошибок обработки находятся в `cases/*.json`: в каждом
записаны условие, неверный результат модели и ожидаемый результат. При
исправлении добавляйте туда сценарий с вымышленными именами и адресами
`example.test`, сохраняя техническую причину ошибки. Контрольный прямой запрос
проверяет, что защита от ложных задач не подавляет настоящие назначения.

Локальный предкоммитный скрипт `scripts/precommit.sh` запускает эти сценарии
против серверной логики с тестовой PostgreSQL. Они собираются только с Go-тегом
`regression` и не входят в GitHub Actions. Прогон инструмента ниже с реальной
LLM остаётся отдельной проверкой качества модели; локальные серверные сценарии
не подменяют его. Когда исправление случая ещё не готово, записывайте его в
список «Ожидают решения» ниже, не выдавая за успешно пройденный тест.

Диагностика отклонённых карточек, игнорирование и рекомендации из AI-чата: `cases/folder-knowledge-diagnostics.json`. Исполняемые проверки добавлены; автоматический прогон пока не выполнялся.

Проверка статуса источника-папки и счётчиков индексации: `cases/folder-source-monitoring.json` (`TestFolderSourceMonitoringUsesScanAndIndex`).

Сохранение полного содержания выбранного материала для ответа чата:
`cases/chat-selected-meeting-decisions.json` (`TestReportedChatUsesFullSelectedMeetingDecision`).

Единый контекст первоначального и отложенного анализа письма:
`cases/shared-mail-analysis-context.json` (`TestMessageAndFocusedAnalysisShareContext`).

Проверка индексации длинного документа встроенной EmbeddingGemma 2 с отдельными
лимитами для последовательных фрагментов: `cases/embedding-sequential-batch-timeout.json`
(`TestRAGManagedLongDocumentAndPerInputDeadline`). Отмена HTTP-запроса и порядок
фоновой обработки и поиска дополнительно проверяются в `platforms/macos/tests/embedding.test.cjs`.

Проверка устойчивости синхронизации чатов МТС Линк к сообщению с микросекундным
`createdAtMs`: `cases/mts-chat-microsecond-timestamp.json`
(`plugins/mts_link/chat.test.mjs`, серверная сторона — `backend/internal/server/date_field_test.go`).

Проверки памяти находятся в `backend/internal/server/memory_integration_test.go`:
автоматическое предложение решения после анализа письма, сводки переписок и
встреч, подтверждение, области проектов, сроки действия, изменение оснований,
забывание и исключение старых векторов. Запуск с отдельной тестовой PostgreSQL:
`go -C backend test -race ./internal/server -run '^TestMemory' -count=1`.
Необязательный `TestMemoryRealModelUsesCurrentAcceptedDecision` требует
`MEMORY_REAL_LLM_URL` и `MEMORY_REAL_LLM_MODEL` для локальной Ollama. Он использует
только искусственные записи в изолированной схеме; действующая память приложения
не изменяется. Эти проверки не означают, что ожидающие решения случаи ниже исправлены.

Сохранение исключений отдельно от фильтрации архива: `cases/exclusions-save-without-archive-scan.json`
(`TestAsyncFiltersPersistWithoutArchiveLocks`, `TestFilterReconciliationResumesBatchesAndNewestSettings`).

Исключение письма уже при загрузке, даже если очередь анализа занята:
`cases/excluded-mail-pending-behind-analysis.json` (`TestExcludedMailIsSkippedDuringImport`).

Мониторинг ролей плагинов: `cases/plugin-role-monitoring.json` — проверки
`TestPluginMonitoringSeparatesWorkflowAndSource`,
`TestSourceAuthorizationCheckDoesNotImportData`,
`TestPluginStatusUsesConfiguredPollingInterval`,
`TestOnDemandSourceNeverExpiresFromInactivity` и `plugins/gitlab/monitoring.test.mjs`.

Автоматический бюджет длинного сообщения: `cases/message-analysis-repeated-token-limit.json`
(`TestLLMAutoContextLongMessage`). Проверяются отсутствие выходного ограничения, сохранение серверного
контекста Ollama и передача полного исходного текста.

Прогресс очереди с окончательными ошибками: `cases/processing-progress-terminal-errors.json`
(`TestProcessingProgressIncludesTerminalErrors`). Завершение попыток, успешные
результаты, исключения и ошибки учитываются раздельно.

Ожидают решения:

- Отсутствующие резюме групп МТС Линк:
  `cases/pending/mts-chat-group-summaries-missing.json`. Общая очередь была
  приостановлена; её возобновление ещё не подтверждает готовность резюме.
  `TestDiagnosticQueriesAgainstSyntheticDatabase` проверяет отдельные безопасные
  счётчики диагностики, но проверка результата обработки на клиенте ещё требуется.

- Периодические HTTP 504 внешнего LLM-шлюза до получения первого фрагмента:
  `cases/pending/external-llm-first-token-gateway-timeout.json`. Потоковый
  анализ уже использует сохранение черновика; устранение 504 требует проверки
  задержки первого токена и прокси провайдера. Непотоковые вызовы исправляются
  отдельно сценарием `cases/llm-unscoped-streaming.json`
  (`TestLLMStreamsWithoutProgressSubscriber`,
  `TestArchiveReferenceSelectionStreamsBeyondInactivityBudget`,
  `TestThreadStreamDraftSurvivesGatewayTimeoutAndWorkerRestart`).
- Принятые решения из памяти пока не передаются в вызовы LLM плагинами.
  Автоматический анализ писем исправлен и проверяется сценарием
  `cases/mail-memory-in-analysis.json` (`TestMailAnalysisUsesCurrentScopedMemoryAtEveryStage`).
  Воспроизведение оставшегося ограничения плагинов
  с записью фактических запросов к тестовой модели:
  `cases/pending/memory-not-used-in-plugin-analysis.json`.
- Пока индекс памяти не готов, релевантная действующая запись теряется из
  контекста после появления восьми более свежих записей. Воспроизведение:
  `cases/pending/memory-relevant-entry-outside-recent-window.json`.
- Локальная PostgreSQL на macOS с `LC_CTYPE=C` не всегда нормализует регистр
  кириллицы в полнотекстовом поиске. Сценарий:
  `cases/pending/macos-c-locale-cyrillic-search.json`. Общий набор проходит
  на отдельной БД с локалью UTF-8; проблема установленной БД пока не исправлена.
- Ошибка чтения потока LLM скрывается за общей причиной и отображается как
  ошибка формата. Автоматический повтор завершился успешно; точная причина
  исходного сбоя не сохранилась. Сценарий:
  `cases/pending/llm-stream-error-misclassified.json`.
- Не сформировано поручение по письму о выгрузке композитов из шины — требуется
  уточнить точное назначение и подготовить обезличенный сценарий.
- Завершённый анализ связанной длинной страницы почти не влияет на итог письма;
  обезличенный сценарий находится в `cases/pending/linked-document-conclusions.json`.
- Число кандидатов поручений меняется между режимами и при добавлении анализа
  документа. После удаления воронки требуется оценить отдельное извлечение
  задач на размеченных примерах; обезличенный сценарий находится в
  `cases/pending/funnel-drops-email-tasks.json`.

Инструмент работает только с файлами в `regression/input/`. Он не читает базу,
настройки или состояние задач установленного приложения. Положите выгруженные
письма в `input/*.json`; примеры формата находятся в `examples/`. Для анализа
нужны `id`, `subject` (может быть пустой строкой), `direction`, `author`, `body`
и `user_identity` с массивами `names` и `addresses`. Контекст переписки,
участников и руководителей можно сохранить в том же JSON. Поля состояния задач
и поручений при анализе не используются.

Настройки модели хранятся отдельно в `regression/config.json`. Скопируйте
`config.example.json` и укажите адрес и модель. Для OpenAI-совместимой модели
передайте токен через `REGRESSION_API_KEY` или `--api-key-file`. Локальный
`config.json`, входные письма и результаты исключены из Git.

```sh
python3 regression/run.py
```

Откройте `http://127.0.0.1:8765/`. Для пакетного прогона используйте
`python3 regression/run.py --once`; один файл запускается с
`--once --case <имя-файла-без-json>`. Каждый запуск создаёт отдельный JSON в
`regression/results/`. Интерфейс показывает предложенные моделью задачи и
поручения, цитаты из письма и сырой ответ LLM. Он не назначает им статусы
приложения и не записывает ничего в его базу.

Оцените ответ как верный или неверный. При несогласии укажите причину и
ожидаемые названия задач и поручений по одному на строку; пустое поле означает,
что таких предложений быть не должно. При повторном прогоне результат
сравнивается с последней оценкой того же входного файла. Расхождения
подсвечиваются красным, совпадения можно скрыть. Фильтры помогают найти
письма с задачами или поручениями, без вашей оценки и ещё не обработанные
моделью из `config.json`.

Промпты и JSON-схемы лежат в `regression/llm_contracts.json`. Это локальный
снимок контракта для воспроизводимых тестов; изменения серверного кода не
меняют результаты регрессии автоматически. Ранее сохранённые прогоны можно
просматривать, но оценки, сделанные до перехода на чистые предложения модели,
нужно подтвердить заново.

Проверка инструмента:

```sh
python3 -m unittest discover -s regression -p 'test_*.py'
```

- `mts-link-direct-connection.json`: прямое подключение МТС Линк без адаптера, перенос настроек и сохранение SSO в мастере источника.

Сохранение SSO при выборе чатов МТС Линк: `cases/mts-chat-selection-authorization.json`
(`TestMTSLinkChatSelectionPreservesAuthorization`).

Автоматический анализ личных чатов МТС Линк в общем пространстве:
`cases/mts-personal-chats-common-space.json` (`TestMTSPersonalChatsUseCommonSpaceAndRelationships`).

Выбор общего пространства для канала МТС Линк: `cases/mts-chat-common-selection.json` (`TestMTSChatImportRequiresProject`).

Постоянный инструмент сохранения в Confluence и выбор обычного подключения:
`cases/confluence-permanent-workflow-palette.json`
(`TestWorkflowConfluencePermanentPaletteAndConnection`, `TestWorkflowBrowserJourney`,
`plugins/confluence/publication.test.mjs`).

Обновление неизменённых процессов без слияния и без лишних версий:
`cases/workflow-unchanged-template-updates.json`
(`TestWorkflowUnmodifiedMigratedTemplateUpdatesDirectly`,
`TestWorkflowSameTemplateKeepsVersionAndRefreshesNewRunPins` и связанные проверки
черновика, опубликованных правок и повторной публикации).

Несколько областей Confluence и соответствия проектов Jira в одном источнике:
`cases/source-scope-project-mapping.json`
(`TestConfluenceMultipleScopesEnforceDocumentProjects`,
`TestJiraProjectsMapTasksWithoutSourceProjectButton`,
`TestLegacyConfluenceTrackingScopesPreserveProjects`).

Нулевые разделители в тексте PDF Confluence и неверный статус доступа:
`cases/confluence-pdf-null-text.json` (`knowledge.test.mjs`, `plugin.test.mjs`).

Ответ без ограничения приложения и стабильное окно анализа встреч:
`cases/llm-maximum-meeting-budget.json`; проверки бюджета, ограничения
провайдера, игнорирования прежних переопределений контекста и остановки повторяющейся генерации.

`cases/chat-analytics.json`: полный подсчёт, фильтр отправителя, даты, проекты и отсутствие дубликатов встреч (`TestChatAnalyticsFullCountsAndSenderFilters`, `TestChatAnalyticsMeetingDeduplicationAndRouting`).

`cases/mts-chat-timestamp-recovery.json`: даты сообщений МТС Линк, хронология и восстановление пропущенной истории (`plugins/mts_link/chat.test.mjs`).

`cases/person-directory.json`: сопоставление Exchange/чатов, неоднозначные имена и логины, исторический импорт и проверка транскрипций (`TestPersonDirectoryCrossSourceAndAmbiguity`, `TestPersonDirectoryBackfillAndTranscriptChecks`, `TestPersonDirectoryTranscriptChecksReachSummaryModel`).

`cases/workflow-plugin-instructions.json`: обязательные инструкции компонента и их передача фактическому LLM-редактору (`TestWorkflowPluginInstructionsRequiredOnPackageInstall`, `TestWorkflowPluginInstructionsReachActualEditorModel`).

`cases/identity-save-unrelated-llm-check.json`: сохранение имени и руководителей в настройках и мастере без изменения параметров и лишней проверки LLM (`platforms/web/tests/admin.test.cjs`).

`cases/calendar-import-fallback-tasks.json`: импорт приглашений не создаёт задачи через базовый процесс; письма сохраняют анализ, пользовательские подписки встреч работают, отсутствие источника не означает ручное создание (`TestCalendarImportDoesNotCreateFallbackTask`, `platforms/web/tests/ui.test.cjs`).

`cases/meeting-result-empty-tasks.json`: результаты встреч не становятся пустыми задачами, в том числе в старых очередях; подтверждённые журналом неизменённые карточки отменяются со ссылкой на исходник, сохраняются пользовательские правки и первичные данные (`TestMeetingResultsDoNotBecomeFallbackTasks`, `TestQueuedMeetingFallbackDoesNotCreateTask`, `TestEmptyMeetingTaskMigrationPreservesUserWork`, `TestFallbackRetainsOriginalSourceEvent`).

`cases/task-order-on-view.json`: открытие и отметка просмотра не переставляют задачи с равными рейтингами и сроками; сортировка по срокам также стабильна, неизменившиеся рейтинги не перезаписываются, реальное изменение приоритета по-прежнему учитывается (`TestTaskListOrderSurvivesViewingAndRefresh`).

`cases/transcript-calendar-link-before-analysis.json`: расшифровки связываются с календарём при импорте и неизменённой повторной доставке без ожидания модели; фоновая обработка восстанавливает старые однозначные связи и продвигается за неразрешимые записи, сохраняя ручные решения и анализ (`TestTranscriptImportLinksBeforeAnalysisAndRepairsReplay`, `TestTranscriptCalendarBackfillPreservesAmbiguityAndAnalysis`, `TestTranscriptCalendarBackfillAdvancesPastUnmatchedBatch`, `TestEndlessRoomImportsTranscriptListWithoutActivitySession`).

`cases/terminology-manual-dictionary.json`: ручной словарь с компактной редактируемой таблицей, правкой рассчитанных вариантов без пересчёта, однократный расчёт, объединение повторов и сохранение отсутствующих слов при импорте, экспорт и очистка с подтверждением (`TestDictionary*`, `TestTerminologyCorrespondenceDoesNotPopulateDictionary`, `TestTerminologyDoesNotScanDocuments`, `platforms/web/tests/terminology.test.cjs`). Прежнее требование автопополнения заменено пользователем; сценарий перенесён в `cases/superseded/terminology-auto-correspondence.json`.

`cases/llm-error-exchanges.json`: сохранение ошибочного запроса и полученного ответа при откате обработки, HTTP-повторах, обрыве потока, ограничении размера и срока хранения (`TestLLMErrorExchange*`, `TestLLMErrorCaptureLimitAndRetention`, `platforms/web/tests/chat-debug.test.cjs`).

`cases/review-semantic-content.json`: необязательная ссылка на первоисточник и открытие исходного сообщения (`TestReviewOptionalSourceURL`); смысловая рецензия без системных полей и JSON, редактирование одного поля в popup с автосохранением, защита ревизий и сохранение правки при ошибке (`TestReviewSemanticFieldsAutosaveAndProtectedParameters`, `TestReviewMailFieldEditKeepsOtherPayloadAndDecisionRevision`, `TestReviewStructuredSemanticContent`, `platforms/web/tests/ui.test.cjs`).

Нерешённый случай: `cases/pending/llm-summary-language-context-echo.json` — промежуточное резюме переходит на английский и повторяет служебный контекст внутри строкового поля JSON. Языковое правило добавлено и проверяется отдельным сценарием `llm-response-language.json`; семантическая проверка отсутствия служебного контекста в реальной генерации ещё не добавлена, поэтому этот составной случай остаётся нерешённым.

Внешний нерешённый случай: `cases/pending/lmstudio-mlx-structured-backend-failure.json` — фатальное исключение MLX при коротком структурированном запросе. Клиентская диагностика исправлена (`TestLMStudioBackendFailureIsNotFormatError`), но восстановление и корректная генерация внешнего движка не подтверждены.

`cases/llm-response-language.json`: выбор русского, английского и упрощённого китайского передаётся в системную инструкцию для Ollama и OpenAI-совместимых серверов; настройка сохраняется без потери остальных параметров, смена языка исключает повторное использование ответа на прежнем языке (`TestLLMUsesSelectedResponseLanguage`, `TestLLMLanguageChangeInvalidatesCheckpoint`, `platforms/web/tests/i18n.test.cjs`).

`cases/chat-result-pages.json`: чтение больших результатов по страницам Unicode без рекурсивных ссылок; сохранение исходного курсора старых страниц (`TestDynamicChatReadsLargeUnicodeResultPages`, `TestDynamicChatOldPageRetainsOriginalCursor`).

Нерешённый случай: `cases/pending/chat-participant-coverage-and-ambiguity.json` — выбор среди равнозначных адресов и полный охват участников живой моделью. Контекст владельца добавлен и проверен интеграционно. Живая проверка после исправления чтения страниц подтвердила повторное использование занятости лишь двух участников и предложение незапрошенных приглашений; review отклонён, выполнение завершилось без вызова создания события или приглашений. Сценарий пока не считается пройденным.

`cases/calendar-working-hours-and-status-filter.json`: пересечение рабочих расписаний, вечерние окна, выходные, перерывы, часовые пояса, DST и ночные смены; обязательный фильтр `free`, `busy`, `tentative` и их комбинаций, фактические статусы и совместимость прежних workflow (`TestCalendarSlots*`, `TestExchangeAvailabilityPartialUnknownAndDeterministicSlots`, `TestChatCalendarAvailabilityUsesToolsWithoutInvitations`).

`cases/tool-results-timezone.json`: общий перевод структурированных дат всех инструментов в настроенную IANA-зону до передачи в чат, результаты плагинов и чтение страниц, сохранение исходных текстов, идентификаторов и повторной доставки (`TestToolResultsUseConfiguredTimezoneAcrossCatalog`, `TestDynamicChatToolTimezoneNeedsNoModelConversion`, `TestToolResultPagesLocalizeBeforePagination`, `TestToolCatalogPluginContractAndOutputValidation`, `TestDynamicChatReadsLargeUnicodeResultPages`).

`cases/chat-current-request-scope.json`: самостоятельная цель нового запроса, явные ссылки на историю и удаление устаревших замечаний (`TestDynamicChatNewRequestDoesNotInheritPriorParticipants`, `TestDynamicChatHistoryReferencesAreExplicitAndBounded`, `TestDynamicChatOldGoalReviewFeedbackIsRetiredOnce`).

`cases/chat-current-completion-evidence.json`: прежний ответ и поиск каталога не подтверждают новую проверку; сверка завершения, ограниченные повторы, правомерное чтение каталога и дни недели сервера (`TestDynamicChatRejectsHistoryAnswerWithoutCurrentEvidence`, `TestDynamicChatCompletionReviewChecksCurrentSlotFacts`, `TestDynamicChatUnverifiedCompletionHasBoundedRetries`, `TestDynamicChatCatalogLookupCanCompleteWithSearchEvidence`, `TestToolCalendarDatesAreComputedWithoutModelArithmetic`).

`cases/chat-detailed-progress.json`: параметры и результаты текущего шага, безопасный поток публичных полей и история этапов между опросами (`TestDynamicChatProgressShowsConcreteToolDetails`, `TestDynamicChatLiveDetailsSurviveWriterRestart`, `TestQueuedChatStreamsProgressAndModelAnswer`).

`cases/outgoing-mail-draft-rule.json`: серверное правило черновиков для всей исходящей почты, очередь, подписи и изображения, достоверный статус и отсутствие ожидания неотправленного письма (`TestOutgoingMailDraftPolicyOverridesWorkflowAndQueuedSend`, `TestOutgoingPeopleDraftDoesNotStartReplyWait`, `TestOutgoingDraftRuleCoversMeetingSummaryWithoutEnablingAutomation`, `TestOutgoingMailDraftAutomationIsExplicitAndPreserved`, `platforms/web/tests/admin.test.cjs`).

`cases/chat-detailed-progress.json` дополнен индикатором работы с elapsed-временем, состояниями ожидания и паузы, сохранением отсчёта при смене шага и доставкой управляющего состояния через SSE (`TestChatWorkState*`, `platforms/web/tests/object-chat.test.cjs`, `platforms/web/tests/ui.test.cjs`).

`cases/office-binary-host-io.json`: получение файлов источником, передача байтов конвертеру без настройки папок и файлового API, сохранение результата ядром, изоляция процесса, отмена и повтор результата; `TestBinaryTool*`, `TestSourceDocument*`, `TestOfficeBundledRuntimeThroughToolCatalog`.

`cases/office-result-search-loop.json`: прямое чтение результата Office без накопленного контекста, поиск фразы с Unicode-смещением и явное завершение (`TestOfficeResultSearchSkipsUnrelatedPages`, `TestOfficeResultPagingExcludesAccumulatedWorkflowContext`).

`cases/chat-context-semantic-scope.json`: решения с источниками, поиск по смыслу только внутри чата, версии, перезапуск, компактификация, 50 страниц, удаление во время embedding и независимые команды управления общей памятью.

Команды памяти после уточнения пользователя проверяются также
`TestChatClarificationReceivesCapabilitiesAndResumesReview`: контроллер получает
возможности приложения и передаёт ответ показанному вопросу, сохраняя область
удаления. Живой сценарий — `TestLiveChatClearCommonMemoryScope`.

`cases/chat-tool-argument-crosswire.json`: объединённая грамматика аргументов
подменяла параметры выбранного инструмента. Проверяются отдельные границы
выбора и валидации; живое воспроизведение —
`TestLiveChatToolArgumentsKeepSelectedContract`.

`cases/chat-saved-working-discussion.json`: при обычном обсуждении модель
перепутала страницы и выбранную графику. Проверяется передача текущего
сохранённого индекса всем веткам чата и изоляция разговоров. Живая проверка —
`TestLiveChatConversationUsesSavedWorkingIndex`.

`cases/chat-checkpoint-context-overload.json`: **ожидает повторного живого
прогона**. Избыточные каталоги и методические ресурсы в проверках действий
сопровождались превышением 15 минут на начальном запросе. Исполняемые проверки
контролируют сохранность первичного текста и параметров при сокращении
служебных данных; `TestLiveChatPolicyPreservesSourceMeaning` проверяет модель.
До прохождения полного плана случай не считается пройденной регрессией.

`cases/chat-preview-delivery-loop.json`: **ожидает повторного живого прогона**.
После показа изменённой страницы модель без новой просьбы повторяла оформление
и рендер, затем превышала 15 минут. Проверяются отдельный этап завершения,
независимая проверка ответа, изоляция запросов, новые уточнения, чтение источников
и продолжение явно запрошенной сборки файла. Живой короткий сценарий —
`TestLiveChatPreviewCompletionBoundary`; окончательная проверка — полный план.

`cases/chat-latest-saved-state-hidden.json`: **ожидает живой проверки**.
Последняя фактическая правка исчезала из контекста модели, а старое полное
чтение сохранялось; модель трижды пересохраняла страницу без показа и превысила
15 минут. Проверяются последние подтверждённые части, версии, общий бюджет
токенов, неудавшиеся вызовы и неизменность журнала. Живое воспроизведение —
`TestLiveChatEditKeepsNewestSavedPageContext`, затем полный план.

`cases/presentation-text-font-metrics.json`: **ожидает полного живого прогона**.
Длинный кириллический заголовок выходил из своего блока и перекрывал логотип:
оценка ширины по числу символов не соответствовала фактическому шрифту.
`TestPresentationTextFitsActualFonts` проверяет реальные метрики обычного и
полужирного шрифта, одинаковые переносы PNG/PPTX и явное семейство шрифта
в редактируемом тексте. Итоговое оформление проверяется полным планом.

`cases/plugin-context-schema-diagnostics.json`: **ожидает повторного живого прогона**.
На запрос 120 страниц инструмент с пределом 100 возвращал общую ошибку после
разрешения ссылки на макет. Модель не видела причину и повторно формировала
большой объект. `TestPluginContextSchemaErrorsExplainActualLimit` проверяет
путь поля, фактическое и допустимое количество, отсутствие вызова плагина
и неизменность макета. Живая проверка — N5 плана презентаций.

`cases/chat-goal-review-recency.json`: **ожидает полного повторного прогона**.
Проверка понимания заменяла последний показ старой группой объектов из
смыслового поиска и несколько раз отклоняла корректное уточнение.
`TestChatGoalReviewKeepsRecentDialogueInsteadOfUnrelatedRecall` проверяет
хронологию, стабильные ссылки, отсутствие навязанного старого поиска и
неизменность исходников. `TestLiveChatGoalReviewRespectsRecentDialogue`
проверяет последний объект и самостоятельное новое поручение реальной моделью.

`cases/chat-confirmation-missing-proposal.json`: найденное время не было показано
перед кнопками подтверждения. Проверки `TestChatConfirmationProposalIsRequiredAndVisible`
и `TestChatOldEmptyConfirmationReturnsToPlanner` проверяют видимые параметры,
ревизию решения и возврат старого пустого вопроса модели без согласия пользователя.

`cases/chat-confirmations-not-in-review.json`: вопросы AI-чата дублировались
в «Рецензии». `TestChatReviewsStayInChat` проверяет подтверждение, выбор варианта
и согласование действия только в чате, счётчик и пагинацию очереди, ответ
после перезапуска. Проверки обычных процессов и симуляций сохраняют их рецензии.

`cases/chat-planner-native-call-empty-answer.json`: Ollama возвращала нативный
вызов функции вместо JSON решения. `TestOllamaPlannerRecoversUnexpectedNativeCalls`
проверяет потоковый и обычный ответ, ошибку XML, единственный повтор, полную
валидацию результата и неизменность настроек. Живой тест
`TestLiveOllamaPlannerRecoversNativeCall` проверяет восстановление через
подключённую модель с синтетическим отказом первой попытки.

`cases/chat-intermediate-messages-disappear.json`: публичные сообщения исчезали
при смене шага или ошибке. Проверки `TestChatInterruptedPublicMessagesStayInHistory`,
`TestChatIntermediateActionsAppendWithoutInternalDetails` и
`TestChatPublicPlannerProgressSurvivesFailedDecision` покрывают обрыв потока,
публичные поля неверного решения, порядок истории, перезапуск и отсутствие
служебного содержимого в сообщениях.

`cases/gitlab-analysis-truncation.json`: полный длинный ответ LLM сохраняется
в контрольной точке и после продолжения без повторного анализа подтверждённого
фрагмента. Если ответ не помещается в карточку, она явно показывает неполноту.
Исполняемые проверки `complete long analysis survives checkpoint recovery` и
`oversized analysis is visibly incomplete` входят в локальный набор регрессий.

`cases/gitlab-incremental-assignment-metrics.json`: счётчики GitLab учитывают все активные назначения при инкрементальном опросе, снятии и восстановлении назначения без повторного LLM (`incremental metrics` в `plugins/gitlab/plugin.test.mjs`).

`cases/gitlab-workflow-failed-manual-retry.json`: ошибка MR видна с сохранённым прошлым анализом; ручной повтор возобновляет тот же запуск один раз на запрос, сохраняет контрольную точку и ограничивает попытки (`TestWorkflowMRSkillExplicitFailedRetryPreservesCheckpoint`, `failed MR review`, `incremental review failure`). Проверено живым MR и LLM после управляемого отказа.

`cases/gitlab-edited-comment-without-parent-update.json`: изменения комментариев обнаруживаются без изменения времени родительской задачи; фоновая перепроверка ограничена 20 объектами за опрос, последовательно обходит активные задачи и не повторяет LLM для прежнего содержания (`edited issue comment`, `comment probes rotate`).

`cases/gitlab-review-ci-wrong-sha.json`: review получает только CI с SHA проверяемого коммита; результат старого pipeline и старого `head_pipeline` не выдаётся за успешную проверку новой ревизии (`previous commit pipeline` в `plugins/gitlab/plugin.test.mjs`).

`cases/gitlab-source-review-history-cleanup.json`: удаление объекта или источника удаляет принадлежащие ему живые MR-запуски и контрольные точки, включая дочерние процессы, сохраняя историю независимого источника (`TestWorkflowMRSkillSourceDeletionErasesOwnedReviewHistory`).

Различение пакетов и подключений в AI-чате: `cases/chat-plugin-package-connection.json`
(`TestChatCapabilitiesSeparatePackagesFromConnections`). Проверка добавлена; локальный прогон не выполнялся.

Поиск папки из корня дерева («Общее пространство»), родительской и соседней ветки в диагностике RAG: `cases/knowledge-folder-scope.json`
(`TestKnowledgeDiagnosticsFindFolderAndExplainScope`). Проверка добавлена, прогон не выполнялся.

Основания анализа YAML и справочников: `cases/document-evidence-references.json`
(`TestKnowledgeEvidenceSourceReferences`, `TestFolderKnowledgeRepairsEvidenceBeforeSavingMemory`).
Проверки добавлены; локальный прогон не выполнялся.

`cases/context-links-conversations.json` — ручной поиск для привязки должен возвращать целые переписки. Исправление и исполняемые проверки подготовлены; автоматический прогон ещё не выполнен, сценарий не считается пройденным.

`cases/context-links-automatic-disabled.json` — автоматическое связывание отключено из-за слишком широкого охвата; ручные и подтверждённые связи сохраняются. Исполняемые проверки подготовлены, автоматический прогон ещё не выполнен.

`cases/task-merge-explicit-primary.json` — ручное объединение задач с обязательным выбором основной, сохранением всех связей и первоисточников. Исполняемые серверные и браузерные проверки подготовлены; прогон не выполнен, сценарий пока не считается пройденным.

`cases/chat-merged-task-context.json` — существующий AI-чат дубликата получает актуальную основную задачу и её связи, включая повторное объединение, без изменения истории и расширения области поиска. Исполняемые проверки подготовлены; прогон не выполнен, сценарий пока не считается пройденным.

`cases/jira-assignment-metadata-body.json` — перенос метаданных Jira в тело импортированной задачи для Cloud и Data Center, обновление значений и явное сокращение длинного текста. Дополнены проверки фильтрации служебных полей, сохранения заполненных чек-листов и ссылок на эпик. Исполняемые проверки подготовлены; прогон не выполнен, сценарий пока не считается пройденным.

- `chat-context-skill-selection.json`: автоматический выбор методики по контексту задачи; исполняемые проверки подготовлены, локальный прогон не выполнялся.

- `chat-skill-review-scope.json`: методика передаётся проверкам понимания, действий и завершения; проверка подготовлена без прогона, внешние изменения не повторялись.
