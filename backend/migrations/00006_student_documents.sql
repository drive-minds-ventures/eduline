-- +goose Up
-- Files a student uploads for the documents their current Bitrix24 stage asks for (Module 4, "Бичиг баримт").
-- The checklist itself lives in Bitrix24 (yes/no fields on the student's smart-process item, ticked by staff);
-- this table only keeps what the student sent us. The bytes are in the S3 bucket under students/<account>/….
create table app.student_documents (
  id           uuid primary key default gen_random_uuid(),
  student_id   uuid not null references app.students (account_id) on delete cascade,
  -- "<entityTypeId>:<itemId>:<field code>", e.g. "1046:812:UF_CRM_11_1785670256": which checklist line it is for.
  requirement  text not null,
  label        text not null, -- the line's label when uploaded, so the file still makes sense if the list changes
  object_key   text not null unique,
  filename     text not null,
  content_type text not null default '',
  size_bytes   bigint,
  status       text not null default 'uploading' check (status in ('uploading', 'uploaded')),
  created_at   timestamptz not null default now(),
  uploaded_at  timestamptz,
  deleted_at   timestamptz
);
create index student_documents_student_idx on app.student_documents (student_id, requirement) where deleted_at is null;

-- +goose Down
drop table app.student_documents;
