# Требования и спецификации

Здесь собраны продуктовые требования, согласованные сценарии и контракты
интеграций. Инструкции по разработке и архитектурные обзоры находятся в
[`docs/`](../docs/), исходники клиентов — в [`platforms/`](../platforms/).
Документы описывают требования и состояние реализации; наличие документа
само по себе не подтверждает выпуск или установку функции.

Все новые и изменяемые требования к приложению, платформам, плагинам и
интеграциям храните только в этой папке и её подкаталогах. При добавлении
документа обновляйте этот указатель. В остальных каталогах используйте ссылки
на требования, не создавайте их отдельные копии. Примеры обезличивайте.
Правило закреплено в [AGENTS.md](../AGENTS.md#хранение-требований).

| Область | Документ |
| --- | --- |
| Назначение одной LLM по типу запроса | [llm-model-assignment.md](llm-model-assignment.md) |
| Headless-стенд, концепции и регрессии с настоящей LLM | [llm-headless-lab.md](llm-headless-lab.md) |
| Прежний протокол планирования артефактов | [artifact-execution-pipeline.md](artifact-execution-pipeline.md) |
| Автозапуск и корректное завершение macOS | [macos-startup.md](macos-startup.md) |
| Контекстное меню копирования, вставки и редактирования настольного приложения | [desktop-text-editing.md](desktop-text-editing.md) |
| Актуальные релизы GitHub и удаление предыдущих поставок | [github-release-retention.md](github-release-retention.md) |
| Подготовка краткой истории изменений выпуска | [changelog.md](changelog.md) |
| Уведомления о завершении и непрочитанных результатах AI-чата | [chat-unread-results.md](chat-unread-results.md) |
| Запись, полное чтение карточек и повторное использование знаний в AI-чате | [chat-memory-tools.md](chat-memory-tools.md) |
| Состояние задачи, автокомпактификация, токенный бюджет и чтение исходников AI-чата | [chat-context-management.md](chat-context-management.md) |
| Рабочие данные, решения и смысловой поиск внутри AI-чата | [chat-context-memory.md](chat-context-memory.md) |
| Короткие идентификаторы модели и прямые ссылки статических ресурсов | [chat-model-references.md](chat-model-references.md) |
| Графический и текстовый предпросмотр, скачивание и сборка из диалога | [chat-previews.md](chat-previews.md) |
| Вложения AI-чата: скрепка, drag-and-drop и локальная передача | [chat-files.md](chat-files.md) |
| Продукт и основные сценарии | [REQUIREMENTS.md](REQUIREMENTS.md) |
| Веб-интерфейс | [WEB_UI_REQUIREMENTS.md](WEB_UI_REQUIREMENTS.md) |
| Вкладка «Персоны», общий справочник и проверка транскрипций | [person-directory.md](person-directory.md) |
| Адресная книга Exchange и плагинов | [address-book.md](address-book.md) |
| Склонение имён и фамилий для заголовков | [person-name-formatting.md](person-name-formatting.md) |
| Встраиваемый движок AI-чата, ресурсы и состояние операций | [chat-engine.md](chat-engine.md) |
| Цикл AI-чата, чат объектов и инструменты | [dynamic-object-chat.md](dynamic-object-chat.md) |
| Прежний протокол исполнения поручений AI-чата по плану | [ai_chat_rework.md](ai_chat_rework.md) |
| Автоматизация исходящей почты и правило сохранения в черновики | [outgoing-mail-automation.md](outgoing-mail-automation.md) |
| Очерёдность цепочек после первичного backfill | [message-processing-order.md](message-processing-order.md) |
| Управление очередями обработки из AI-чата | [processing-queue-tools.md](processing-queue-tools.md) |
| Аналитические вопросы AI-чата | [chat-analytics.md](chat-analytics.md) |
| Внешние навыки, активация в процессах, ревью MR, ресурсы оформления и инструменты плагинов | [skills.md](skills.md) |
| Подключение каталогов навыков, прокси и проверка совместимости | [skill-catalogs.md](skill-catalogs.md) |
| Создание и улучшение навыков через AI-чат | [skill-creator.md](skill-creator.md) |
| Универсальное чтение репозиториев и автоматический выбор источника | [repository-tools.md](repository-tools.md) |
| Навык презентаций MWS и фирменные ресурсы | [mts-presentation-skill.md](mts-presentation-skill.md) |
| Заполнение ADR по шаблону и классификации МТС | [mts-arch-adr-skill.md](mts-arch-adr-skill.md) |
| Архитектурные схемы C4 МТС в Mermaid и draw.io | [mts-arch-c4-skill.md](mts-arch-c4-skill.md) |
| Создание, анализ и индексация YAML-моделей TechGov/ArchOps | [mts-arch-ops-skill.md](mts-arch-ops-skill.md) |
| Автоматический подбор навыков и обновление памяти из папок | [folder-knowledge-analysis.md](folder-knowledge-analysis.md) |
| RAG, пространства и память | [RAG.md](RAG.md) |
| Выбор и выполнение инструментов чтения файлов для RAG | [rag-file-tools.md](rag-file-tools.md) |
| Сервер MCP для внешнего чата и проект ограниченного API знаний | [MCP.md](MCP.md) |
| Подключение внешних MCP-серверов и инструменты LLM-чата | [external-mcp.md](external-mcp.md) |
| Переписки и объединение писем | [EMAIL_THREADS.md](EMAIL_THREADS.md) |
| Ручной терминологический словарь, постобработка ошибок распознавания и коррекция ASR-транскриптов, включая МТС Линк | [terminology-dictionary-service.md](terminology-dictionary-service.md) |
| Обновления интерфейса и уведомления | [REALTIME.md](REALTIME.md) |
| Удалённая диагностика Windows без передачи пользовательских данных | [support.md](support.md) |
| Самодиагностика LLM, инструмент проверки системы и инструкции модели | [llm-self-diagnostics.md](llm-self-diagnostics.md) |
| Диагностика и безопасное восстановление локальных моделей из AI-чата | [local-model-maintenance.md](local-model-maintenance.md) |
| Каталог диагностических функций плагинов и инструкции для LLM | [plugins/diagnostics.md](plugins/diagnostics.md) |
| Удаление Windows-установки с сохранением данных | [windows-cleaner.md](windows-cleaner.md) |
| AMD Ryzen AI NPU в Windows | [windows-ryzen-ai.md](windows-ryzen-ai.md) |
| Варианты Windows-установщика, включая EmbeddingGemma 2 | [windows-packaging.md](windows-packaging.md) |
| Локальные обновления macOS и Linux | [local-updates.md](local-updates.md) |
| Ускорение общего сервиса llama.cpp | [local-model-acceleration.md](local-model-acceleration.md) |
| Предварительная конфигурация | [PRECONFIGURATION.md](PRECONFIGURATION.md) |
| Совместимость мобильного API | [mobile-api-compatibility.md](mobile-api-compatibility.md) |
| Анализ причин назначения задач и поручений | [assignment-explanation.md](assignment-explanation.md) |
| Отчёты об ошибках анализа | [diagnostic-reporting.md](diagnostic-reporting.md) |
| Сохранение запросов и ответов при ошибках LLM | [llm-error-exchanges.md](llm-error-exchanges.md) |
| Статистика токенов и скорость генерации провайдеров | [llm-token-usage.md](llm-token-usage.md) |
| Батчи чатов, резюме и ссылки на исходные сообщения | [chat-conversation-summary.md](chat-conversation-summary.md) |
| Отдельная очередь чата, 30-секундное пенальти фона, очереди провайдеров LLM и выбор модели при запуске | [llm-queue.md](llm-queue.md) |
| Контекст LLM, ошибки провайдеров и обработка длинных документов | [llm-token-budget.md](llm-token-budget.md) |
| Коррекции запросов к LLM | [llm-prompt-corrections.md](llm-prompt-corrections.md) |
| Watchdog обработчиков и очереди | [worker-watchdog.md](worker-watchdog.md) |
| Состояния компонентов | [COMPONENT_STATUS_API.md](COMPONENT_STATUS_API.md) |
| Внешние источники задач | [EXTERNAL_TASK_API.md](EXTERNAL_TASK_API.md) |
| Обязательные требования к разработке плагинов, контрактам и приёмке | [plugins/authoring.md](plugins/authoring.md) |
| Инструментальные плагины без источника и подключения | [plugins/tool-packages.md](plugins/tool-packages.md) |
| Раздел «Подключения», плагины и самостоятельные источники | [plugins/adapters-and-sources.md](plugins/adapters-and-sources.md) |
| Асинхронные подтверждения и редактирование контекста в Review | [review.md](review.md) |
| Событийный конвейер, workflow, редактор n8n, симуляция, пакетные процессы, базовая обработка объектов, опциональные вызовы, JS, отправка писем и изменение графа по промпту | [workflow.md](workflow.md) |
| Формат переноса workflow, проверка плагинов и сопоставление источников | [workflow-transfer.md](workflow-transfer.md) |
| Рабочие папки плагинов, транспорт 2 ГиБ, владение и очистка файлов | [plugins/file-workspaces.md](plugins/file-workspaces.md) |
| Плагин Office, файлы и папки пространств | [plugins/office.md](plugins/office.md) |
| Локальная отрисовка PlantUML в AI-чате | [plugins/plantuml.md](plugins/plantuml.md) |
| Полный Mermaid и C4 в AI-чате | [plugins/mermaid.md](plugins/mermaid.md) |
| draw.io: создание и редактирование в AI-чате, PNG, презентации и автолейаут C4 | [plugins/drawio.md](plugins/drawio.md) |
| Общие редакторы файлов и фоновый браузерный рендеринг плагинов | [plugins/editors-and-rendering.md](plugins/editors-and-rendering.md) |
| Связи задач, переписок и итогов; инструменты AI-чата | [context-links.md](context-links.md) |
| Jira: управление задачами, история, комментарии, вложения, переходы и подписки | [plugins/jira.md](plugins/jira.md) |
| Плагин GitLab | [plugins/gitlab.md](plugins/gitlab.md) |
| МТС Линк | [MTS_LINK.md](MTS_LINK.md), [OpenAPI](mts-link.openapi.yaml) |
| Совместимость с локальной Ollama | [OLLAMA.md](OLLAMA.md) |
| Каталог инструментов, индивидуальное выполнение LLM, повторяемые функции и выбор в ревью | [tool-catalog.md](tool-catalog.md) |
| Инструменты календарей Exchange, конференций МТС Линк и приглашений | [meeting-planning.md](meeting-planning.md) |
| План оставшихся работ | [TODO.md](TODO.md) |
| Системные уведомления, фокус приложения и непрочитанные итоги | [desktop-notifications.md](desktop-notifications.md) |
| Встроенные плагины и навыки Windows, macOS и Linux | [desktop-bundles.md](desktop-bundles.md) |
