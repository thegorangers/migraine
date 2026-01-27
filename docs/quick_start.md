# Quick Start

### Generate clients and models
```shell
task generate
```

### Configure [migraine.yaml](../migraine.yaml)
```shell
dsn: postgres://postgres:postgres@localhost:5432/service_db?sslmode=disable
mode: change-set # or plain
source: file
strategy: migraine
dir: migrations # directory with migration files
linters:
    layout.spacing: # LT01 - Inappropriate spacing
        align_types: false         # Allow multi-space alignment of column types (CREATE TABLE, ALTER TABLE ADD COLUMN)
        align_default: false       # Allow multi-space alignment of DEFAULT clauses
        align_nullabilities: false # Allow multi-space alignment of NOT NULL/NULL keywords
    layout.indent: # LT02
        indent_unit: space
        tab_space_size: 4
    layout.operators: # LT03
        line_position: leading # leading (default)|trailing
    layout.commas: # LT04
        line_position: trailing # trailing (default)|leading
    layout.long_lines: # LT05
        max_line_length: 80 # (default)
        ignore_comment_clauses: false # Should comment clauses (e.g. column comments) be ignored when linting line lengths? Must be one of true|false
        ignore_comment_lines: false # Should lines that contain only whitespace and comments be ignored when linting line lengths? Must be one of true|false
    layout.functions: # LT06
    layout.cte_bracket: # LT07
    layout.cte_newline: # LT08
    layout.select_targets: # LT09
        wildcard_policy: single # single (default)|multiple
    layout.select_modifiers: # LT10
    layout.set_operators: # LT11
    layout.end_of_file: # LT12
    layout.start_of_file: # LT13
    layout.keyword_newline: # LT14
    layout.newlines: # LT15

logger:
    handler: json
    level: -4 # see log/slog.Level
```

### Start infrastructure
```shell
task docker-up
```

### Run version command
> See your migraine version
```shell
task run -- version
```

### Run init command
```shell
task run -- init
```

### Run lint command
> This is a note containing important information.
```shell
task run -- lint -d migrations
```

### Run create command
> Create new migration file
```shell
task run -- create -d migrations -n filename
```

### Run lint command
```shell
task run -- lint -d migrations
```

### Run apply command
> Apply migrations
```shell
task run -- apply -d migrations
```

### Run rollout undo command
> Rollback migrations
```shell
task run -- rollout undo -d migrations
```


```yaml
  revisions:
    - tag: v0.0.1
      migrations:
        - type: sql
          name: create_users_table
          # transactional не указан - используется default (both)

        - type: sql
          name: create_large_table
          transactional: none  # Без транзакций (для больших DDL и CONCURRENTLY операций)

        - type: sql
          name: add_index
          transactional: up    # Только UP в транзакции

        - type: sql
          name: migrate_data
          transactional: down  # Только DOWN в транзакции
```
