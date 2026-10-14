# Сервис EmbeddingGemma 2

В macOS-поставке отдельная установка этого Python-сервиса не требуется:
`desktop.cjs` управляет встроенным universal llama.cpp и BF16 GGUF-моделью.
Модель включена в DMG и обновляется через **Настройки → База знаний → Встроенные
эмбеддинги**. SHA-256 весов и версия движка входят в профиль поискового индекса;
изменение профиля вызывает переиндексацию. Сборка и пути описаны в `macos/README.md`.
Python-вариант ниже остаётся доступным для серверных и Docker-развёртываний.

Отдельный процесс только для текстовых эмбеддингов. Генеративная LLM и Python
runtime основного Go-сервера не требуются. Модель закреплена на ревизии
`914f7f89142e33e77833254d9c9b90c3cef7303b`, зависимости — в `requirements.txt`.
Загружается текстовая часть без аудио и изображений, вычисления выполняются
в float32. Для первого запуска нужен доступ к хранилищу модели; последующие
запуски могут использовать локальный кэш.

```sh
python3 -m venv .venv/embedding
.venv/embedding/bin/python -m pip install -r embedding-service/requirements.txt
.venv/embedding/bin/python embedding-service/server.py
```

Сервис по умолчанию слушает `127.0.0.1:8090`. API и worker на той же машине
получают `RAG_EMBEDDING_URL=http://127.0.0.1:8090/v1/embeddings`. Для запуска
в Docker используется `compose.rag.yaml`. Номер образа берётся из `version`.

Переменные: `EMBEDDING_HOST`, `EMBEDDING_PORT`, `EMBEDDING_DEVICE`,
`RAG_EMBEDDING_REVISION`, `RAG_EMBEDDING_KEY_FILE`, `HF_HOME`. При удалённом
подключении используйте защищённый транспорт и ключ либо закрытую сеть.
Ключ не передаётся в запросе как текст модели.

`GET /health` возвращает модель и ревизию. `POST /v1/embeddings` принимает
OpenAI-совместимый JSON: `model`, массив `input`, `dimensions: 768`,
`encoding_format: float`. Префиксы задач уже включены вызывающим сервером.
Максимум 16 текстов в пакете; ввод больше контекста модели отклоняется.
Готовность сервиса проверяется только после загрузки модели.

Проверка установленной модели вместе с PostgreSQL:

```sh
TEST_DATABASE_URL='postgres://user:password@localhost/ragtest?sslmode=disable' \
RAG_SMOKE_URL=http://127.0.0.1:8090/v1/embeddings \
go -C backend test ./internal/server -run '^TestRAGRealEmbeddingSmoke$' -count=1
```

База для теста должна быть отдельной тестовой, с установленным pgvector.
Тест использует вымышленные документы, проверяет очередь индексации и выдачу
по перефразированному запросу. Обычный набор тестов использует имитацию
эмбеддингов и не скачивает веса модели.
