# Локальная лаборатория LLM

Для деловой приёмки чата используются наборы `user-journeys`,
`business-acceptance`, `memory-coverage` и `artifact-application` из
`regression/live/suites.json`. Методика и матрица сценариев находятся в
[требованиях](../requirements/llm-headless-lab.md), результаты текущего прогона —
в [отчёте приёмки](diagnostics/chat-business-acceptance-2026-11-15.md).
В пользовательских репликах нет команд исправления инструментов или планов.
Технические checkpoint-тесты учитываются отдельно.

Проверка настоящего веб-интерфейса:
`node platforms/web/tests/chat-business-browser.cjs dist/llm-lab-business-ui/state.json`.
Сначала этот отдельный стенд запускается через `llm_lab.py --state-dir
dist/llm-lab-business-ui start`. Нужен установленный Chrome/Chromium; допустим
`CHROME_BIN`. Проверка принимает только состояние стенда под `dist/` текущего
рабочего дерева. Она открывает UI, создаёт разговор, отправляет обычную просьбу
о текстовой памятке, ждёт завершения, копирует и вставляет исходник в поле
ввода без отправки, снова открывает сохранённый результат и проверяет узкий
экран. API не подменяется. JSON-отчёт и скриншоты сохраняются в `artifacts/`
этого стенда. Это отдельный явный прогон с настоящей LLM, а не часть обычных
frontend-unit тестов.

Файлы для `user-journeys` генерируются `scripts/chat_eval_fixtures.py --output
dist/llm-lab/fixtures`; путь передаётся через `LIVE_CHAT_EVAL_FIXTURES`.
Без этой переменной сохранена прежняя схема `LIVE_LLM_ARTIFACT_DIR/fixtures`.
Набор также содержит отдельные технические проверки больших источников;
для деловой приёмки выбираются сценарии с обычными пользовательскими репликами.

Требования: [headless-стенд](../requirements/llm-headless-lab.md).
Запускать из основного рабочего дерева в `devel`. Поддерживаются macOS и Linux.
Python 3.10+, Go из `backend/go.mod`, Node.js 24 и PostgreSQL 17 с `pg_trgm`
нужны локально. CLI сначала ищет уже загруженные инструменты в
`dist/macos/toolchain`, затем PATH. Альтернативные пути задаются через
`LLM_LAB_GO`, `LLM_LAB_NODE`, `LLM_LAB_PG_CTL`.

Однократно импортировать выбранное подключение из работающего приложения:

```sh
python3 scripts/llm_lab.py import-profile \
  --source-data-dir "$HOME/Library/Application Support/AI Secretary"
```

Создаётся `~/.config/ai-secretary-llm-lab/model.json` с правами 600.
Импорт не перезаписывает существующий профиль. Можно самостоятельно создать
такой приватный файл, передав `--profile /private/path/model.json` в `start`:

```json
{
  "provider": "openai_compatible",
  "base_url": "http://127.0.0.1:11434/v1",
  "model": "example-model",
  "api_key": "",
  "settings": {},
  "defaults": {}
}
```

Профиль содержит ключ подключения, поэтому хранится вне checkout. Стенд не
подключает почту, календари и источники установленного приложения.

```sh
python3 scripts/llm_lab.py start
python3 scripts/llm_lab.py status
python3 scripts/llm_lab.py chat 'В учебном наборе 17 и 26 деталей. Сколько всего?'
python3 scripts/llm_lab.py chat 'Измени формулировку ответа' --session SESSION_ID
python3 scripts/llm_lab.py test --suite live
python3 scripts/llm_lab.py test --suite regressions
python3 scripts/llm_lab.py test --suite renderer
python3 scripts/llm_lab.py test --suite preview-repair
python3 scripts/llm_lab.py test --suite protocol-ab
python3 scripts/llm_lab.py test --suite event-chain --timeout 50m
python3 scripts/llm_lab.py test --suite artifact-pipeline --timeout 25m
python3 scripts/llm_lab.py test --suite drawio
python3 scripts/llm_lab.py stop
```

`status` доступен и во время прогона. Отменить опыт, не останавливая стенд:
`python3 scripts/llm_lab.py cancel REQUEST_ID`.

`artifact-pipeline` — отдельный прототип исполнителя, а не штатный chat agent:
реальные LLM-планирование и генерация raw XML, смысловой поиск системой,
сохранение XML до вызова draw.io, экспорт PNG и отдельный показ готового PNG.
Нужен настроенный настоящий embedding-сервис через `RAG_EMBEDDING_URL`,
`RAG_EMBEDDING_MANAGED_URL` и `RAG_EMBEDDING_KEY_FILE` для локального сервиса.
Пустой/частичный индекс и лексический fallback не засчитываются.
Прогон добавляет только в тестовую БД пакет `lab_png_preview` версии 0.0.1;
он использует обычные SDK, workspace и preview transport. Контракты draw.io
не меняются. Совместимость типов пока задаёт явный адаптер стенда.
Методика и результаты: [артефактный конвейер](diagnostics/llm-artifact-pipeline.md).

`start` собирает native сервер и document-parser, запускает собственный
PostgreSQL, применяет миграции и запускает API/worker. Адрес и модель выводятся
при старте. Корень по умолчанию — `dist/llm-lab`; `--state-dir dist/другое-имя`
перед подкомандой позволяет завести другой стенд. Изменённый Go-код применяется
через `stop` и `start`; веб-ресурсы берутся прямо из рабочего дерева.
Для Linux с другой доступной UTF-8-локалью: `start --locale C.UTF-8`.
Базы и артефакты сохраняются между перезапусками. Для чистого эксперимента
выбрать новый `--state-dir`. Изменяющие команды одного стенда выполняются
последовательно; статус и отмена доступны во время работы.

Проверка плагина из исходников, например draw.io:

```sh
npm --prefix plugins/drawio run build
python3 plugins/drawio/build_plugin.py --output dist/drawio.secretary-plugin
python3 scripts/llm_lab.py plugin dist/drawio.secretary-plugin
python3 scripts/llm_lab.py chat 'Создай учебную C4 Context диаграмму магазина в draw.io и покажи предпросмотр'
```

Рендерер использует отдельный скрытый браузерный worker
`platforms/macos/editor-worker.cjs`. Если установлен npm-пакет Electron в
`platforms/macos/node_modules`, CLI находит его автоматически; иначе указать
`SECRETARY_EDITOR_RUNTIME` (исполняемый Electron) и
`SECRETARY_EDITOR_RUNTIME_ENTRY` (абсолютный путь к `editor-worker.cjs`).
Полная сборка и запуск приложения не требуются. На Linux для этого worker
нужна графическая сессия или Xvfb. Чат и проверки без визуальных плагинов
работают без браузерного runtime.

Наборы заданы в [regression/live/suites.json](../regression/live/suites.json).
`source-pagination` проверяет реальной LLM синтетический журнал чтения: полная
цепочка страниц принимается, а пропущенная середина отклоняется. Это отдельная
проверка решения review, не приёмка пользовательского запроса целиком.
`live` проверяет штатный чат и семантическую проверку наличия предпросмотра
с реальной моделью; проверяет отключение рассуждений в фактическом запросе
review. `regressions` запускает `TestReportedProcessingRegressions` без
сетевых вызовов к LLM. Изолированная тестовая БД общая для запуска, схемы
создаются и удаляются каждым тестом штатным `testServer`.
`renderer` создаёт и показывает настоящую диаграмму через плагин и скрытый
браузер без участия модели. `drawio` проверяет тот же путь от пользовательской
просьбы с настоящей LLM и проверяет наличие файла и корректного PNG в БД.
Это отдельный более длительный сценарий: на текущей модели он может выявить
ошибку планирования; неуспех сохраняется как неуспех, а не как одобрение.

`preview-repair` продолжает только сбойный шаг показа draw.io. Уже созданный
обезличенный C4 Context с шестью узлами и пятью связями импортируется в отдельную
тестовую БД; модель получает прежний отказ `page: {"const":"all"}` и штатный
промпт выполнения. Проверка требует единственного вызова `preview_drawio` для
того же файла, проверяет полный контракт, настоящий PNG и заключение проверки
результата. Новое создание диаграммы и перепланирование считаются ошибкой.
Приложение не запускается и не обновляется.

`protocol-ab` — экспериментальное сравнение действующей JSON-схемы решения
и нативных вызовов функций на одном checkpoint конвертации C4 в draw.io.
Запускает по три сессии на вариант, использует общий диспетчер, реальный
плагин и PNG, сохраняет метрики всех попыток. Это отдельный opt-in набор,
он не меняет транспорт установленного приложения. Методика и ограничения:
[описание эксперимента](diagnostics/llm-protocol-ab.md).

`event-chain` запускает полную двухходовую цепочку с реальным планированием:
Mermaid C4 Context → перевод в draw.io → PNG в чате. Сравниваются штатные
снимки и экспериментальная история событий при одинаковом JSON-протоколе.
По умолчанию — одна пилотная пара; `LLM_CHAIN_REPETITIONS=3` включает три пары.
Методика, калибровка и ограничения:
[полная цепочка](diagnostics/llm-event-history-chain.md).

Для существующих или новых тестов с тегом `live_llm`:

```sh
python3 scripts/llm_lab.py test --suite live --run '^TestLiveChatFoundTimeAppearsInAnswerOrConcreteProposal$'
```

Чтобы отладить вызов, на котором уже произошёл сбой, извлечь `call.request`
из события `request` сохранённого `debug.sse` в приватный JSON, затем:

```sh
python3 scripts/llm_lab.py test --suite replay --request dist/llm-lab/replay/request.json
```

Replay начинает с исполняемого шага сохранённого плана, передаёт прежний промпт
и контекст в текущий транспорт LLM, проверяет полную схему решения и запускает
выбранные локальные инструменты. Следующий батч получает фактические результаты
плагина. Создание диаграммы повторно после сохранения считается ошибкой теста.
Проверка заканчивается настоящим PNG и review исходного ожидаемого результата.
Определение намерения и построение плана с начала не запускаются.

Добавлять новые реальные сценарии как `*_live_test.go`: создавать сервер через
`liveConnectionServer(t)`, подключать `liveLLMWireTrace(t,s)`, сохранять
результаты через `journeyArtifact` и проверять факты. Для файлового сценария
можно использовать `livePreviewServer` и `journeyParser`; парсер берётся
из `LIVE_DOCUMENT_PARSER`, а не из установленного приложения. Для готовых
файлов journey-набора запустить `scripts/chat_eval_fixtures.py --output`
с каталогом fixtures выбранного прогона (нужны python-docx, openpyxl, reportlab).

Каждый прогон сохраняет свой каталог в `dist/llm-lab/artifacts/`: `summary.json`,
структурированный `go-test.jsonl`, фактические запросы/ответы в `wire/`, результаты
сценариев. CLI чата сохраняет `debug.sse`, `request.json`, `execution.json`;
запрос debug подписывается до начала генерации. Логи процессов — в `logs/`.
Трассы могут содержать весь учебный промпт и ответ модели; не публиковать их
без просмотра. Ключ модели и пароль БД в консоль и трассы не выводятся.

При ошибке запуска CLI останавливает свои сервисы. Если процесс был аварийно
убит, сначала выполнить `stop`, затем `start`. Остановка проверяет сохранённую
идентичность процесса, чтобы не завершить посторонний процесс с повторно
использованным PID.


Для продолжения презентационной цепочки с сохранённого JSON-снимка используйте
`LIVE_ARTIFACT_CHECKPOINT=/absolute/path/checkpoint.json` и
`python3 scripts/llm_lab.py test --suite artifact-application --run '^TestLiveArtifactPresentationResume$' --timeout 30m`.
Снимок имеет форму `{"value": {…}}`; файловые ресурсы при переносе в новую
изолированную установку адресуются кодами пакета навыка. Проверка загружает
снимок, выполняет инспекцию, адресное исправление реальной LLM, сборку и показ;
содержание не генерируется заново. Отдельная индексация каталога реальным
encoder предшествует поиску инструментов.

Не запускайте независимые серверные наборы одновременно в разных схемах одной
БД: уведомления PostgreSQL и advisory-семафор могут влиять на проверки
бездействия и загрузки. Для параллельного исполнения нужны отдельные UTF8-БД
с проверкой `lower('Таблица')`, а не только разные схемы.


Для проверки автоматического исправления технической компоновки:

```sh
python3 scripts/llm_lab.py test --suite artifact-presentation-repair --timeout 20m
```

Набор загружает обезличенный проблемный макет из fixture, исходный запрос
содержит только содержание презентации и просьбу показать её. Реальные
инспекция и LLM-правка должны сохранить смысл, заметки и ID слайдов, затем
создать PPTX и два PNG. Начальная генерация содержания и технические подсказки
пользователя отсутствуют. Путь к encoder и его ключ задаются штатной конфигурацией
headless-окружения; секреты не включаются в fixture.
