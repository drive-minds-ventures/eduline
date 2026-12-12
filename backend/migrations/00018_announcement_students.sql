-- +goose Up
-- An announcement can go to students picked by name (dashboard → Mobile app → Notifications → Students), not only to
-- whole groups. Empty student_ids with empty group_ids still means every student.
alter table app.announcements add column student_ids uuid[] not null default '{}';

-- +goose Down
alter table app.announcements drop column student_ids;
