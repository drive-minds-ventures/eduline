-- +goose Up
-- The student app's university pages, one per programme level (undergrad, grad, college), as the app reads them:
-- summary is the card and header data (its index.json entry), detail the page itself (programmes, tuition,
-- scholarships, dorms, admission guide). A university has a page per level it takes students for.
create table app.school_pages (
  id         text primary key, -- the app's page id: u-korea-university, g-korea-university, c-seojeong-university
  school_id  uuid not null references app.schools (id) on delete cascade,
  level      text not null check (level in ('undergrad', 'grad', 'college')),
  position   int not null default 0,
  summary    jsonb not null default '{}',
  detail     jsonb not null default '{}',
  updated_at timestamptz not null default now()
);
create index school_pages_school_idx on app.school_pages (school_id);
create trigger school_pages_touch before update on app.school_pages for each row execute function app.touch_updated_at();

-- The fields of study the programmes point at (about, example courses, careers), by the key the pages use.
create table app.study_fields (
  key        text primary key,
  data       jsonb not null,
  updated_at timestamptz not null default now()
);
create trigger study_fields_touch before update on app.study_fields for each row execute function app.touch_updated_at();

-- +goose Down
drop table app.study_fields;
drop table app.school_pages;
