# Учебная среда развёртывания

Обезличенный пример: названия, технологии и ID вымышлены.
Все внутренние части учебного продукта принадлежат МТС.
Подсистема уведомлений без BI_ подтверждена пользователем,
внешний поставщик — сторонняя организация.

```mermaid
C4Deployment
  title Развёртывание учебного продукта
  Deployment_Node(client, "Рабочее место", "Браузер", "Учебная среда") {
    Container(web, "Веб-клиент МТС", "JavaScript", "Отображает интерфейс")
  }
  Deployment_Node(server, "Сервер приложений", "Linux", "Учебная среда") {
    Container(api, "Сервис BI_DEMO_PORTAL", "Go", "Обрабатывает запросы")
    ContainerDb(db, "База BI_DEMO_PORTAL", "PostgreSQL", "Хранит записи")
  }
  Rel(web, api, "Передаёт запрос", "HTTPS")
  Rel(api, db, "Сохраняет данные", "SQL")
  UpdateElementStyle(web, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateElementStyle(api, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateElementStyle(db, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateRelStyle(web, api, $offsetX="-25", $offsetY="-85")
```
