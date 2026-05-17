# Early notes (historical)

These are author's pre-v0.1 brainstorming notes, kept for context.
Not authoritative documentation — see `docs/user_guide.md` for current
behavior.

---

# BrainStorming

## cli
* init - Создание конфига, флаги которые описаны выше. Создаём системную таблицу migraine IF NOT EXISTS
* Ориентир на config migraine.yaml
* create - Создание миграций --name, --change-set обязателен, если mode change-set, лишний если mope: plain. Ориентируется на тег или название ветки (стоит подумать), если тега не существовало.
* apply [tag] - Накат всех миграций или до конкретного change set. Храним состояние миграций в бд. При запуске пытаемся создать системную таблицу migraine IF NOT EXISTS.
* rollout undo [tag] - Откат всех миграций или до конкретного change set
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

## Source
AS IS: source: file
TO BE: source: file://migrations

## Problems
### UP
* Если создать файлы миграций не через `create`, то в `changelog.lock` они не попадут и не выполнятся, это может быть не очевидно
* command failed: ERROR: duplicate key value violates unique constraint \"migraine_revisions_checksum_key\" (SQLSTATE 23505)
* Если пользователь забудет обновить хэши файлов и запушит, то при применении миграций, хэши в changelog и в бд будут отличаться. Можно добавить рекомендацию на добавление pre-commit hook для обновления хэшей миграций

## Questions
* Нужно ли считать хэш down миграций и как-то реагировать на их изменения, в том числе, запрещать rollback?

## Ideas
* В `lint` добавить проверку хэшей из changelog на файлах миграций. Можно будет запускать в pipeline
* Добавить cmd `diff`, которую можно будет запустить в pipeline передав dsn и сравнить хэши в changelog и БД
* Transactional: Включена по умолчанию для up и down. Можно отключив указав
  * none - без транзакций
  * up - транзакция только для up запроса
  * down - транзакция только для down запроса

### create
* Добавить cmd `changeSet`, которая возьмет при помощи пакета semver вычислит последний тег в changelog и создаст новый

### calc
* Команда для рассчета хэшей по локальным файлам 

Может не хранить хэш файлов в changelog?
У нас хранится хэш в БД, мы можем рассчитать хэш файла на лету и сравнить с тем, что в БД
Основная проблема с хэшами в changelog, это их актулизация.
AS IS
* Создали файлы миграции, посчитали хэш для UP
* Записали информацию в changelog.yaml
* Написали имплементацию миграции
* Запустили (обновили хэш). Если этого не сделать, то хэши в changelog и БД будут отличаться, когда миграции будут запущены в пайплайне

TO BE
* Создали файл миграции
* Написали имплементацию миграции
* Записали информацию в changelog.yaml

### Bugs
Есть ~~баг~~ фича, который позволяет добавить миграцию в прошлый changeset.
К примеру, сейчас последний v0.0.5, но мы можем добавить миграцию к v0.0.4, и эта миграция будет применена
