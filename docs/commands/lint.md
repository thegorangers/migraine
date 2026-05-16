# `migraine lint`

Check migration files for style and policy violations.

## Usage

```bash
migraine lint --dir migrations
migraine lint --dir migrations --strict
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `-d, --dir` | `migrations` | Directory containing migration files |
| `--strict` | `false` | Force-enable all policy linters (PG01/PG02/PG03) regardless of config |

## Rule categories

migraine lint has two rule families with different opt-in semantics:

### Layout rules (`layout.*` — LT01-LT15)

SQLFluff-style style/whitespace rules. Disabled by default; opt in via the
`linters:` config:

```yaml
linters:
  layout.spacing: {}
  layout.indent: {}
  layout.long_lines: { max: 120 }
```

### Policy rules (`policy.*` — PG01-PG03)

Workspace-policy rules enforcing semantic invariants. Same opt-in semantics
as layout rules, BUT can be force-enabled wholesale via `--strict`.

See [Migration policy](../policy.md) for rationale.

| Rule | Code | Forbids |
|---|---|---|
| `policy.no_dml` | PG01 | `INSERT` / `UPDATE` / `DELETE` / `MERGE` / `COPY ... FROM` |
| `policy.no_triggers` | PG02 | `CREATE TRIGGER`, `CREATE CONSTRAINT TRIGGER` |
| `policy.no_stored_routines` | PG03 | `CREATE FUNCTION`, `CREATE PROCEDURE` |

`policy.*` rules complement each other — see policy.md for why all three
together are needed (CREATE FUNCTION body opaqueness, etc.).

## Examples

CI lint with strict policy enforcement:

```yaml
# .gitlab-ci.yml
lint:
  script:
    - migraine lint --dir migrations --strict
```

Per-rule fine-grained config:

```yaml
# migraine.yaml (or .migrainerc.yaml)
linters:
  policy.no_dml: {}
  policy.no_triggers: {}
  # policy.no_stored_routines intentionally omitted in this example —
  # this project allows stored functions but forbids triggers + DML.
```
