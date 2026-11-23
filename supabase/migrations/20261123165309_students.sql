-- Student profile + its link to Bitrix24 (contract: frontend/docs/BITRIX24_FIELDS.md).
-- One row per auth user. Written only by the bitrix-link edge function (secret key, bypasses RLS);
-- the app may read its own row and nothing else.

create table public.students (
  id uuid primary key references auth.users (id) on delete cascade,
  email text,
  first_name text not null default '',
  phone text check (phone is null or phone ~ '^\+[0-9]{8,15}$'),
  "group" text not null check ("group" in ('academy', 'language', 'higher')),
  apply_from text not null default 'mn' check (apply_from in ('mn', 'kr')),
  degree text not null default 'ba' check (degree in ('ba', 'ma', 'phd')),
  -- Step 1 (registration) is done once the group is chosen.
  journey_step smallint not null default 2 check (journey_step between 1 and 10),

  bitrix_contact_id bigint unique,
  bitrix_deal_id bigint,
  bitrix_status text not null default 'pending'
    check (bitrix_status in ('pending', 'matched', 'created', 'skipped', 'error')),
  bitrix_error text,
  bitrix_linked_at timestamptz,

  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now()
);

comment on table public.students is 'Eduline student app profile; bitrix_* link the account to a Bitrix24 contact and deal.';
comment on column public.students.bitrix_status is 'pending · matched (existing contact) · created (new contact) · skipped (no webhook configured) · error';

create index students_phone_idx on public.students (phone);

-- updated_at
create function public.students_touch_updated_at()
returns trigger
language plpgsql
set search_path = ''
as $$
begin
  new.updated_at := now();
  return new;
end;
$$;

revoke execute on function public.students_touch_updated_at() from public, anon, authenticated;

create trigger students_touch_updated_at
before update on public.students
for each row execute function public.students_touch_updated_at();

-- Access: RLS on; a signed-in student reads only their own row. No insert/update/delete from the app.
alter table public.students enable row level security;

create policy "Students read their own row"
on public.students for select
to authenticated
using ((select auth.uid()) = id);

-- New tables are not exposed to the Data API automatically: grant read to signed-in users only.
revoke all on public.students from anon, authenticated;
grant select on public.students to authenticated;
grant all on public.students to service_role;
