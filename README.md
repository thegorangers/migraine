[Installation]: docs/Installation.md
[Documentation]: docs/Installation.md
[Support]: https://github.com/thegorangers/migraine/issues
[Contributing]: CONTRIBUTING.md

# migraine

<img src="static/images/migraine-logo.webp?sanitize=true" alt="Hugo" width="565">

The best medicine for migraine with migrations

Secure

---

[![GoDoc](https://godoc.org/github.com/thegorangers/migraine?status.svg)](https://godoc.org/github.com/thegorangers/migraine)
[![Tests on Linux, MacOS and Windows](https://github.com/thegorangers/migraine/workflows/Test/badge.svg)](https://github.com/thegorangers/migraine/actions?query=workflow%3ATest)
[![Go Report Card](https://goreportcard.com/badge/github.com/thegorangers/migraine)](https://goreportcard.com/report/github.com/thegorangers/migraine)

[Installation] | [Documentation] | [Support] | [Contributing]

## Star History

<a href="https://www.star-history.com/#thegorangers/migraine&Timeline">
 <picture>
   <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=thegorangers/migraine&type=Timeline&theme=dark" />
   <source media="(prefers-color-scheme: light)" srcset="https://api.star-history.com/svg?repos=thegorangers/migraine&type=Timeline" />
   <img alt="Star History Chart" src="https://api.star-history.com/svg?repos=thegorangers/migraine&type=Timeline" />
 </picture>
</a>

## cli 
* init - Создание конфига, флаги которые описаны выше. Создаём системную таблицу migraine IF NOT EXISTS
* Ориентир на config migraine.yaml
* create - Создание миграций --name, --change-set обязателен, если mode change-set, лишний если mope: plain. Ориентируется на тег или название ветки (стоит подумать), если тега не существовало.
* up (roll) [tag] - Накат всех миграций или до конкретного change set. Храним состояние миграций в бд. При запуске пытаемся создать системную таблицу migraine IF NOT EXISTS.
* down (rollback) [tag] - Откат всех миграций или до конкретного change set
* [lint] - (--strict) Проверка наличия down миграции. Проверка, что могут быть безопасно повторно применены CREATE TABLE **IF NOT EXISTS** ..., проверить не изменились ли миграции постфактум

| id         | name       | checksum   | version    | created_at | deleted_at |
| -----------| ---------- | ---------- | ---------- | ---------- | ---------- |
| v0.0.1-123 | ct_car     | 1231231231 | v0.0.1     | 2025-03-03 | 2025-03-03 |
| v0.0.1-123 | ct_car     | 4132123122 | v0.0.1     | 2025-03-03 |            |
| v0.0.1-321 | at_car     | 3242341231 | v0.0.1     | 2025-03-04 |            |
| v0.0.2-123 | dt_car     | 4532445622 | v0.0.2     | 2025-03-04 |            |


* K8s operator [откат]
* группировка миграций, теги (changeset) [откат]
* Не привязываться ко времени (проблема последовательности)
* Конфликты миграций
* Линтинг миграций
* Зависимости миграции A от миграции B
* Хранение миграций внутри/вне репозитория с проектом
* Обратная совместимость (хотя бы частичная) с иструментами миграций типа Goose, golang-migrate
* Разные среды выполнения (dev/prod)
* Поддержка работы с CI/CD
* Транзакционность (в случаях, где это возможно)
* Rollback миграций на версию (changeset)
* Хранение состояния (как в Atlas)
* GitOps подходы по хранению состояния в системе контроля версий


## Start
* Парсинг файлов миграций, к примеру goose.
* * Lexer для SQL (анализ golang-migrate)


master (current)
changeset v3.3.3 (может быть привязан к тегу релиза сервиса)

1 developer
- migration 1 (v3.3.3+1)
- migration 2 (v3.3.3+2)

2 developer
- migration 1 (v3.3.3+1)

---

dev 2 > master (v3.3.3 > v3.3.4)
dev 1 > master (v3.3.3 > v3.3.5)

## migraine.lock
> h1:checksum\
> // start change set\
> migration 1 h1:checksum\
> migration 2 h1:checksum\
> tag v0.0.1 h1:checksum\
> // end change set

## migraine.lock (new)
TODO: обсудить
> h1:checksum\
> // start change set\
> v0.0.1-123123:migration_1 h1:checksum\
> v0.0.1-123123:migration_2 h1:checksum\
> // end change set
> // start change set\
> v0.0.1-123321:migration_1 h1:checksum\
> // end change set


Developer 1
> h1:123\
> v0.0.1-123123:migration_1 h1:124\
> v0.0.1-123123:migration_2 h1:125\

Developer 2
> h1:123\
> v0.0.1-123321:migration_1 h1:126\

> h1:123\
> v0.0.1-123321:migration_1 h1:126\
> --- h1:123
> v0.0.1-123123:migration_1 h1:124\
> v0.0.1-123123:migration_2 h1:125\

migraine lint - выдасть оповещение в случае измения структуры таблиц
* info - добавились поля
* warn - удалились поля
* error - удалилась таблица



Схожие инструменты:
* Liquibase
* Flyway
* Sqitch
* Atlas


## Стек.
API: gRPC, gRPC-Gateway

### Migraine way
TODO: обсудить
* Будет ли использовать чистые файлы миграций, по аналогии с golang-migrate?
* Как будем решать проблему последовательности внутри change set?
  * prefix?
  * файл последовательности?
```markdown
migrations
├── v1.0.0
│   ├── create_table_world.down.sql
│   ├── create_table_world.up.sql
│   ├── create_table_people.down.sql
│   ├── create_table_people.up.sql
├── v1.0.1
│   ├── alter_table_people.down.sql
│   └── alter_table_people.up.sql
└── ...
```


```markdown
migrations
├── v1.0.0-123123
│   ├── create_table_world.down.sql
│   ├── create_table_world.up.sql
│   ├── create_table_people.down.sql
│   ├── create_table_people.up.sql
├── v1.0.0-123312
│   ├── alter_table_people.down.sql
│   └── alter_table_people.up.sql
└── ...
```

### Golang-migrate way
```markdown
migrations
├── 1481574547_create_table_world.down.sql
├── 1481574547_create_table_world.up.sql
├── 1481574548_create_table_people.down.sql
├── 1481574548_create_table_people.up.sql
├── 1481574549_alter_table_people.down.sql
├── 1481574549_alter_table_people.up.sql
└── ...
```

### Goose way
```markdown
migrations
├── 20170506082420_create_table_world.sql
├── 20170506082420_create_table_people.sql
├── 20170506082421_alter_table_people.sql
└── ...
```

@see: https://atlasgo.io/blog/2024/11/14/the-hard-truth-about-gitops-and-db-rollbacks#how-are-rollbacks-even-possible

lint rules: https://docs.sqlfluff.com/en/stable/reference/rules.html
