# Компоненты сервиса

Обезличенный пример: названия, технологии и ID вымышлены.
Текущий проект — учебный портал BI_DEMO_PORTAL. Его система, сервисы,
компоненты и хранилища сохраняют обычную палитру C4, хотя принадлежат МТС.
Подсистема уведомлений — вне текущего проекта, МТС подтверждено пользователем;
внешний поставщик — сторонняя организация.

```mermaid
C4Component
  title Компоненты сервиса учебного продукта
  Container(web, "Веб-клиент МТС", "JavaScript", "Передаёт запросы")
  Container_Boundary(api, "Сервис продукта BI_DEMO_PORTAL") {
    Component(handler, "Приём запросов", "HTTP", "Проверяет входные данные")
    Component(logic, "Обработка", "Go", "Выполняет правила")
    Component(storage, "Доступ к данным", "SQL", "Сохраняет результаты")
  }
  Rel(web, handler, "Передаёт запрос", "HTTPS")
  Rel(handler, logic, "Передаёт проверенные данные")
  Rel(logic, storage, "Сохраняет результат")
  UpdateLayoutConfig($c4ShapeInRow="3", $c4BoundaryInRow="1")
  UpdateRelStyle(web, handler, $offsetX="0", $offsetY="-50")
  UpdateRelStyle(handler, logic, $offsetX="-30", $offsetY="-65")
  UpdateRelStyle(logic, storage, $offsetX="-30", $offsetY="-65")
```
