# Сценарий передачи уведомления

Обезличенный пример: названия, технологии и ID вымышлены.
Все внутренние части учебного продукта принадлежат МТС.
Подсистема уведомлений без BI_ подтверждена пользователем,
внешний поставщик — сторонняя организация.

```mermaid
C4Dynamic
  title Передача учебного уведомления
  Container(web, "Веб-клиент МТС", "JavaScript", "Передаёт запросы")
  Container(api, "Сервис BI_DEMO_PORTAL", "Go", "Обрабатывает запросы")
  System_Ext(notify, "Подсистема уведомлений МТС", "МТС подтверждено пользователем")
  RelIndex(1, web, api, "Передаёт запрос по HTTPS")
  RelIndex(2, api, notify, "Передаёт уведомление по HTTPS")
  UpdateElementStyle(web, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateElementStyle(api, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateElementStyle(notify, $bgColor="#E51400", $fontColor="#FFFFFF", $borderColor="#E51400")
  UpdateRelStyle(web, api, $offsetX="-30", $offsetY="-90")
  UpdateRelStyle(api, notify, $offsetX="-30", $offsetY="-90")
```
