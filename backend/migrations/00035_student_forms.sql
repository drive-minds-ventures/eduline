-- +goose Up
-- The student's step 3 form ("Мэдээлэл": personal info, education, sponsor, housing…), saved as they go so it
-- survives a restart and staff see it on the student's card. The questions are the app's (step3/definitions.ts):
--   answers  {key: "text" | ["chip", …]}, what the form restores
--   sections [{title, fields: [{key, label}]}], the questions as the student saw them, so the dashboard can show
--            the answers with their labels even after the app's questions change
--   done     the sections the student finished (0-based)
-- A row means the student has started step 3; submitted_at = sent to the consultant (step 3 done), and
-- visa_submitted_at = higher-ed's step 4 part (sponsor and visa documents) sent.
create table app.student_forms (
  student_id        uuid primary key references app.students (account_id) on delete cascade,
  answers           jsonb not null default '{}',
  sections          jsonb not null default '[]',
  done              smallint[] not null default '{}',
  submitted_at      timestamptz,
  visa_submitted_at timestamptz,
  created_at        timestamptz not null default now(),
  updated_at        timestamptz not null default now()
);

-- +goose Down
drop table app.student_forms;
