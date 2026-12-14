-- +goose Up
-- The universities a student picks in the app (up to five, in their order of preference). They stay here until the
-- student's consultant looks at each one: an approved choice is written into one of the deal's five school slots in
-- Bitrix24 (crm/school_choices.go), a declined one stays here with the reason. Nothing the student does here reaches
-- Bitrix24 by itself.
create table app.student_school_choices (
  id             uuid primary key default gen_random_uuid(),
  student_id     uuid not null references app.students (account_id) on delete cascade,
  rank           int not null check (rank between 1 and 5),
  school_id      uuid not null references app.schools (id) on delete cascade,
  page_id        text references app.school_pages (id) on delete set null, -- the page the student chose from
  program_index  int,  -- the programme's place in the page's detail.programs; null = the university only
  program_name   text, -- the programme's name when it was chosen (what goes into the slot's major field)
  status         text not null default 'pending' check (status in ('pending', 'approved', 'declined')),
  decline_reason text,
  decided_by     uuid references app.accounts (id) on delete set null,
  decided_name   text,
  decided_at     timestamptz,
  bitrix_deal_id bigint, -- where an approved choice was written
  bitrix_slot    int check (bitrix_slot between 1 and 5),
  created_at     timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  constraint student_school_choices_rank unique (student_id, rank) deferrable initially deferred
);
-- One row per university page for a student: choosing a programme of a university already in the list changes
-- that row's programme.
create unique index student_school_choices_pick on app.student_school_choices (student_id, page_id) where page_id is not null;
create trigger student_school_choices_touch before update on app.student_school_choices
  for each row execute function app.touch_updated_at();

-- +goose Down
drop table app.student_school_choices;
