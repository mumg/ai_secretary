# Контекст учебного продукта

Обезличенный пример: названия, технологии и ID вымышлены.
Текущий проект — учебный портал BI_DEMO_PORTAL. Его система, сервисы,
компоненты и хранилища сохраняют обычную палитру C4, хотя принадлежат МТС.
Подсистема уведомлений — вне текущего проекта, МТС подтверждено пользователем;
внешний поставщик — сторонняя организация.

```mermaid
C4Context
  title Контекст учебного продукта
  Person(user, "Пользователь", "Отправляет запросы")
  System(portal, "Учебный портал — BI_DEMO_PORTAL", "Обработка запросов")
  System_Ext(notify, "Подсистема уведомлений МТС", "Принадлежность подтверждена пользователем")
  System_Ext(partner, "Внешний поставщик", "Предоставляет справочные данные")
  Rel(user, portal, "Запрос", "HTTPS")
  Rel(portal, notify, "Передаёт уведомление", "HTTPS")
  Rel(portal, partner, "Запрашивает данные", "HTTPS")
  UpdateElementStyle(notify, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateLayoutConfig($c4ShapeInRow="2", $c4BoundaryInRow="1")
  UpdateRelStyle(user, portal, $offsetX="-40", $offsetY="-45")
  UpdateRelStyle(portal, notify, $offsetX="-70", $offsetY="20")
  UpdateRelStyle(portal, partner, $offsetX="55", $offsetY="5")
```
