# Writing migrations with migraine

Instructions for coding agents — Claude Code, Codex, OpenCode, Cursor, and
anyone else editing migrations in this repository or in a service that uses
migraine. `docs/agents.md` explains why these rules are shaped the way they
are; this file is what to do.

## The loop

```
migraine create -n add_orders   →   write the SQL   →   migraine fmt   →   commit
```

All four steps, in that order, every time. Skipping `fmt` is the single most
common way to leave a repository in a state CI rejects.

`create` deliberately writes the revision **without a hash**: the SQL file it
just made is empty, so any hash computed there would be stale the moment you
write the migration. `fmt` fills it in afterwards. A missing hash on a brand
new migration is normal — do not "fix" it by hand.

## What `create` decides for you

Do not name migration files yourself, and do not choose their directory.

- The name is `NNNN_<name>`, where `NNNN` is one past the highest counter
  anywhere in the catalogue — across every version directory, not just the
  destination. That is what stops two directories from both holding a
  `0001_`.
- The destination is the directory named by `migrations/VERSION`, or the root
  when there is no such file.
- The width of `NNNN` follows the widest counter already in use. Migrations
  are applied in name order, so a narrower name would sort wrong.

If a service's Makefile has the targets, prefer them — they pin the migraine
version the rest of the fleet runs:

```bash
make migration_create MIGRATION_NAME=add_orders
# write the SQL
make migration_fmt
```

## Rules

1. **`migraine fmt` is a normal action**, including as the fix for a red
   `lint`. It never refuses and needs no flags.

2. **If `fmt` prints `RECOMPUTED for finalised migrations`, stop and tell a
   human**, naming the migration. You changed a file that may already have
   been applied; on any environment where it ran in its old form, the schema
   and the file no longer agree.

   This is an escalation requirement, not a prohibition. Deliberate
   replacement has to stay possible — without it an incident cannot be driven
   back to a good state. What must not happen is doing it unnoticed.

3. **Never edit the file of an applied migration.** Schema needs changing?
   Write a new migration.

4. **Never edit hashes in `changelog.yml` by hand.** That is what `fmt` is
   for.

5. **An empty `.down.sql` means "no rollback written", not "rollback ready".**
   `create` leaves it empty on purpose. A placeholder like `-- SQL goes here`
   is worse than emptiness: `apply` snapshots the file into the database, and
   a later rollback then "succeeds" by executing a comment — it deletes the
   revision row while leaving the schema untouched.

6. **Do not run `fmt --rehash` across services.** It is a migration between
   hash algorithms with two preconditions that are not met yet; see
   `docs/agents.md`.

## Commands

|  | what it does | can it refuse |
|---|---|---|
| `migraine create` | writes the file pair and a revision entry | only on a missing name |
| `migraine fmt` | makes `changelog.yml` agree with the disk | **never** |
| `migraine lint` | reports that they disagree | yes, and only that |

`migraine fmt --check` writes nothing and reports. Its exit codes start at 10
because `1` already means the command itself failed:

| code | state |
|---|---|
| 0 | everything agrees |
| 10 | unfilled hashes or files with no entry — ordinary, fix with `fmt` |
| 11 | a finalised migration's hash was recomputed — needs a human |
| 12 | `changelog.yml` has an entry whose file is gone |
| 1 | the command itself failed |

## When something is already wrong

- **`lint` is red on hashes** → run `fmt`, read its report, and apply rule 2.
- **`lint` reports a duplicate name** → two migrations share a basename.
  Renaming an applied migration is not a fix; ask a human.
- **A file exists with no entry** (`added to changelog.yml`) → `fmt` adopts
  it. Check it was not meant to be deleted.
- **An entry exists with no file** (exit 12) → someone deleted a migration
  file. Do not paper over it with `fmt`; find out why.
