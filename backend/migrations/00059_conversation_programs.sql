-- +goose Up
-- A student in two programs (academy and a study-abroad one) has a separate chat per program, each with that
-- program's consultant. program is the student's group ('academy', 'language', 'higher'), or '' when they had
-- none. An insert that leaves it out (older code, tests) gets the student's main program.
alter table app.conversations add column program text;

update app.conversations c set program = coalesce(s.group_id, '')
from app.students s where s.account_id = c.student_id;
update app.conversations set program = '' where program is null;

alter table app.conversations alter column program set not null;

-- +goose StatementBegin
create function app.conversation_program() returns trigger language plpgsql as $$
begin
  if new.program is null then
    new.program := coalesce((select group_id from app.students where account_id = new.student_id), '');
  end if;
  return new;
end
$$;
-- +goose StatementEnd

create trigger conversations_program
  before insert on app.conversations
  for each row execute function app.conversation_program();

alter table app.conversations drop constraint conversations_student_id_key;
alter table app.conversations add constraint conversations_student_program_key unique (student_id, program);

-- +goose Down
-- Back to one conversation per student: each student's other conversations are folded into their oldest one.
with keep as (
  select distinct on (student_id) student_id, id from app.conversations order by student_id, created_at, id
)
update app.messages m set conversation_id = k.id
from app.conversations c join keep k on k.student_id = c.student_id
where m.conversation_id = c.id and c.id <> k.id;

delete from app.conversations c
using app.conversations k
where k.student_id = c.student_id and (k.created_at, k.id) < (c.created_at, c.id);

alter table app.conversations drop constraint conversations_student_program_key;
alter table app.conversations add constraint conversations_student_id_key unique (student_id);
drop trigger conversations_program on app.conversations;
drop function app.conversation_program();
alter table app.conversations drop column program;
