-- +goose Up
-- What each university asks a student for, from the team's "Материал бүрдүүлэлт" workbooks (one for bachelor's, one
-- for master's): three lists per university and programme, the documents gathered in Mongolia (MN), the extra ones
-- for special family cases (MN+) and what the student brings in Korea (KR, with its "extra" and "after the result"
-- parts). The data ships with the API (crm/data/requirements.json) and `eduline import-requirements` writes it here;
-- re-importing replaces a university's lists and keeps every student's progress.

-- Other names a school goes by (Bitrix24 list values, the workbooks' short tab names, Korean), lower case and
-- squeezed (see normSchool in crm/requirements.go), so a student's university can be found from its Bitrix24 name.
alter table app.schools add column match_names text[] not null default '{}';

create table app.school_requirement_sets (
  school_id   uuid not null references app.schools (id) on delete cascade,
  degree      text not null check (degree in ('ba', 'ma')),
  source      text not null,  -- workbook and tab names it came from
  imported_at timestamptz not null default now(),
  primary key (school_id, degree)
);

create table app.school_requirements (
  school_id   uuid not null,
  degree      text not null,
  code        text not null,  -- stable within one list: section, then the title in short (students' progress keys on it)
  position    int not null,
  section     text not null check (section in ('mn', 'mn_plus', 'kr', 'kr_extra', 'kr_after_interview', 'kr_after_admission')),
  kind        text not null check (kind in ('document', 'note')),
  number      text not null default '',  -- the № as the sheet writes it (several rows can share one)
  title       text not null,
  conditional boolean not null default false,  -- "… тохиолдолд": only for some students
  lines       jsonb not null default '[]',  -- [{form, how, where}]: original/copy/file, what to do, where to get it
  parts       jsonb not null default '[]',  -- [{code, title, lines}]: the papers inside a bundle (the apostille …)
  primary key (school_id, degree, code),
  foreign key (school_id, degree) references app.school_requirement_sets on delete cascade
);
create index school_requirements_order on app.school_requirements (school_id, degree, position);

-- The questions asked of a student for the university applications (the Seoul D2 workbook's Forms tab). They are
-- the same for every university, so they hang off no school.
create table app.application_forms (
  key         text primary key,
  title       text not null,
  position    int not null,
  source      text not null,
  imported_at timestamptz not null default now()
);

create table app.application_form_fields (
  form_key   text not null references app.application_forms (key) on delete cascade,
  code       text not null,
  position   int not null,
  number     text not null default '',
  label      text not null,
  type       text not null check (type in ('string', 'number', 'date', 'datetime', 'select', 'multiselect', 'yesno', 'link', 'money', 'file')),
  sheet_type text not null default '',  -- the type as the sheet writes it
  -- Identifiers the sheet types Number (passport, blue card, phone, bank account, zip code) are strings with a
  -- format the backend checks (crm.CheckFieldValue), so letters, a leading + and leading zeros are kept.
  format     text not null default '' check (format in ('', 'phone', 'passport', 'arc', 'postal_code', 'bank_account')),
  options    text[] not null default '{}',
  primary key (form_key, code)
);

-- Where each document of a student's university list stands, on the student's Seoul university item (SPA 1050) as
-- app.crm_extras does. No row: still required. Rows stay when a list is re-imported, so a renamed document's old
-- progress is kept (and not shown).
create table app.crm_requirement_status (
  entity_type_id int not null,
  item_id        bigint not null,
  school_id      uuid not null references app.schools (id) on delete cascade,
  degree         text not null check (degree in ('ba', 'ma')),
  code           text not null,  -- a document's code, or "<code>/<n>" for one paper of a bundle
  status         text not null check (status in ('uploaded', 'returned', 'checked', 'original_received', 'in_translation',
                   'translated', 'notarised', 'scanned', 'shipped', 'submitted', 'not_needed')),
  note           text not null default '',
  updated_by     text not null,
  updated_at     timestamptz not null default now(),
  primary key (entity_type_id, item_id, school_id, degree, code),
  check (status <> 'returned' or note <> '')
);

-- Which version of shipped reference data was last written (data/requirements.json's sha256), so the API writes it
-- again only when it changes.
create table app.reference_imports (
  name        text primary key,
  sha256      text not null,
  imported_at timestamptz not null default now()
);

-- +goose Down
drop table app.reference_imports;
drop table app.crm_requirement_status;
drop table app.application_form_fields;
drop table app.application_forms;
drop table app.school_requirements;
drop table app.school_requirement_sets;
alter table app.schools drop column match_names;
