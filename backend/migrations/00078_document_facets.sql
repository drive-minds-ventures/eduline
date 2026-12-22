-- +goose Up
create table app.crm_application_facets (
  entity_type_id int not null,
  record_id      bigint not null,
  contact_id     bigint,
  parent_deal_id bigint,
  category_id    int not null,
  stage_id       text not null default '',
  assigned_by_id bigint,
  title          text not null default '',
  school_keys    text[] not null default '{}',
  school_names   text[] not null default '{}',
  where_values      jsonb not null default '{}',
  source_updated_at timestamptz not null default 'epoch',
  updated_at        timestamptz not null default now(),
  primary key (entity_type_id, record_id)
);

create index crm_app_facets_contact_idx on app.crm_application_facets (contact_id) where contact_id is not null;
create index crm_app_facets_parent_deal_idx on app.crm_application_facets (parent_deal_id) where parent_deal_id is not null;
create index crm_app_facets_schools_gin on app.crm_application_facets using gin (school_keys);
create index crm_app_facets_stage_idx on app.crm_application_facets (entity_type_id, category_id, stage_id);
create index crm_app_facets_assigned_idx on app.crm_application_facets (assigned_by_id) where assigned_by_id is not null;

alter table app.fs_nodes
  add column student_id        uuid references app.students (account_id) on delete set null,
  add column bitrix_contact_id bigint,
  add column school_key        text,
  add column school_name       text,
  add column stage_id          text;

create index fs_nodes_student_idx on app.fs_nodes (student_id) where deleted_at is null and student_id is not null;
create index fs_nodes_contact_idx on app.fs_nodes (bitrix_contact_id) where deleted_at is null and bitrix_contact_id is not null;
create index fs_nodes_school_idx on app.fs_nodes (school_key) where deleted_at is null and school_key is not null;
create index fs_nodes_stage_idx on app.fs_nodes (stage_id) where deleted_at is null and stage_id is not null;

-- +goose Down
drop index if exists app.fs_nodes_stage_idx;
drop index if exists app.fs_nodes_school_idx;
drop index if exists app.fs_nodes_contact_idx;
drop index if exists app.fs_nodes_student_idx;

alter table app.fs_nodes
  drop column if exists stage_id,
  drop column if exists school_name,
  drop column if exists school_key,
  drop column if exists bitrix_contact_id,
  drop column if exists student_id;

drop index if exists app.crm_app_facets_parent_deal_idx;
drop table if exists app.crm_application_facets;
