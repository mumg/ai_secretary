# Документация AI Секретаря

Руководства, технические описания и результаты проверок. Продуктовые требования
и контракты собраны в [отдельном указателе](../requirements/README.md).

## Руководства пользователя

- [Русский](guides/user-guide.ru.md)
- [English](guides/user-guide.en.md)
- [中文](guides/user-guide.zh.md)

## Архитектура

- [Компоненты и поток обработки](architecture/architecture.md)
- [Архитектурные решения](adr/)
- [Схемы компонентов и обработки](diagrams/)
- Обзоры за октябрь 2026 года. [Первый проход](architecture/reviews/architecture-review-2026-10.md), [второй проход](architecture/reviews/architecture-review-2026-10-2.md), [принятые решения](architecture/reviews/architecture-review-2026-10-followup.md).
- [Постобработка транскриптов](processing/transcript-postprocessing.md)

## Интеграции

- [Подключение внешних агентов через MCP](integrations/mcp-agents.md)
- [API и разработка плагинов](integrations/plugins.md)
- [Администрирование каталогов навыков](integrations/skill-catalogs.md)

## Разработка и выпуск

- [Локальная лаборатория LLM](development/llm-headless-lab.md)
- [Подготовка демоскриншотов EN и ZH](development/screenshots-en-zh.md)
- [Публикация GitHub Releases](operations/release-publication.md)
- [Исследование ROCm в llama.cpp](research/llama-cpp-rocm-upstream.md)
- [Проверка Office антивирусом](security/office-antivirus-2026-11-06.md)

## Диагностика и отчёты

- [Аудит API инструментов чата, плагинов и MCP](diagnostics/tool-api-review-2026-12-06.md)

- **Чат и контекст.** [Бизнес-приёмка](diagnostics/chat-business-acceptance-2026-11-15.md), [переполнение контекста](diagnostics/chat-context-overflow.md), [проверка сохранения контекста](diagnostics/context-save-validation-target.md), [таблица технологий](diagnostics/technology-table-chat.md).
- **LLM и артефакты.** [Конвейер артефактов](diagnostics/llm-artifact-pipeline.md), [семантическое планирование](diagnostics/semantic-orchestration-2026-11-18.md), [сравнение протоколов](diagnostics/llm-protocol-ab.md), [цепочка событий](diagnostics/llm-event-history-chain.md), [паттерны C4](diagnostics/c4llm-secretary-llm-patterns.md).
- **Плагины и интерфейс.** [Приёмка GitLab](diagnostics/gitlab-acceptance-2026-10-14.md), [повтор запроса draw.io](diagnostics/drawio-llm-replay.md), [предпросмотр страниц draw.io](diagnostics/drawio-preview-page-union.md), [контекстное меню](diagnostics/desktop-context-menu.md).
- [Извлечение поручений](diagnostics/delegation-extraction-live-2026-11-16.md)
- [Пример диагностического отчёта JSON](diagnostics/diagnostic-report.example.json)
