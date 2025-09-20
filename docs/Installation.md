# Install
```shell
go install github.com/thegorangers/migraine@latest
```

# Build from source

Prerequisites to build Migraine from source:
- Go 1.24.0 or later
- Docker 28.4.0 or later

### Install [Task](https://github.com/go-task/task)
```shell
go install github.com/go-task/task/v3/cmd/task@latest
```

### Install [sqlc: A SQL Compiler](https://github.com/sqlc-dev/sqlc)
```shell
go install github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0
```

### Install [golangci-lint](https://github.com/golangci/golangci-lint)
```shell
go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.4.0
```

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
migrations: migrations # directory with migration files
linters:
#    layout.spacing: # LT01 # TODO refactoring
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

### Run init command
```shell
task run -- init
```
