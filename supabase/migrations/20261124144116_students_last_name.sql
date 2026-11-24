-- Last name (Овог) from sign-up; sent to the Bitrix24 contact as LAST_NAME.
alter table public.students add column last_name text not null default '';
