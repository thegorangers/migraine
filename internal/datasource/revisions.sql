-- name: CreateUUIDExtension :exec
create extension if not exists "uuid-ossp";

-- name: CreateMigraineRevisionsTable :exec
create table if not exists migraine_revisions (
    id uuid not null default uuid_generate_v4() primary key,
    tag varchar not null,
    name varchar not null,
    checksum varchar not null,
    created_at timestamptz not null default now(),
    deleted_at timestamptz
);

-- name: CreateUniqueIndexMigraineRevisionsChecksum :exec
CREATE UNIQUE INDEX IF NOT EXISTS migraine_revisions_checksum_active_uidx
    ON migraine_revisions (checksum)
    WHERE deleted_at IS NULL;

-- name: GetMigraineRevisions :many
select id, tag, name, checksum, created_at, deleted_at
from migraine_revisions
where deleted_at is null
order by created_at;

-- name: InsertRevision :exec
insert into migraine_revisions (tag, name, checksum)
values (@tag, @name, @checksum);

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
