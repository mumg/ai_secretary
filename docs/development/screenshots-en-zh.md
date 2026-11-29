# Демоскриншоты EN и ZH

Отдельный набор **Google Play для Android 0.7.156** от 10.10.2026 хранится в
локальном каталоге `platforms/android/play/`. В нём по пять снимков 1080×1920
с синтетическими данными для английской и упрощённой китайской карточек.
Подробности в [руководстве Android](../../platforms/android/README.md#google-play).
Наборы ниже относятся к предыдущей съёмке других платформ и форматов.

Сняты 28 сентября 2026 с реальных интерфейсов версии 0.7.64. Все задачи, письма, люди и ответы в этих наборах вымышлены. Рабочие установки и пользовательские данные не использовались. `capture.json` рядом с каждым набором содержит размеры и SHA-256.

| Платформа | English | 简体中文 | Экранов |
| --- | --- | --- | ---: |
| iPhone 6.9″ | [задачи](../../assets/ios/en-US/iphone-6.9/01-tasks.png) · [поручение](../../assets/ios/en-US/iphone-6.9/04-delegation-detail.png) · [чат](../../assets/ios/en-US/iphone-6.9/06-chat.png) | [задачи](../../assets/ios/zh-CN/iphone-6.9/01-tasks.png) · [поручение](../../assets/ios/zh-CN/iphone-6.9/04-delegation-detail.png) · [чат](../../assets/ios/zh-CN/iphone-6.9/06-chat.png) | 5 + 5 |
| Android phone | [задачи](../../assets/android/en-US/phone/01-tasks.png) · [поручения](../../assets/android/en-US/phone/02-delegations.png) · [детали](../../assets/android/en-US/phone/05-delegation-details.png) | [задачи](../../assets/android/zh-CN/phone/01-tasks.png) · [поручения](../../assets/android/zh-CN/phone/02-delegations.png) · [детали](../../assets/android/zh-CN/phone/05-delegation-details.png) | 5 + 5 |
| Android Pixel Fold, раскрытый экран | [задачи](../../assets/android/en-US/fold/01-tasks.png) · [поручения](../../assets/android/en-US/fold/02-delegations.png) · [детали](../../assets/android/en-US/fold/05-delegation-details.png) | [задачи](../../assets/android/zh-CN/fold/01-tasks.png) · [поручения](../../assets/android/zh-CN/fold/02-delegations.png) · [детали](../../assets/android/zh-CN/fold/05-delegation-details.png) | 5 + 5 |
| Web 1440×1000 | [план](../../assets/web/en-US/tasks.png) · [встреча](../../assets/web/en-US/meeting-context.png) · [чат](../../assets/web/en-US/chat.png) · [состояние](../../assets/web/en-US/status.png) | [план](../../assets/web/zh-CN/tasks.png) · [встреча](../../assets/web/zh-CN/meeting-context.png) · [чат](../../assets/web/zh-CN/chat.png) · [состояние](../../assets/web/zh-CN/status.png) | 4 + 4 |

Полные наборы: [iOS EN](../../assets/ios/en-US/capture.json), [iOS ZH](../../assets/ios/zh-CN/capture.json), [Android EN](../../assets/android/en-US/capture.json), [Android ZH](../../assets/android/zh-CN/capture.json), [Pixel Fold EN](../../assets/android/en-US/fold/capture.json), [Pixel Fold ZH](../../assets/android/zh-CN/fold/capture.json), [Web EN](../../assets/web/en-US/capture.json), [Web ZH](../../assets/web/zh-CN/capture.json).

Повторная съёмка: iOS — `AppStoreScreenshotsUITests` в симуляторе; Android — `RuStoreScreenshotsTest` с аргументом `screenshotLocale=en|zh` и скрипт `platforms/android/rustore/scripts/pull_screenshots.py --locale en|zh --form-factor phone|fold`; Web — `PREVIEW_LOCALE=en|zh node platforms/web/preview.cjs` и Chromium. Для Android-эмулятора API 33+ до запуска instrumentation-теста выдайте `POST_NOTIFICATIONS` через `adb shell pm grant net.muratov.assistant android.permission.POST_NOTIFICATIONS`. Снимки Fold сняты в раскрытом формате 2076×2152 с плотностью 390 dpi.
