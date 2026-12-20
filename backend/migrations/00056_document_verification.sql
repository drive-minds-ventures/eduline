-- +goose Up
alter table app.student_documents add column if not exists verified_at timestamptz;
-- +goose Down
alter table app.student_documents drop column verified_at;
