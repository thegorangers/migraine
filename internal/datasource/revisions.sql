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

-- name: GetLastMigraineRevision :one
select id, tag, name, checksum, version, created_at, deleted_at
from migraine_revisions
where deleted_at is null
order by created_at desc limit 1;

-- name: GetMigraineRevisions :many
select id, tag, name, checksum, version, created_at, migraine_revisions.deleted_at
from migraine_revisions
where deleted_at is null
order by created_at;

-- name: InsertRevision :exec
insert into migraine_revisions (tag, name, checksum, version)
values(@tag, @name, @checksum, '');

-- name: CheckDuplicateMigration :one
select id from migraine_revisions where checksum = @checksum;
