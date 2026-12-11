# Docker-развёртывание

Compose-файлы, Dockerfiles и скрипты запуска находятся здесь. Все команды
выполняются из корня репозитория:

```sh
platforms/docker/compose.sh -f platforms/docker/compose.local-web.yaml up -d --build
platforms/docker/compose.sh ps
platforms/docker/compose.sh logs api worker
platforms/docker/version_upgrade.sh --check
```

`compose.sh` выбирает основной `compose.yaml` и задаёт корень репозитория как
каталог Compose-проекта. `.env`, `secrets/`, `config/`, относительные bind mounts
и имена томов сохраняют прежнее расположение. Версия берётся из корневого
`version`; её можно явно переопределить через `APP_VERSION` для локальной сборки.
Дополнительные `-f` передаются после основного файла. Локальный режим и
HTTPS-конфигурации описаны в [основном README](../../README.md).

Прямой вызов Compose должен задавать тот же каталог проекта:

```sh
docker compose --project-directory . -f platforms/docker/compose.yaml config
```

`build-images.sh` собирает прежний набор образов API, парсера и инициализации
сертификатов. Dockerfiles всех пяти серверных образов находятся в этом каталоге;
контекст их сборки — корень репозитория.

При обновлении старой Git-установки `version_upgrade.sh` сначала сохраняет
конфигурацию, затем после `git pull` подставляет новые пути для перенесённых
Compose-файлов. Существующие локальные overrides и Docker volumes сохраняются.
Локальный `compose.letsencrypt.yaml` остаётся исключённым из Git; при ручном
переходе перенесите его в `platforms/docker/`, сохранив содержимое.

Для первого перехода со старой структуры сначала получите новые исходники
через `git pull --ff-only`, затем используйте новый путь к скрипту. Запущенные
контейнеры при этом продолжают работать: скрипт распознаёт прежние пути в их
Compose labels и проверяет сохранность подключений перед обновлением сервисов.

## LibreChat в общем AI-чате

Встроенное окно LibreChat доставляется вместе с сервером Секретаря. Он
обслуживает окно в разделе «Чат с AI» по пути `/librechat/` и использует общую
PostgreSQL. Смотрите [требования к интеграции](../../requirements/chat/librechat.md).
