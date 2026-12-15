-- +goose Up
-- Module 9 (training / academy): versioned immutable curriculum snapshots per class instance.
-- Editing a course's curriculum bumps courses.curriculum_version and inserts new immutable steps;
-- existing classes retain their original curriculum_version so ongoing/past cohorts never mutate.

/* ───────────── Versioned curriculum on courses, steps, and classes ───────────── */

alter table app.courses
  add column curriculum_version int not null default 1 check (curriculum_version > 0);

alter table app.curriculum_steps
  add column curriculum_version int not null default 1 check (curriculum_version > 0);

alter table app.curriculum_steps
  drop constraint curriculum_steps_course_id_step_order_key,
  add constraint curriculum_steps_course_version_order_key
    unique (course_id, curriculum_version, step_order);

alter table app.course_classes
  add column curriculum_version int not null default 1 check (curriculum_version > 0);

/* ───────────── Per-enrollment chapter progress pointer ───────────── */

alter table app.enrollments
  add column last_completed_step_id uuid references app.curriculum_steps (id) on delete restrict;

-- Backfill only the single authoritative enrollment per (student_id, course_id)
-- so historical failed/completed cohorts are never overwritten by another cohort's progress.
with ranked as (
  select distinct on (e.student_id, cc.course_id)
         e.class_id, e.student_id, sp.last_completed_step_id
  from app.enrollments e
  join app.course_classes cc on cc.id = e.class_id and cc.deleted_at is null
  join app.student_progress sp on sp.student_id = e.student_id and sp.course_id = cc.course_id
  where sp.last_completed_step_id is not null
    and e.status in ('active', 'paused', 'completed', 'failed')
    and e.last_completed_step_id is null
  order by e.student_id, cc.course_id,
           case e.status when 'active' then 0 when 'paused' then 1 when 'completed' then 2 else 3 end,
           e.updated_at desc, e.created_at desc
)
update app.enrollments e
set last_completed_step_id = r.last_completed_step_id
from ranked r
where e.class_id = r.class_id and e.student_id = r.student_id;

-- +goose Down

update app.student_progress
set last_completed_step_id = null
where last_completed_step_id in (
  select id from app.curriculum_steps where curriculum_version > 1
);

alter table app.enrollments
  drop column if exists last_completed_step_id;

alter table app.course_classes
  drop column if exists curriculum_version;

delete from app.curriculum_steps where curriculum_version > 1;

alter table app.curriculum_steps
  drop constraint if exists curriculum_steps_course_version_order_key,
  add constraint curriculum_steps_course_id_step_order_key
    unique (course_id, step_order);

alter table app.curriculum_steps
  drop column if exists curriculum_version;

alter table app.courses
  drop column if exists curriculum_version;
