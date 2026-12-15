-- +goose Up
-- Module 9 (training / academy): remove vestigial numeric level (1..6) column on app.courses.
-- Dynamic courses are identified by level_code and ordered by sort_order / next_course_id.

alter table app.courses
  drop column if exists level;

-- +goose Down

alter table app.courses
  add column if not exists level smallint check (level between 1 and 6);
