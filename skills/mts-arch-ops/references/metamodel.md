# Структура и выбор схемы

`metamodels/` — каталог разных метамоделей, TechGov — основная, но не единственная.
В каждой метамодели `README.md` объясняет назначение; `schemas/` содержит
ограничения структуры; `configs/models/` — соответствие имён файлов схемам,
политики и JSONata-преобразование в единую модель; `configs/views/` — выборку
и отображение модели, например в C4 draw.io; `examples/` — примеры.
Примеры и виды не заменяют JSON Schema. Поддерживаемый в исходной документации
JSONata — 1.5.4; навык читает конфигурацию, но не запускает ArchOps.

Для TechGov типичная структура:

```text
products/<product-id>-<name>/
  <name>-prod-ARCHOPS.yaml
  systems/<system>-sys-ARCHOPS.yaml
  systems/<system>/<container>-container-ARCHOPS.yaml
```

Дочерние элементы могут быть вложены в родительский YAML. Один файл и набор
файлов допустимы; директория сама по себе не задаёт владельца. Не объединяй
повторные определения молча: сначала различи дубликат, конфликт и одинаковый
фрагмент, предоставленный повторно.

Маршрутизация из `configs/models/techgov.yaml`:

| Суффикс | Корень документа | Схема |
| --- | --- | --- |
| `prod-ARCHOPS.yaml` | `products` | [product-v2.json](schemas/product-v2.json) |
| `sys-ARCHOPS.yaml` | `systems` | [systems-v2.json](schemas/systems-v2.json) |
| `container-ARCHOPS.yaml` | `containers` | [container-v2.json](schemas/container-v2.json) |
| `vs-ARCHOPS.yaml` | `valueStreams` и `schema` | [value_stream-v1.json](schemas/value_stream-v1.json) |
| `ext-ARCHOPS.yaml` | `externals` | [externals-v1.json](schemas/externals-v1.json) |
| `infra-ARCHOPS.yaml` | `deployments` | [infrastructure-v1.json](schemas/infrastructure-v1.json) |
| `paths-ARCHOPS.yaml` | `paths` | [paths-v2.json](schemas/paths-v2.json) |
| `data-ARCHOPS.yaml` | объект домена: `name`, `entities`, `relations` | [datamodel.json](schemas/datamodel.json) |
| `scenario-ARCHOPS.yaml` | `scenarios` | [scenario-v1.json](schemas/scenario-v1.json) |

`prod-CNP.yaml` указан в `fileExceptions`. Не объявляй его проверенным штатной
маршрутизацией. При явной просьбе анализировать его содержимое выбери схему
по содержимому и объясни отличие от автоматической загрузки ArchOps.

Сопутствующие определения:

- Вложенные системы: [systems-v1](schemas/systems-v1.json), контейнеры:
  [container-v1](schemas/container-v1.json). Отдельные файлы v2 добавляют
  ограничения владельца к этим определениям.
- [Интерфейсы](schemas/interface-v1.json), [зависимости](schemas/dependency-v1.json),
  [роли](schemas/role-v1.json), [взаимодействия ролей](schemas/role_interaction-v1.json),
  [сервисы](schemas/service-v1.json), [технологии](schemas/softwareTech.json).
- Развёртывание: [deployment-v2](schemas/deployment-v2.json) и
  [deployment_node-v2](schemas/deployment_node-v2.json). Старые deployment-v1
  и deployment_node-v1 сохранены для сопоставления, не выбирай их по умолчанию.
- Данные: [dataCategories-v1](schemas/dataCategories-v1.json),
  [datacatalog](schemas/datacatalog.json); не путай каталог с `datamodel.json`.
- Старая [paths-v1](schemas/paths-v1.json) не подменяет активную paths-v2.

Снимок всех 24 схем сохранён без исправлений. Относительные `$ref` разрешаются
от файла содержащей схемы, а `#/definitions/...` — внутри выбранного файла.
Для точного типа, enum, pattern, required и additionalProperties читай исходный
JSON, а не выводи требования из названия поля или документационного описания.

## Уровни и степени связи

Принадлежность элементов TechGov:

| Уровень | Где определён | Ссылка на владельца |
| --- | --- | --- |
| Продукт | `products[].id` (ID `BI_…`) | — |
| Система | `systems[]` в файле системы или вложена в продукт | `productId` или вложенность |
| Подсистема | `systems[]` отдельным файлом | `parentId` (только система, не `BI_…`) |
| Контейнер | `containers[]` в системе или отдельным файлом | вложенность или `systemId` |
| Технология | `tech` продукта или контейнера | элемент, в котором указана |

- Принадлежность (`part_of`): `productId`, `parentId`, `systemId` и вложенность
  элемента в родительский элемент того же файла.
- Связь без принадлежности (`related`): `dependencies`, потребители и поставщики
  интерфейсов, внешние системы и продукты (в том числе указанные комментарием
  `# BI_…` рядом с ID), размещение, сценарии. Зависимость контейнера от системы
  другого продукта не делает контейнер частью того продукта.
- Степени связи: явная (поле в самом элементе), по вложенности, по цепочке через
  другие файлы. Общий префикс ID (`PRO138.offersAndBasket` → `PRO138`) — только
  подсказка для поиска родителя, не основание принадлежности.
- Элемент файла — объект с собственным ID и названием: продукт, система,
  контейнер, интерфейс, база данных, роль, сценарий, узел размещения.
  Технологии с генерированными UUID и ссылки без названия (`dependencies`,
  роли в списке) отдельными элементами не являются.
- `level` объекта называй по таблице: «продукт», «система», «подсистема»,
  «контейнер», «интерфейс», «база данных» и т. п.

Цепочка «подсистема → система → продукт» часто разнесена по файлам одного
каталога `systems/`: файл подсистемы содержит только `parentId`, а `productId`
есть лишь в файле родительской системы. При индексации верни ссылку `part_of`
на родителя из текущего файла; цепочку выше сервер получает из уже
проиндексированного файла родителя и передаёт в `linked_objects`.
