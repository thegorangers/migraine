<!--
Paste the block below into the service's AGENTS.md (Codex, OpenCode, Cursor)
or CLAUDE.md (Claude Code). Keep it verbatim: it is copied identically into
every service so that one correction reaches all of them.

Source: https://github.com/thegorangers/migraine/blob/master/AGENTS.md
-->

## Migrations

This service's migrations are managed by migraine. Schema changes go through
it — never by editing an applied migration, and never by hand-editing
`migrations/changelog.yml`.

**The loop, in this order, every time:**

```bash
make migration_create MIGRATION_NAME=add_orders   # the .up.sql/.down.sql pair
# write the SQL
make migration_fmt                      # fills the hashes in changelog.yml
git add migrations && git commit
```

Both targets run the published migraine image, so they need docker and a
one-time `docker login ghcr.io` with a PAT carrying `read:packages`.

- **Do not name migration files or pick their directory.** `create` decides
  both: the counter continues across every version directory, and the
  destination comes from `migrations/VERSION`.
- **A new migration having no hash is normal.** `fmt` fills it before the
  commit. Do not write hashes by hand.
- **`make migration_fmt` is safe to run at any time** — it never refuses, and
  it is the fix for a red `lint`.
- **But if it prints `RECOMPUTED for finalised migrations`, stop and ask a
  human**, naming the migration: you changed a file that may already have
  been applied, so on environments where it ran in its old form the schema
  and the file no longer agree.
- **An empty `.down.sql` means "no rollback written", not "rollback ready".**
  Leave it empty rather than filling it with a placeholder comment: `apply`
  snapshots the file into the database, and a rollback would then "succeed"
  by running a comment — dropping the revision row while leaving the schema
  as it was.

Full rules: https://github.com/thegorangers/migraine/blob/master/AGENTS.md
