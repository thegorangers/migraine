alter table mig1_table add column if not exists mig_2_column int8 not null default 0;
alter table mig1_table add column if not exists mig_3_column text not null default '';
