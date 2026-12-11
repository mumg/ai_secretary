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

Технические руководства и отчёты собраны в [указателе документации](../docs/README.md).

## Продукт и интерфейс

| Область | Документ |
| --- | --- |
| Продукт и основные сценарии | [REQUIREMENTS.md](product/REQUIREMENTS.md) |
| Веб-интерфейс | [WEB_UI_REQUIREMENTS.md](product/WEB_UI_REQUIREMENTS.md) |
| Обновления интерфейса и уведомления | [REALTIME.md](product/REALTIME.md) |

## AI-чат

| Область | Документ |
| --- | --- |
| Цикл AI-чата, чат объектов и инструменты | [dynamic-object-chat.md](chat/dynamic-object-chat.md) |
| Встраиваемый движок AI-чата, ресурсы и состояние операций | [chat-engine.md](chat/chat-engine.md) |
| Встраивание LibreChat в общий AI-чат | [librechat.md](chat/librechat.md) |
| Каталог инструментов, выполнение вызовов и выбор в ревью | [tool-catalog.md](chat/tool-catalog.md) |
| Уведомления о завершении и непрочитанных результатах AI-чата | [chat-unread-results.md](chat/chat-unread-results.md) |
| Запись, полное чтение карточек и повторное использование знаний в AI-чате | [chat-memory-tools.md](chat/chat-memory-tools.md) |
| Состояние задачи, автокомпактификация, токенный бюджет и чтение исходников AI-чата | [chat-context-management.md](chat/chat-context-management.md) |
| Рабочие данные, решения и смысловой поиск внутри AI-чата | [chat-context-memory.md](chat/chat-context-memory.md) |
| Короткие идентификаторы модели и прямые ссылки статических ресурсов | [chat-model-references.md](chat/chat-model-references.md) |
| Графический и текстовый предпросмотр, скачивание и сборка из диалога | [chat-previews.md](chat/chat-previews.md) |
| Вложения AI-чата: скрепка, drag-and-drop и локальная передача | [chat-files.md](chat/chat-files.md) |
| Аналитические вопросы AI-чата | [chat-analytics.md](chat/chat-analytics.md) |
| Анализ причин назначения задач и поручений | [assignment-explanation.md](chat/assignment-explanation.md) |
| Батчи чатов, резюме и ссылки на исходные сообщения | [chat-conversation-summary.md](chat/chat-conversation-summary.md) |

## Модели и LLM

| Область | Документ |
| --- | --- |
| Назначение одной LLM по типу запроса | [llm-model-assignment.md](llm/llm-model-assignment.md) |
| Headless-стенд, концепции и регрессии с настоящей LLM | [llm-headless-lab.md](llm/llm-headless-lab.md) |
| Диагностика и безопасное восстановление локальных моделей из AI-чата | [local-model-maintenance.md](llm/local-model-maintenance.md) |
| Ускорение общего сервиса llama.cpp | [local-model-acceleration.md](llm/local-model-acceleration.md) |
| Журнал ошибок LLM и полная история AI-чата | [llm-error-exchanges.md](llm/llm-error-exchanges.md) |
| Статистика токенов и скорость генерации провайдеров | [llm-token-usage.md](llm/llm-token-usage.md) |
| Отдельная очередь чата, 30-секундное пенальти фона, очереди провайдеров LLM и выбор модели при запуске | [llm-queue.md](llm/llm-queue.md) |
| Контекст LLM, ошибки провайдеров и обработка длинных документов | [llm-token-budget.md](llm/llm-token-budget.md) |
| Коррекции запросов к LLM | [llm-prompt-corrections.md](llm/llm-prompt-corrections.md) |
| Совместимость с локальной Ollama | [OLLAMA.md](llm/OLLAMA.md) |

## База знаний и поиск

| Область | Документ |
| --- | --- |
| RAG, пространства и память | [RAG.md](knowledge/RAG.md) |
| Автоматический подбор навыков и обновление памяти из папок | [folder-knowledge-analysis.md](knowledge/folder-knowledge-analysis.md) |
| Выбор и выполнение инструментов чтения файлов для RAG | [rag-file-tools.md](knowledge/rag-file-tools.md) |
| Связи задач, переписок и итогов; инструменты AI-чата | [context-links.md](knowledge/context-links.md) |

## Почта, встречи и персоны

| Область | Документ |
| --- | --- |
| Вкладка «Персоны», общий справочник и проверка транскрипций | [person-directory.md](communications/person-directory.md) |
| Адресная книга Exchange и плагинов | [address-book.md](communications/address-book.md) |
| Склонение имён и фамилий для заголовков | [person-name-formatting.md](communications/person-name-formatting.md) |
| Автоматизация исходящей почты и правило сохранения в черновики | [outgoing-mail-automation.md](communications/outgoing-mail-automation.md) |
| Переписки и объединение писем | [EMAIL_THREADS.md](communications/EMAIL_THREADS.md) |
| Ручной терминологический словарь, постобработка ошибок распознавания и коррекция ASR-транскриптов, включая МТС Линк | [terminology-dictionary-service.md](communications/terminology-dictionary-service.md) |
| Инструменты календарей Exchange, конференций МТС Линк и приглашений | [meeting-planning.md](communications/meeting-planning.md) |
| Коррекция терминов в ASR-транскриптах (ссылка на основную спецификацию) | [asr-term-correction.md](communications/asr-term-correction.md) |

## Обработка и процессы

| Область | Документ |
| --- | --- |
| Событийный конвейер, редактор workflow, симуляция и пакетные процессы | [workflow.md](workflows/workflow.md) |
| Формат переноса workflow, проверка плагинов и сопоставление источников | [workflow-transfer.md](workflows/workflow-transfer.md) |
| Очерёдность цепочек после первичного backfill | [message-processing-order.md](workflows/message-processing-order.md) |
| Управление очередями обработки из AI-чата | [processing-queue-tools.md](workflows/processing-queue-tools.md) |
| Watchdog обработчиков и очереди | [worker-watchdog.md](workflows/worker-watchdog.md) |
| Асинхронные подтверждения и редактирование контекста в Review | [review.md](workflows/review.md) |

## Интеграции и API

| Область | Документ |
| --- | --- |
| Универсальное чтение репозиториев и автоматический выбор источника | [repository-tools.md](integrations/repository-tools.md) |
| Сервер MCP для внешнего чата и проект ограниченного API знаний | [MCP.md](integrations/MCP.md) |
| Подключение внешних MCP-серверов и инструменты LLM-чата | [external-mcp.md](integrations/external-mcp.md) |
| Состояния компонентов | [COMPONENT_STATUS_API.md](integrations/COMPONENT_STATUS_API.md) |
| Внешние источники задач | [EXTERNAL_TASK_API.md](integrations/EXTERNAL_TASK_API.md) |
| МТС Линк | [MTS_LINK.md](integrations/MTS_LINK.md), [OpenAPI](integrations/mts-link.openapi.yaml) |

## Плагины

| Область | Документ |
| --- | --- |
| Обязательные требования к разработке плагинов, контрактам и приёмке | [plugins/authoring.md](plugins/authoring.md) |
| Каталог диагностических функций плагинов и инструкции для LLM | [plugins/diagnostics.md](plugins/diagnostics.md) |
| Инструментальные плагины без источника и подключения | [plugins/tool-packages.md](plugins/tool-packages.md) |
| Раздел «Подключения», плагины и самостоятельные источники | [plugins/adapters-and-sources.md](plugins/adapters-and-sources.md) |
| Рабочие папки плагинов, транспорт 2 ГиБ, владение и очистка файлов | [plugins/file-workspaces.md](plugins/file-workspaces.md) |
| Плагин Office, файлы и папки пространств | [plugins/office.md](plugins/office.md) |
| Локальная отрисовка PlantUML в AI-чате | [plugins/plantuml.md](plugins/plantuml.md) |
| Полный Mermaid и C4 в AI-чате | [plugins/mermaid.md](plugins/mermaid.md) |
| draw.io: создание и редактирование в AI-чате, PNG, презентации и автолейаут C4 | [plugins/drawio.md](plugins/drawio.md) |
| Общие редакторы файлов и фоновый браузерный рендеринг плагинов | [plugins/editors-and-rendering.md](plugins/editors-and-rendering.md) |
| Jira: управление задачами, история, комментарии, вложения, переходы и подписки | [plugins/jira.md](plugins/jira.md) |
| Плагин GitLab | [plugins/gitlab.md](plugins/gitlab.md) |

## Навыки

| Область | Документ |
| --- | --- |
| Внешние навыки, активация в процессах, ревью MR, ресурсы оформления и инструменты плагинов | [skills.md](skills/skills.md) |
| Подключение каталогов навыков, прокси и проверка совместимости | [skill-catalogs.md](skills/skill-catalogs.md) |
| Создание и улучшение навыков через AI-чат | [skill-creator.md](skills/skill-creator.md) |
| Навык презентаций MWS и фирменные ресурсы | [mts-presentation-skill.md](skills/mts-presentation-skill.md) |
| Заполнение ADR по шаблону и классификации МТС | [mts-arch-adr-skill.md](skills/mts-arch-adr-skill.md) |
| Архитектурные схемы C4 МТС в Mermaid и draw.io | [mts-arch-c4-skill.md](skills/mts-arch-c4-skill.md) |
| Создание, анализ и индексация YAML-моделей TechGov/ArchOps | [mts-arch-ops-skill.md](skills/mts-arch-ops-skill.md) |

## Клиенты и установщики

| Область | Документ |
| --- | --- |
| Автозапуск и корректное завершение macOS | [macos-startup.md](platforms/macos-startup.md) |
| Контекстное меню копирования, вставки и редактирования настольного приложения | [desktop-text-editing.md](platforms/desktop-text-editing.md) |
| Удаление Windows-установки с сохранением данных | [windows-cleaner.md](platforms/windows-cleaner.md) |
| AMD Ryzen AI NPU в Windows | [windows-ryzen-ai.md](platforms/windows-ryzen-ai.md) |
| Варианты Windows-установщика, включая EmbeddingGemma 2 | [windows-packaging.md](platforms/windows-packaging.md) |
| Локальные обновления macOS и Linux | [local-updates.md](platforms/local-updates.md) |
| Совместимость мобильного API | [mobile-api-compatibility.md](platforms/mobile-api-compatibility.md) |
| Системные уведомления, фокус приложения и непрочитанные итоги | [desktop-notifications.md](platforms/desktop-notifications.md) |
| Встроенные плагины Windows, macOS и Linux | [desktop-bundles.md](platforms/desktop-bundles.md) |

## Конфигурация и выпуск

| Область | Документ |
| --- | --- |
| Предварительная конфигурация | [PRECONFIGURATION.md](operations/PRECONFIGURATION.md) |
| Актуальные релизы GitHub и удаление предыдущих поставок | [github-release-retention.md](operations/github-release-retention.md) |
| Подготовка краткой истории изменений выпуска | [changelog.md](operations/changelog.md) |

## Диагностика и поддержка

| Область | Документ |
| --- | --- |
| Удалённая диагностика Windows без передачи пользовательских данных | [support.md](diagnostics/support.md) |
| Самодиагностика LLM, инструмент проверки системы и инструкции модели | [llm-self-diagnostics.md](diagnostics/llm-self-diagnostics.md) |
| Отчёты об ошибках анализа | [diagnostic-reporting.md](diagnostics/diagnostic-reporting.md) |

## Архив требований

Прежние протоколы исполнения. Действующий цикл описан в [требованиях к AI-чату](chat/dynamic-object-chat.md).

| Область | Документ |
| --- | --- |
| Прежний протокол планирования артефактов | [artifact-execution-pipeline.md](archive/artifact-execution-pipeline.md) |
| Прежний протокол исполнения поручений AI-чата по плану | [ai_chat_rework.md](archive/ai_chat_rework.md) |
