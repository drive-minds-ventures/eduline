-- +goose Up
-- Two branches used version 47. A database that recorded the CRM file
-- migration there still needs the training schema. Preserve both sets of data.
-- +goose StatementBegin
do $$
begin
  if not exists (select 1 from information_schema.columns where table_schema='app'
    and table_name='student_contracts' and column_name='training_class_id') then
    alter table app.student_contracts add column training_class_id uuid references app.course_classes (id) on delete restrict;
    drop index app.student_contracts_live_idx;
    create unique index student_contracts_live_deal_idx on app.student_contracts (student_id)
      where voided_at is null and training_class_id is null;
    create unique index student_contracts_live_training_idx on app.student_contracts (student_id, training_class_id)
      where voided_at is null and training_class_id is not null;
  end if;
end $$;
-- +goose StatementEnd

-- Files staff upload to a record's file field from the dashboard (the tuition invoice, the flight ticket, the
-- admission letter). Kept here first, then sent to Bitrix24 with the record (crm/files.go). bitrix_file_id is the
-- id Bitrix24 gave the file, so we know which of its files is ours.
create table if not exists app.crm_files (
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
create index if not exists crm_files_record on app.crm_files (entity_type_id, item_id, field);

-- +goose Down
-- A version-47 installation may already own these files. Retain uploads on rollback.
select 1;
