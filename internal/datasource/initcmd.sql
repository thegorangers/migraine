-- name: CreateMigraineRevisionsTable :exec
create table if not exists migraine_revisions (
    id serial primary key,
    tag varchar not null,
    name varchar not null,
    checksum varchar not null unique,
    version varchar not null,
    created_at timestamptz not null default now(),
    deleted_at timestamptz
);
