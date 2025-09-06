-- name: GetGooseRevisions :many
select id, version_id, is_applied from goose_db_version where version_id > 0 order by tstamp;
