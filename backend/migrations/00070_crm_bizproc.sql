-- +goose Up
-- The robot engine runs the pipelines' robots itself, pipeline by pipeline (crm/bizproc.go,
-- crm/robots_<pipeline>.go).
--
-- crm_rule_pipelines: each pipeline's switch. off: Bitrix24's robots run it. preview: our app works out what the
-- robots would do and writes it down, changing nothing. on: our app runs it (Bitrix24's robots for it are switched
-- off on the portal). since: when the mode last changed; only records that enter a stage after that are ours.
create table if not exists app.crm_rule_pipelines (
    pipeline   text primary key,
    mode       text not null default 'off' check (mode in ('off', 'preview', 'on')),
    since      timestamptz not null default now(),
    changed_by text not null default ''
);

-- An entry worked out without changing anything (preview).
alter table app.crm_rule_entries add column if not exists preview boolean not null default false;

-- crm_bizproc_steps: each action or pause of a stage's robots for one entry, by its name. A pause waits (due_at) and
-- is done once its time has come; an action is done in the same transaction as its change, so it never runs twice.
-- would: what the step would have done (preview). entered: the stage's first run went through (".entered").
create table if not exists app.crm_bizproc_steps (
    entry_id       uuid not null,
    step           text not null,
    entity_type_id integer not null,
    item_id        bigint not null,
    template_id    integer not null,
    status         text not null check (status in ('waiting', 'done', 'skipped', 'failed', 'would', 'entered')),
    due_at         timestamptz,
    note           text not null default '',
    at             timestamptz not null default now(),
    primary key (entry_id, step)
);
create index if not exists crm_bizproc_steps_item on app.crm_bizproc_steps (entity_type_id, item_id, at desc);
create index if not exists crm_bizproc_steps_recent on app.crm_bizproc_steps (at desc);

-- staff_todos: what a robot asks of a staff member (Bitrix24's message, task or to-do robots), shown on their home
-- page in the dashboard. bitrix_user_id: the person, as staff sign in with Bitrix24.
create table if not exists app.staff_todos (
    id             uuid primary key default gen_random_uuid(),
    bitrix_user_id bigint not null,
    entity_type_id integer not null,
    item_id        bigint not null,
    title          text not null default '',
    text           text not null,
    due_at         timestamptz,
    source         text not null default '',
    created_at     timestamptz not null default now(),
    done_at        timestamptz,
    done_by        text not null default ''
);
create index if not exists staff_todos_open on app.staff_todos (bitrix_user_id, created_at desc) where done_at is null;

-- +goose Down
drop table if exists app.staff_todos;
drop table if exists app.crm_bizproc_steps;
alter table app.crm_rule_entries drop column if exists preview;
drop table if exists app.crm_rule_pipelines;
