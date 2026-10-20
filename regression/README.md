# Регрессионная проверка анализа писем

## Случаи, о которых сообщил пользователь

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
(`TestLLMAutoContextLongMessage`). Проверяются резерв ответа, расширение
контекста Ollama и передача полного исходного текста.

Прогресс очереди с окончательными ошибками: `cases/processing-progress-terminal-errors.json`
(`TestProcessingProgressIncludesTerminalErrors`). Завершение попыток, успешные
результаты, исключения и ошибки учитываются раздельно.

Ожидают решения:

- После исчерпания попыток workflow ревью GitLab карточка продолжает показывать
  «Анализ ожидается», а ручной повтор той же ревизии возвращает прежний `FAILED`
  без нового вызова модели. Обезличенный живой сценарий:
  `cases/pending/gitlab-workflow-failed-manual-retry.json`. Итоговое ревью
  и восстановление ручным повтором не прошли проверку.
- Периодические HTTP 504 внешнего LLM-шлюза до получения первого фрагмента:
  `cases/pending/external-llm-first-token-gateway-timeout.json`. Потоковый
  анализ уже использует сохранение черновика; устранение 504 требует проверки
  задержки первого токена и прокси провайдера. Непотоковые вызовы исправляются
  отдельно сценарием `cases/llm-unscoped-streaming.json`
  (`TestLLMStreamsWithoutProgressSubscriber`,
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
- Завершённый ответ LLM для GitLab длиннее 8000 символов обрезается вместе
  с итоговыми замечаниями. Обезличенный сценарий проверки плагина:
  `cases/pending/gitlab-analysis-truncation.json`. Он обнаружен при проверке
  интеграции и пока не считается пройденной регрессией.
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

Полный остаток контекста для ответа и максимальное окно анализа встреч:
`cases/llm-maximum-meeting-budget.json`; проверки бюджета, ограничения
провайдера, явных настроек и остановки повторяющейся генерации.
