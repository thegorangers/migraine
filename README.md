# migraine
The best medicine for migraine with migrations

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


Start
* Парсинг файлов миграций, к примеру goose.
* * Lexer для SQL (анализ golang-migrate)
  * 
 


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

<filename>.lock
---
h1:checksum
migration 1 h1:checksum
migration 2 h1:checksum
tag v0.0.1 h1:checksum


migraine lint - выдасть оповещение в случае измения структуры таблиц
* info - добавились поля
* warn - удалились поля
* error - удалилась таблица



Схожие инструменты:
* Liquibase
* Flyway
* Sqitch
