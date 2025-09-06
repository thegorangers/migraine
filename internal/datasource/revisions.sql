-- name: CreateUUIDExtension :exec
create extension if not exists "uuid-ossp";

-- name: CreateMigraineRevisionsTable :exec
create table if not exists migraine_revisions (
    id uuid not null default uuid_generate_v4() primary key,
    tag varchar not null,
    name varchar not null,
    checksum varchar unique not null,
    created_at timestamptz not null default now(),
    deleted_at timestamptz
);

-- name: GetMigraineRevisions :many
select id, tag, name, checksum, created_at, migraine_revisions.deleted_at
from migraine_revisions
where deleted_at is null
order by created_at;

-- name: InsertRevision :exec
insert into migraine_revisions (tag, name, checksum)
values(@tag, @name, @checksum);

-- name: CheckDuplicateMigration :one
select id from migraine_revisions where checksum = @checksum;

-- name: DeleteChangeSet :exec
update migraine_revisions set deleted_at = now() where tag = @tag;
