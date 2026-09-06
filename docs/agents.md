# Migrations: the reasoning behind the rules

`AGENTS.md` in the repository root says what to do. This file says why, and
holds the reference material that does not belong in a file agents read on
every task.

## What is protected, and from what

Every revision in `changelog.yml` stores the hashes of its `.up.sql` and
`.down.sql`. A non-empty hash means "this migration is finalised".

The protection is designed **against mistakes, not against intent**.
Deliberately replacing a migration has to remain possible: without it, a
system cannot be driven back to a wanted state during an incident. So no
migraine command refuses to do what it was told.

One state is always an error:

> the migration file changed and the hash in `changelog.yml` was not
> recomputed.

It is wrong by construction — a deliberate replacement comes with a
recomputation. `migraine lint` is what catches it.

**What this protection does not give you.** It is weaker than `go.sum`. There
a notary (`sum.golang.org`) is external and ownership is split: the artifact
belongs to someone else's immutable upstream. Here the file and its hash sit
in one commit by one author — that is a self-signature. It catches
forgetfulness, not substitution, and that is the intent.

## Naming and placement

`migraine create` decides both, and neither is a matter of taste.

**The counter spans the whole catalogue.** It is one past the highest already
present, counted across every version directory rather than within the
destination. Numbering restarted per directory is how a catalogue ends up
with two files named `0001_` — a duplicate that `lint` reports and `apply`
cannot order. The fleet reached that state before this rule existed: in
`catalog`, `v0.0.2/0001_replace_outbox_with_canonical` sits beside
`v0.0.1/0001_create_items`, and migrations sort by basename with no regard
for the directory. Its correct order survives only because the committed
`changelog.yml` happens to list them correctly.

**A prefix longer than six digits is not a counter.** `oms` keeps
`20260816230419_add_stage_deadlines` beside its four-digit names. Taking the
maximum over everything would answer `20260816230420` and move the service
permanently onto timestamp numbering — the scheme this convention exists to
leave.

**The width follows the widest counter in use.** `apply` orders migrations by
name, so `0007` written beside `000010` would run first. `product` uses
six-digit counters; a new migration there gets six digits.

**The destination comes from `migrations/VERSION`**, trimmed, or the root when
there is no such file. `--folder` overrides it.

**Two merge requests can pick the same number.** Both count the maximum
independently, and neither sees the other. This is accepted, not overlooked:
`apply` follows the order in `changelog.yml`, not the file names, so two
`0007_*` are merely neighbours. No basename collision arises, because the
names after the prefix differ.

## How the binary gets to you

The repository is private on github.com, and `GOPRIVATE` across the fleet
covers gitlab hosts only, so `go install` cannot reach it at all. Services
run the published image instead:

```bash
docker run --rm --user $(id -u):$(id -g) -v "$PWD:/w:z" -w /w \
    ghcr.io/thegorangers/migraine:1.2.0-alpine create -d migrations -n add_orders
```

`--user` matters on Linux, where the bind mount keeps host ownership and the
files would otherwise be created as root. On Docker Desktop ownership is
mapped anyway and `--user` with a uid ≥ 500 is a known source of write
failures. `:z` relabels the mount for SELinux (Fedora, RHEL).

The image is private exactly as the repository is, so it needs a one-time
`docker login ghcr.io` with a PAT carrying `read:packages`. Making the
repository public would remove the requirement rather than move it.

Service Makefiles wrap this as `make migration_create MIGRATION_NAME=…` and
`make migration_fmt`, which also pins the version the fleet runs.

## `migraine fmt`

Fills unknown hashes, adds entries for files missing from `changelog.yml`,
and recomputes ones that drifted. The report is split by meaning:

```
  filled — 1:                                normal, filled for the first time
  added to changelog.yml — 1:                a file with no entry was adopted
  RECOMPUTED for finalised migrations — 1:   ← this one needs a human
```

Flags:

- `--check` — write nothing, report only (for CI);
- `--rehash` — convert old `h1:` hashes to `h2:` (see below).

`fmt` fills **every** empty hash in the catalogue, not only the migration you
just created. In a service that has never been backfilled, a routine
create → fmt cycle therefore also backfills everything else. Nothing is
corrupted — `fmt` appends and does not reorder — but the diff turns up in a
merge request about something else. Backfill deliberately, in its own commit.

Exit codes for `--check` start at 10 on purpose: `1` already means the
command itself fell over (no directory, unparseable YAML), and the two must
not be confused.

| code | state |
|---|---|
| 0 | everything agrees |
| 10 | unfilled hashes or unaccounted files — ordinary, fixed by `fmt` |
| 11 | a finalised migration's hash was recomputed — needs a human |
| 12 | `changelog.yml` holds an entry whose file is not on disk |
| 1 | the command itself failed |

## `migraine lint`

The integrity check **always** runs, with no database and no config file, so
it behaves identically locally, in CI, and in the operator's pod. It checks:

1. a known hash matches the file's contents — **this is the barrier**;
2. every entry has an `.up.sql` on disk;
3. every `.up.sql` has an entry in `changelog.yml`;
4. hashes are known (for `down`, when the file exists);
5. migration names are unique across the catalogue, version directories
   included.

Entry order and a catalogue-wide checksum are **not** checked.

Severities are settable: `--missing-hash` and `--hash-mismatch` each take
`error`, `warn`, or `ignore`. They contain dots as config keys, so they
cannot be set through shell environment variables — pass the flags.

## Hashes `h1` and `h2`

`h2` is a sha256 of the file's raw bytes. `h1` is the old algorithm, which
stripped every whitespace byte; it collided `'read only'` with `'readonly'`
and mangled UTF-8, because it tested for whitespace byte by byte.

The transition runs without a flag day:

- new hashes are written as `h2:`;
- existing `h1:` hashes keep being verified by the old algorithm and stay
  valid;
- **`h1` and `h2` of one file are not a mismatch** — they are two
  representations of the same content;
- conversion is `migraine fmt --rehash`, in its own commit.

`lint` warns about each remaining `h1` side until the conversion is done.

⚠️ **Do not run `fmt --rehash` across the fleet until both conditions hold:**
phase 1 of `apply` has stopped writing `changelog.yml`, and every service runs
an updated migraine image. Otherwise an old binary meets an `h2`, fails to
understand it, decides the revision changed, and rewrites it back to `h1` —
on every run.

The first condition is met: `apply` verifies the directory and writes nothing.
What remains is the image — an older migraine deployed anywhere still rewrites
`h2` back to `h1`, so the conversion waits on the rollout, not on this tool.

## Snippet for a service's `AGENTS.md` / `CLAUDE.md`

Ready to paste: `docs/snippets/service-agents.md`.
