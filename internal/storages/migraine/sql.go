package migraine

const (
	InitTableCreate = `
		create table if not exists migraine_log (
			id varchar(128) primary key,
			name varchar(128) not null,
			checksum varchar(256) not null unique,
			version varchar(64) not null,
			created_at timestamptz not null default now(),
			deleted_at timestamptz not null default now()
	);`
)
