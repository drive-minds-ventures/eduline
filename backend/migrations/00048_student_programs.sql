-- +goose Up
-- Multi-program enrollment: a student may hold 'academy' concurrently with at most one active
-- study-abroad program ('language' or 'higher'). app.students.group_id and bitrix_deal_id stay
-- populated as the primary (study-abroad preferred) program for backward compatibility.
create table app.student_programs (
  student_id     uuid not null references app.students (account_id) on delete restrict,
  group_id       text not null references app.groups (id),
  bitrix_deal_id bigint,
  status         text not null default 'active' check (status in ('active', 'completed', 'withdrawn')),
  enrolled_at    timestamptz not null default now(),
  updated_at     timestamptz not null default now(),
  primary key (student_id, group_id)
);

create unique index student_programs_one_abroad_idx
  on app.student_programs (student_id)
  where group_id in ('language', 'higher') and status = 'active';

create index student_programs_deal_idx
  on app.student_programs (bitrix_deal_id)
  where bitrix_deal_id is not null;

create index student_programs_group_status_idx
  on app.student_programs (group_id, status);

create trigger student_programs_touch
  before update on app.student_programs
  for each row execute function app.touch_updated_at();

insert into app.student_programs (student_id, group_id, bitrix_deal_id, status)
select s.account_id,
       s.group_id,
       s.bitrix_deal_id,
       case when s.group_id = 'academy' and s.training_status = 'withdrawn' then 'withdrawn' else 'active' end
from app.students s
join app.accounts a on a.id = s.account_id and a.deleted_at is null
where s.group_id is not null
on conflict (student_id, group_id) do nothing;

insert into app.student_programs (student_id, group_id, bitrix_deal_id, status)
select s.account_id,
       'academy',
       null,
       case when s.training_status = 'withdrawn' then 'withdrawn' else 'active' end
from app.students s
join app.accounts a on a.id = s.account_id and a.deleted_at is null
where s.eligible_course_id is not null
   or exists (select 1 from app.enrollments e where e.student_id = s.account_id)
   or exists (select 1 from app.placement_assessments pa where pa.student_id = s.account_id)
   or exists (select 1 from app.student_progress sp where sp.student_id = s.account_id)
on conflict (student_id, group_id) do nothing;

-- +goose Down
drop table app.student_programs;
