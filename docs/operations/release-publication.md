# Публикация GitHub Releases

Исходники и проверки сборок остаются в `mumg/ai_secretary`. Готовые DMG,
Windows EXE и Android APK публикуются в `mumg/ai_secretary_releases`.
`README.md` репозитория выпусков содержит только информацию о продукте.

## Доступ для GitHub Actions

Создайте fine-grained personal access token для владельца `mumg`:

- доступ только к репозиторию `ai_secretary_releases`;
- разрешение **Contents: Read and write**;
- срок действия и ротация по вашей политике.

В исходном репозитории `ai_secretary` добавьте токен в
**Settings → Secrets and variables → Actions → New repository secret** под
именем `RELEASES_TOKEN`. Личный SSH-ключ на компьютере используется для `git
push`, но не передаётся раннерам GitHub Actions.

## Выпуск

Для macOS и Windows соответствующий workflow проверяет сборку и контрольные
суммы, затем публикует уже проверенный артефакт. Android workflow собирает и
проверяет подписанный APK. Публикация выполняется по тегу платформы либо через
`workflow_dispatch` с `publish=true`; обычный push в `main` не публикует релиз.

Каждый релиз содержит `Source commit: <SHA>` в описании. Повторный запуск с тем
же SHA сохраняет исходные файлы. Совпадающий тег с другим SHA завершает
публикацию ошибкой: для изменённого кода требуется новая версия.

Тег релиза создаётся на ветке `main` репозитория выпусков. Исходный SHA
относится к `ai_secretary` и фиксируется в описании, потому что этого коммита
нет в репозитории выпусков.
