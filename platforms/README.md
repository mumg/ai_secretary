# Платформы

Клиентские приложения и средства развёртывания собраны в одном каталоге.
Команды ниже выполняются из корня репозитория. Сервер остаётся в `backend/`,
парсер — в `document-parser/`, движок моделей — в `embedding-service/`.
Общие изображения находятся в `assets/`, результаты сборок — в `dist/`.

| Каталог | Назначение | Документация |
| --- | --- | --- |
| `android/` | Android-клиент | [README](android/README.md) |
| `ios/` | iPhone-клиент, отдельный Git-репозиторий | [README](ios/README.md) |
| `macos/` | macOS и общий Electron-интерфейс настольного приложения | [README](macos/README.md) |
| `windows/` | Windows-установщик и службы | [README](windows/README.md) |
| `linux/` | Linux AppImage, DEB и RPM | [README](linux/README.md) |
| `light-desktop/` | Удалённый Electron-клиент для macOS, Windows и Linux | [README](light-desktop/README.md) |
| `web/` | Веб-клиент: `public/`, инструменты и тесты | [README](web/README.md) |
| `browser-extension/` | Расширение браузера | [README](browser-extension/README.md) |
| `docker/` | Dockerfiles, Compose и обновление серверной установки | [README](docker/README.md) |

Примеры:

```sh
npm test --prefix platforms/web
python3 platforms/browser-extension/build.py
python3 platforms/macos/build.py
python3 platforms/windows/build.py --check-version
platforms/docker/compose.sh -f platforms/docker/compose.local-web.yaml config
```

Локальная сборка DMG по умолчанию тестовая, с ad-hoc подписью. Перенос каталогов
не меняет установленные приложения и данные. iOS по-прежнему подключается
отдельным checkout в `platforms/ios/` и исключён из основного Git-репозитория.
