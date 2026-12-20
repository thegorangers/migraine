-- name: CreateUUIDExtension :exec
create extension if not exists "uuid-ossp";

-- name: CreateMigraineRevisionsTable :exec
create table if not exists migraine_revisions (
    id uuid not null default uuid_generate_v4() primary key,
    tag varchar not null,
    name varchar not null,
    checksum varchar not null,
    down_sql text,
    created_at timestamptz not null default now(),
    deleted_at timestamptz
);

-- name: AddDownSqlColumn :exec
ALTER TABLE migraine_revisions ADD COLUMN IF NOT EXISTS down_sql TEXT;

-- name: CreateMigraineRepairOperationsTable :exec
create table if not exists migraine_repair_operations (
    id uuid not null default uuid_generate_v4() primary key,
    direction varchar not null check (direction in ('up', 'down')),
    tag varchar not null,
    name varchar not null,
    checksum varchar not null,
    down_sql text,
    created_at timestamptz not null default now()
);

-- name: ListRepairOperations :many
select id, direction, tag, name, checksum, down_sql, created_at
from migraine_repair_operations
order by created_at;

-- name: InsertRepairOperation :exec
insert into migraine_repair_operations (id, direction, tag, name, checksum, down_sql)
values (@id, @direction, @tag, @name, @checksum, @down_sql);

-- name: DeleteRepairOperation :exec
delete from migraine_repair_operations
where id = @id;

-- name: GetRepairOperation :one
select id, direction, tag, name, checksum, down_sql, created_at
from migraine_repair_operations
where id = @id;

-- name: DeleteRepairOperationReturning :one
-- Deleting inside the resolution transaction takes the row lock up front and
-- still restores the marker if any later bookkeeping statement fails.
delete from migraine_repair_operations
where id = @id
returning id, direction, tag, name, checksum, down_sql, created_at;

-- name: HasActiveRevisionForRepair :one
-- A crashed non-transactional apply may already have committed the revision
-- before failing to delete the repair marker. Treat an active revision with
-- the same name (and checksum when recorded) as already booked.
select exists(
    select 1
    from migraine_revisions
    where deleted_at is null
      and name = @name
      and (@checksum::varchar = '' or checksum = @checksum)
);

-- name: CreateUniqueIndexMigraineRevisionsChecksum :exec
CREATE UNIQUE INDEX IF NOT EXISTS migraine_revisions_checksum_active_uidx
    ON migraine_revisions (checksum)
    WHERE deleted_at IS NULL;

-- name: GetMigraineRevisions :many
select id, tag, name, checksum, down_sql, created_at, deleted_at
from migraine_revisions
where deleted_at is null
order by created_at;

-- name: InsertRevision :exec
insert into migraine_revisions (tag, name, checksum, down_sql)
values (@tag, @name, @checksum, @down_sql);

-- name: CheckDuplicateMigration :one
select id
from migraine_revisions
where checksum = @checksum;

-- name: DeleteChangeSet :exec
update migraine_revisions
set deleted_at = now()
where tag = @tag;

-- name: DeleteRevision :exec
update migraine_revisions
set deleted_at = now()
where tag = @tag and name = @name and deleted_at is null;

-- name: GetRevisionsNewerThanTag :many
-- If tag doesn't exist in DB, MAX returns NULL → created_at > NULL = FALSE → empty result → no rollback
SELECT mr.id, mr.tag, mr.name, mr.checksum, mr.down_sql, mr.created_at, mr.deleted_at
FROM migraine_revisions mr
WHERE mr.deleted_at IS NULL
  AND mr.created_at > (
    SELECT MAX(sub.created_at)
    FROM migraine_revisions sub
    WHERE sub.tag = @tag AND sub.deleted_at IS NULL
  )
ORDER BY mr.created_at DESC;

-- name: GetDownSQL :one
SELECT down_sql
FROM migraine_revisions
WHERE name = @name AND deleted_at IS NULL;

-- name: SoftDeleteRevisionByName :exec
UPDATE migraine_revisions
SET deleted_at = now()
WHERE name = @name AND deleted_at IS NULL;

-- name: RestoreSoftDeletedRevisionByName :execrows
-- Reactivates the most recent soft-deleted row when a committed non-transactional
-- DOWN was manually undone and confirmed not-completed via repair resolve.
UPDATE migraine_revisions
SET deleted_at = NULL
WHERE id = (
    SELECT mr.id
    FROM migraine_revisions mr
    WHERE mr.name = @name AND mr.deleted_at IS NOT NULL
    ORDER BY mr.created_at DESC, mr.id DESC
    LIMIT 1
);

-- name: BaselineUntaggedRevisions :execrows
UPDATE migraine_revisions
SET tag = @tag
WHERE tag = '' AND deleted_at IS NULL;

-- name: ListActiveTags :many
-- Distinct deploy tags present in the revisions table. Used to tell "roll back
-- to a tag that was never applied here" from "nothing is newer than it": both
-- yield an empty rollback set, but only one of them is a mistake.
SELECT DISTINCT tag
FROM migraine_revisions
WHERE deleted_at IS NULL AND tag <> ''
ORDER BY tag;
