# `migraine fmt`

Backfill h1 hashes in `migrations/changelog.yml` from `.up.sql` /
`.down.sql` files on disk. Idempotent.

## Usage

```bash
migraine fmt --dir migrations          # write mode — fills empty/stale hashes
migraine fmt --dir migrations --check  # CI mode — exit 1 if changelog is out of sync
```

## Flags

| Flag | Default | Description |
|---|---|---|
| `-d, --dir` | `migrations` | Directory containing migration files + `changelog.yml` |
| `--check` | `false` | Exit 1 if hashes would change; do not write the file |

## Behavior

1. Reads `<dir>/changelog.yml`.
2. Walks `<dir>/**/*.up.sql` + `.down.sql` and computes h1 via
   `internal/utils.CalcH1` (whitespace-stripped sha256, base64).
3. For each revision in changelog, compares stored hash vs. fresh disk hash:
   - missing/empty/stale → marked "updated"
   - referenced revision has no `.up.sql` on disk → "missing"
4. **Missing on disk is a hard error in both modes** (write and `--check`).
   `migraine fmt` refuses to "format" past a changelog entry whose SQL file
   doesn't exist — that's a broken state worth surfacing, not papering over.
5. In write mode: rewrites `changelog.yml` if any revisions changed.
   Otherwise prints `Changelog unchanged.`
6. In `--check` mode: never writes; exits 1 if any updates would be needed.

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

`fmt --check` catches contributors who add new revisions to `changelog.yml`
with empty `hash:` fields (the typical case for fresh entries). The check
fails until the contributor either runs `migraine fmt` locally or lets the
first `migraine apply` populate the hashes.
