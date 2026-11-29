# Архитектурное ревью кодовой базы — октябрь 2026

Дата: 2026-10-14 · Фокус: `backend/internal/server` (78 файлов, ~19 500 строк Go, 658 inline-SQL вызовов) — самый горячий участок по churn с апреля 2026 (87 % churn приходится на `backend/internal`).

Проработка замечаний и принятые решения: [результаты от 2026-10-15](architecture-review-2026-10-followup.md).

Визуальная версия отчёта с before/after-диаграммами: [architecture-review-2026-10.html](architecture-review-2026-10.html) (открыть локально; стили и диаграммы подгружаются с CDN).

Словарь терминов (как в `/codebase-design`): **module** — всё, у чего есть interface и implementation; **interface** — всё, что вызовущий обязан знать; **depth** — поведение на единицу interface; **seam** — место, где поведение меняется без правки в этой точке; **adapter** — конкретная реализация на seam; **locality** — концентрация правок в одном месте; **leverage** — выигрыш вызовов от depth.

`GLOSSARY.md` и `docs/adr/` в репозитории нет — доменная лексика взята из кода и `docs/`; ADR-конфликтов нет, потому что ADR ещё не существуют.

---

## Кандидат 1. Сузить interface вызова LLM — `Strong`

**Файлы:** `llm.go` (974) · `llm_routing.go` (415) · `analysis_steps.go` · `llm_recent.go` · `llm_metrics.go` · `llm_health.go` · `llm_temporary_corrections.go` · `llm_contracts.json` — ~2 400 строк.

**Проблема.** Самая глубокая implementation в пакете открыта через самый мелкий interface:

- 8–10 позиционных параметров: `llmConfigured` (10 параметров, включая 2 callback'а и variadic, `llm.go:267`), `llmProgress` (9), `llmAttempt` (8), `analysisStep` (8);
- payload передаётся сырой картой `M`, без типизации;
- purpose-строки маршрутизируются через label map (`llm_routing.go:91-101`);
- четыре независимых канала персистентности: `llm_analysis_steps`, `llm_cascade_waits`, `llm_recent_requests`, `llm_metrics`;
- два поля контрабанды через `request`: `lastLLMConfig` (читается `worker.go:526-528`) и `llmRetryKind/ID` (ретрай-мэппинг в `llm_recent.go:142-170` знает про три вида вызовов).

Добавление одного нового типа анализа сегодня требует шести правок в пяти файлах: label map (`llm_routing.go:91-101`), `analysisWorkflow` (`analysis_steps.go:16`), `llm_contracts.json`, сборка payload в `worker.go`, почти-копия в `task_extraction.go`, retry-мэппинг в `llm_recent.go:152-170`.

**Решение.** Один типизированный interface вызова анализа: purpose как тип, payload как структура, результат с метаданными модели. Cascades (5-слойный merge выбора модели), resume по streaming-префиксу, advisory-lock семафор, health/metrics/recent, retry-мэппинг и temporary corrections уходят в implementation.

**Выигрыши:** leverage — один interface на ~12 вызовов-клиентов; locality — retry-мэппинг в одном модуле; появляется прямой `llm_test.go` без HTTP/настроек/фейкового контракта; новый тип анализа = 1 правка.

---

## Кандидат 2. Один сборщик контекста анализа — `Strong`

**Файлы:** `worker.go:461-613` (`analyzeEvent`) · `task_extraction.go:60-110` (`completeTaskExtraction`) · `mail_memory.go` · `resource_context.go` · `subjects.go`.

**Проблема.** Сборка того, что видит модель, существует в двух почти одинаковых копиях: identity/assignment, context-строки, attachments, memory-prompt — оба пути собирают это заново, без связи на compile-time. Они уже разошлись: `previous_thread_summary` ограничен 4000 в `analyzeEvent` и 2000 в отложенном извлечении задач — модель видит разное в зависимости от пути.

**Решение.** Вынести сборку контекста анализа в один module («analysis context builder») с одним interface; `analyzeEvent` и цикл извлечения задач — тонкие вызовы. Естественно стыкуется с кандидатом 1: сборщики payload — главные клиенты interface'а LLM.

```mermaid
flowchart TD
  A[analyzeEvent] --> B["analysis context builder<br/>(один набор правил)"]
  T[task extraction loop] --> B
  B --> L[LLM module — кандидат 1]
```

**Выигрыши:** locality — «что видит модель» меняется в одном месте; дрейф путей невозможен; fixture «одно проанализированное письмо» переиспользуется тестами.

---

## Кандидат 3. Контракт плагина в одном месте — `Strong`

**Файлы:** `plugins.go` (1 125, 62 SQL-вызова) · `plugin_package.go` (521) · `plugin_supervisor.go` (311) · `plugins/*/sdk/index.mjs` (387–389 × 4) · `mts_sync.go` (592).

**Проблема.** Контракт плагина размазан по многим местам:

- merge capability повторен дословно в четырёх местах: `plugins.go:507-514`, `713-723`, `780-789`, `1113-1116` — плюс список ключей в `pluginConfigurationUnchanged` (`plugins.go:68`); новое поле манифеста = 5 правок;
- SDK скопирован в четыре плагина и уже дрейфует (jira отличается от mts_link/gitlab); `signedPlugin` в Go — пятая, зеркальная реализация канонической строки подписи;
- id пакета mts_link протекает в шесть файлов сервера: `admin.go:88-148`, `setup_wizard.go:23,88`, `source_credentials.go:16`, `plugins.go:861-863,1081-1125`, `plugin_preconfiguration.go:89-98`, `connectors.go:65-66` — рядом сосуществует 592-строчный legacy-коннектор `mts_sync.go` и его Node-замена.

```mermaid
flowchart LR
  MF["новое поле манифеста"] --> M1["merge #1 plugins.go:507"]
  MF --> M2["merge #2 plugins.go:713"]
  MF --> M3["merge #3 plugins.go:780"]
  MF --> M4["merge #4 plugins.go:1113"]
  MF --> M5["pluginConfigurationUnchanged:68"]
  SDK["sdk/index.mjs"] --> P1[vendored: jira]
  SDK --> P2[vendored: mts_link]
  SDK --> P3[vendored: gitlab]
  SDK --> P4[vendored: confluence]
  SIGN["signedPlugin (Go)"] -. пятая копия канонической строки .-> SDK
  classDef leak stroke:#dc2626,stroke-width:2px;
  class M1,M2,M3,M4,M5 leak
```

**Решение.** Один module применения манифеста: merge/clone/unchanged — одна реализация, install/upgrade/migrate — тонкие вызовы. SDK — из одного источника; подпись канонической строки описана один раз и покрыта тестом согласования Go ↔ JS. mts-специфика — за adapter'ом миграции, а не в общем коде установщика.

**Выигрыши:** locality — поле манифеста = 1 правка вместо 5; fix подписи SDK больше не ×4 копий; тест контракта Go ↔ JS на одном seam; удаление `mts_sync.go` перестаёт задевать установщик.

---

## Кандидат 4. Скелет синхронизации источников — `Worth exploring`

**Файлы:** `exchange.go` (710) · `mail.go:313-499` (`persistMail`) · `mts_sync.go` (592) · `folder_sources.go` · `source_credentials.go` · `worker.go:857-931` · `internal/exchangeclient` (172).

**Проблема.** Форма «занять источник → advisory lock → heartbeat → fetch → persistMail → курсоры → checkpointSource → component status» повторена трижды без общего module. Более того, `plugins.go:305-360` четвёртый раз повторяет семантику счётчиков отказов из `syncSources` (`worker.go:899-920`). Правка checkpoint'а или учёта сбоев = 3–4 файла. Seams `exchangeclient` прикрывает только транспорт; EWS-протокол (свой парсер XML `exchange.go:25-85`, пагинация, извлечение имени операции нарезкой SOAP-строк `exchange.go:105-130`) живёт в `exchange.go`.

**Решение.** Поднять seam: скелет синхронизации — один глубокий module; коннекторы становятся adapter'ами «дай следующую партию событий». EWS-протокол уходит в `exchangeclient`, где его уже ждёт второй потребитель — `cmd/exchange-diagnostic`.

**Выигрыши:** два adapter'а уже есть (соединитель и диагностический CLI) — seam настоящий; locality — checkpoint и сбои в одном месте; новый источник = один adapter; тест синхронизации без Exchange.

---

## Кандидат 5. Жизненный цикл события: одно представление — `Worth exploring`

**Файлы:** `worker.go:192-332` (`processEvent` · claim SQL · requeue SQL) · `eventThreadReady`.

**Проблема.** Одна машина состояний события (PENDING → PROCESSING → COMPLETED/FAILED + requeue по версии схемы) записана четыре раза на двух языках, и согласованность держится только комментариями:

1. claim SQL — `worker.go:208-228`, 20 строк с четырьмя `NOT EXISTS`-стражами (mid-sync источника, порядок писем в источнике, PROCESSING в том же потоке, pending task-extraction);
2. requeue SQL — `worker.go:230-240`, версии схемы (`semantic_version<2`, `mailing_version<1`, `delegation_extraction_version<4`, `meeting_summary_version<2`) зашиты в литерал;
3. `eventThreadReady` — `worker.go:310`, те же предикаты процедурно;
4. retry-ветка — `worker.go:262-289` + ретрай-мэппинг `llm_recent.go:142-170`.

Новое состояние или причина requeue согласуется вручную во всех четырёх местах.

**Решение.** Предикаты eligible/retry/requeue — один module с одним interface; SQL-представление — деталь implementation. Claim, requeue и проверка готовности потока — вызовы, а не копии.

**Выигрыши:** locality — правило порядка событий одно; таблица переходов тестируется без Postgres.

---

## Кандидат 6. store: поднять seam или зафиксировать как есть — `Speculative`

**Файлы:** `internal/store` (250 + 62 миграции) · `server.go:119-174` (`q.rows`/`q.insert`/`q.update`) · 658 inline SQL по пакету server.

**Проблема.** Seam магазина стоит ниже, чем меняется поведение. `store.DB` повторяет форму pgx (deletion test: `Migrate` держит complexity — advisory lock, совместимость с Alembic, версию схемы; CRUD-половина — прозрачный переходник). SQL — лингва-франка пакета: worker.go, plugins.go, tasks.go, notification_policy.go, delegations.go владеют по 15–68 запросов каждый. Side-effect'ы спрятаны в общем write-пути: `q.insert`/`q.update` (`server.go:137-174`) делают stringly dispatch по имени таблицы, добавляют уведомления задач и advisory-lock `726941831` — изменение семантики уведомлений задач живёт в общем пути записи, а не рядом с логикой задач.

```mermaid
flowchart TD
  W["worker.go · plugins.go · tasks.go · …"] -->|"658 inline SQL"| DB[("Postgres")]
  W --> Q["q.insert / q.update server.go:137–174"]
  Q -->|"stringly dispatch + side-effect уведомлений"| DB
  ST["store: Rows/One/Get/Insert/Update + Migrate"] -. прозрачный переходник pgx .-> DB
  classDef leak stroke:#dc2626,stroke-width:2px;
  class Q leak
```

**Решение (узкий вариант).** Не переписывать слой данных: вынести side-effect'ы `q.insert`/`q.update` ближе к логике задач и уведомлений; владение запросами — по кластерам из кандидатов 1–5, где они уже образуются.

**ADR-заметка.** Inline-SQL-везде — фактически принятое решение. Если оставить как есть, стоит зафиксировать ADR, чтобы будущие ревью не поднимали этот кандидат заново.

---

## Главная рекомендация

**Кандидат 1 — сузить interface вызова LLM.** Это самый горячий участок по churn (llm.go — 20 коммитов с апреля, worker.go — 35, llm_fix_manifest.json — 98), через него проходит каждый путь анализа, и именно ширина interface — причина того, что у файла в 974 строки нет собственного `llm_test.go`: сегодня тест анализа = контейнер Postgres + HTTP + настройки + рукописный фейковый контракт модели. Кандидат 2 логично докатывается следом тем же движением — сборщики payload являются главными клиентами этого interface.

Дополнительно отмечены как почти готовые модули с низким приоритетом: диагностическое трио (`diagnostic_reports.go` + `diagnostic_delivery.go` + `diagnostic_recommendations.go` — чистейшая граница в пакете), RAG (`rag.go` + `rag_folders.go` + embedding), делегирования (`delegations.go` — одна точка входа из ядра, самый дешёвый вынос).
