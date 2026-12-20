# `migraine fmt`

Bring `migrations/changelog.yml` into agreement with the `.up.sql` / `.down.sql`
files on disk. Idempotent.

`create` deliberately writes a revision **without** a hash because the SQL file
is still empty. Run `migraine fmt` after editing the SQL and before committing:
production `apply` refuses to run a catalogue with missing or stale hashes and
never fills them itself.

## Usage

```bash
migraine fmt --dir migrations          # write mode — fills missing hashes, adopts new files
migraine fmt --dir migrations --check  # CI mode — report without writing; see exit codes below
migraine fmt --dir migrations --rehash # convert surviving legacy h1 hashes to h2
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `-d, --dir` | `migrations` | Directory containing migration files + `changelog.yml` |
| `--check` | `false` | Report what would change without writing; exit non-zero if out of sync |
| `--rehash` | `false` | Convert verified `h1` hashes to `h2` (ordinary `fmt` keeps valid `h1` entries) |

## Behavior

1. Reads `<dir>/changelog.yml` with the strict schema (`version` + `revisions`).
2. Walks `<dir>/**/*.up.sql` and `.down.sql` recursively and hashes them with
   **`h2`** — SHA-256 of the raw file bytes, recorded as `h2:<base64>`.
   Unlike `h1`, `h2` preserves whitespace inside string literals and UTF-8.
3. Reconciles the changelog:
   - **missing/empty hash** → computed with `h2` (`filled`);
   - **`.up.sql` with no changelog entry** → added in disk order (`added to changelog.yml`);
   - **stale hash on an existing revision** → recomputed with `h2` and listed
     separately as `RECOMPUTED for finalised migrations`;
   - **valid `h1` hash** → kept as-is unless `--rehash` is passed (`rehashed h1 to h2`);
   - **duplicate migration name** anywhere under `<dir>` → hard error (exit 1);
   - **changelog entry with no `.up.sql` on disk** → reported as `missing` and
     skipped in write mode (other entries are still formatted); in `--check`
     mode it fails with exit `12`.
4. `fmt` **never refuses to rewrite a changed migration** — deliberate repair
   during an incident must stay possible. Recomputing a finalised hash is
   reported loudly so you can check whether that migration already ran anywhere.
5. In `--check` mode nothing is written; the report prints what *would* change.

## Exit codes

Exit codes are chosen so CI can tell a routine formatting miss apart from a
command failure or a rewritten applied migration:

| Code | Meaning |
|---|---|
| `0` | `changelog.yml` agrees with the files on disk |
| `1` | The command itself failed: unreadable directory, invalid YAML, or duplicate migration names |
| `10` | `--check`: unknown hashes need filling or new files need adopting — run `migraine fmt` |
| `11` | `--check`: a finalised migration's hash would be recomputed — a human should confirm the edit |
| `12` | `--check`: a revision listed in `changelog.yml` has no `.up.sql` on disk |

When more than one condition applies, the highest-severity code wins (`12` > `11` > `10`).

## Caveat — YAML round-trip drops comments

`changelog.yml` is rewritten via the standard YAML encoder, which does
not preserve comments or non-canonical formatting. If your CI relies on
header comments in `changelog.yml`, hoist them into a sibling file
(e.g. `migrations/README.md`).

## CI integration

```yaml
# .gitlab-ci.yml
lint:
  script:
    - migraine fmt --check --dir migrations
    - migraine lint --strict --dir migrations
```

`fmt --check` catches contributors who commit new revisions with empty `hash:`
fields or edit an SQL file without re-running `migraine fmt`. Production
`apply` enforces the same agreement in read-only mode — it never populates
hashes for you.
