-- +goose Up
-- A student may apply to one university twice in an intake: another round, or another major (crm/twice.go). The code
-- checks that the second one says which (addUniApplication). Existing applications and answers stay as they are.
-- After going back to an older server, adding a university or a student by hand on Их сургуулийн жагсаалт fails there
-- (it names this index); everything else works.
create index if not exists uni_applications_student_idx on app.uni_applications (student_id, lower(school), intake) where deleted_at is null;
drop index if exists app.uni_applications_once;

-- +goose Down
-- Fails while a student has two applications to one university: take one off the list first.
create unique index uni_applications_once on app.uni_applications (student_id, lower(school), intake) where deleted_at is null;
drop index app.uni_applications_student_idx;
