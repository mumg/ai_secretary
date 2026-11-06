# Контейнеры учебного продукта

Обезличенный пример: названия, технологии и ID вымышлены.
Все внутренние части учебного продукта принадлежат МТС.
Подсистема уведомлений без BI_ подтверждена пользователем,
внешний поставщик — сторонняя организация.

```mermaid
C4Container
  title Контейнеры учебного продукта
  Person(user, "Пользователь", "Работает с порталом")
  System_Boundary(product, "Учебный портал — BI_DEMO_PORTAL") {
    Container(web, "Веб-клиент", "JavaScript", "Отображает интерфейс")
    Container(api, "Сервис запросов", "Go", "Обрабатывает запросы")
    ContainerDb(db, "База данных", "PostgreSQL", "Хранит учебные записи")
  }
  System_Ext(partner, "Внешний поставщик", "Справочные данные")
  Rel(user, web, "Открывает интерфейс", "HTTPS")
  Rel(web, api, "Передаёт запрос", "JSON/HTTPS")
  Rel(api, db, "Читает и сохраняет записи", "SQL")
  Rel(api, partner, "Получает данные", "HTTPS")
  UpdateElementStyle(web, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateElementStyle(api, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateElementStyle(db, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateLayoutConfig($c4ShapeInRow="3", $c4BoundaryInRow="1")
  UpdateRelStyle(user, web, $offsetX="0", $offsetY="-55")
  UpdateRelStyle(web, api, $offsetX="-35", $offsetY="-70")
  UpdateRelStyle(api, db, $offsetX="-35", $offsetY="-70")
```
