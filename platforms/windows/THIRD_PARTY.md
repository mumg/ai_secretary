AI Секретарь — Windows

Этот установщик включает компоненты с собственными лицензиями:

Electron — MIT License и лицензии Chromium: файлы LICENSE и LICENSES.chromium.html в desktop.
PostgreSQL — PostgreSQL License: https://www.postgresql.org/about/licence/
WinSW — MIT License: https://github.com/winsw/winsw/blob/v2.12.0/LICENSE.txt
Caddy — Apache License 2.0: https://github.com/caddyserver/caddy/blob/v2.10.2/LICENSE
Node.js — лицензии Node.js и включённых компонентов: файл bin/LICENSE, https://nodejs.org/en/about/license/
Microsoft Visual C++ Redistributable — условия Microsoft: https://visualstudio.microsoft.com/license-terms/

Python runtime и пакеты Python не включены. Исходники приложения:
https://github.com/mumg/ai_secretary

Установка Microsoft Visual C++ Redistributable выполняется при необходимости.
Ollama не включена и настраивается отдельно.
Вариант with-embeddinggemma-2 включает EmbeddingGemma 2 BF16: Apache License 2.0,
полный текст и сведения о модели находятся в embedding/MODEL-LICENSE и embedding/MODEL-NOTICE.
Обычный установщик содержит движок llama.cpp без весов моделей.

Go и зависимости сервера: лицензии в third_party, версии в go-modules.txt.
Календарные данные получены из holidays 0.104; лицензия MIT в third_party.

Go-парсер документов: лицензии и версии зависимостей в third_party/document-parser.

Установочный помощник Go: лицензии и версии зависимостей в third_party/windows-setup.

FastFlowLM 1.0.11 — AMD NPU runtime; LICENSE_RUNTIME.txt (MIT), LICENSE_BINARY.txt и THIRD_PARTY_NOTICES.txt включены без изменений в embedding/fastflowlm. Ядра NPU распространяются в исходном бинарном виде по разрешению AMD; https://github.com/ROCm/FastFlowLM/tree/v1.0.11. Веса моделей и драйвер AMD NPU не включены.
