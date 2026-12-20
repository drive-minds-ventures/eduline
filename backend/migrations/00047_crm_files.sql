-- +goose Up
-- Files staff upload to a record's file field from the dashboard (the tuition invoice, the flight ticket, the
-- admission letter). Kept here first, then sent to Bitrix24 with the record (crm/files.go). bitrix_file_id is the
-- id Bitrix24 gave the file, so we know which of its files is ours.
create table app.crm_files (
    id             uuid primary key,
    entity_type_id integer not null,
    item_id        bigint not null,
    field          text not null,
    filename       text not null,
    content_type   text not null,
    size           bigint not null,
    object_key     text not null,
    uploaded_by    uuid,
    uploaded_at    timestamptz not null default now(),
    sent_at        timestamptz,
    bitrix_file_id bigint
);
create index crm_files_record on app.crm_files (entity_type_id, item_id, field);

-- +goose Down
drop table app.crm_files;
