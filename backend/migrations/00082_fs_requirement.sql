-- +goose Up
-- A staff file can name the checklist line it is for: "<entityTypeId>:<recordId>:<field>", the same form as a student
-- upload's requirement (app.student_documents). The student card's Materials pop-up shows a consultant's file on its
-- line, beside what the student sent from the app; the student never sees staff files.
alter table app.fs_nodes add column if not exists requirement text;
create index if not exists fs_nodes_requirement on app.fs_nodes (bitrix_contact_id, requirement) where requirement is not null and deleted_at is null;

-- +goose Down
drop index if exists app.fs_nodes_requirement;
alter table app.fs_nodes drop column if exists requirement;
