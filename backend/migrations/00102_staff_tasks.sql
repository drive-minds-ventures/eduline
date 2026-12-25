-- +goose Up
-- Tasks staff give each other or themselves (modules/tasks): the dashboard's "Даалгавар" board. What robots and the app ask
-- of a person stays in app.staff_todos; the board shows both in one place.
create table app.staff_tasks (
    id             uuid primary key default gen_random_uuid(),
    title          text not null,
    note           text not null default '',
    status         text not null default 'todo' check (status in ('todo', 'doing', 'done')),
    urgent         boolean not null default false,
    due_on         date,
    team           text not null default '',  -- shared/teams.ts id; '' = nobody's team (a director's own)
    assignee_id    uuid references app.staff_members (account_id) on delete set null, -- null = anyone in the team
    created_by     uuid references app.staff_members (account_id) on delete set null,
    entity_type_id integer,                   -- the student's record in the CRM, when the task is about one
    item_id        bigint,
    student        text not null default '',  -- its title when it was linked
    created_at     timestamptz not null default now(),
    done_at        timestamptz,
    deleted_at     timestamptz,
    check ((entity_type_id is null) = (item_id is null))
);
create index staff_tasks_assignee on app.staff_tasks (assignee_id) where deleted_at is null;
create index staff_tasks_team on app.staff_tasks (team) where deleted_at is null;
create index staff_tasks_creator on app.staff_tasks (created_by) where deleted_at is null;
create index staff_tasks_item on app.staff_tasks (entity_type_id, item_id) where deleted_at is null and item_id is not null;

-- What happened to a task, comments included. body: a comment's text, the new status, or the new assignee's name.
create table app.staff_task_events (
    id      bigint generated always as identity primary key,
    task_id uuid not null references app.staff_tasks (id) on delete cascade,
    at      timestamptz not null default clock_timestamp(),
    by_id   uuid references app.staff_members (account_id) on delete set null,
    kind    text not null check (kind in ('created', 'assigned', 'status', 'edited', 'comment')),
    body    text not null default ''
);
create index staff_task_events_task on app.staff_task_events (task_id, id);

-- The last event of a task its person has seen; anything newer by someone else is "new" for them.
create table app.staff_task_seen (
    task_id    uuid not null references app.staff_tasks (id) on delete cascade,
    account_id uuid not null references app.staff_members (account_id) on delete cascade,
    event_id   bigint not null,
    primary key (task_id, account_id)
);

-- +goose Down
drop table app.staff_task_seen;
drop table app.staff_task_events;
drop table app.staff_tasks;
