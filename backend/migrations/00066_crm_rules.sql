-- +goose Up
-- Robot rules our app runs itself in place of Bitrix24's automation (crm/stage_rules.go, crm/data/robots).
--
-- crm_rule_entries: the stage each record was last seen at in our copy of the CRM. When the stage there differs, the
-- record has entered a stage: a new entry (entry_id). A rule runs once per entry; a rule still waiting is dropped
-- when the record enters another stage, as Bitrix24 drops a paused robot.
-- ours: our app runs this entry's rules. Not for a record that was already at its stage before the rules were
-- switched on (Bitrix24's robots are already running for it), nor, in test mode, for a record that isn't a test one.
create table if not exists app.crm_rule_entries (
    entity_type_id integer not null,
    item_id        bigint not null,
    stage_id       text not null,
    entry_id       uuid not null,
    entered_at     timestamptz not null,
    ours           boolean not null default false,
    primary key (entity_type_id, item_id)
);
create index if not exists crm_rule_entries_ours on app.crm_rule_entries (entity_type_id) where ours;

-- crm_rule_runs: one row per entry and rule once it has run (done), its conditions didn't hold (skipped) or it can't
-- run (failed, with why). Written in the same transaction as the change the rule makes.
create table if not exists app.crm_rule_runs (
    entry_id       uuid not null,
    rule_key       text not null,
    entity_type_id integer not null,
    item_id        bigint not null,
    status         text not null check (status in ('done', 'skipped', 'failed')),
    note           text not null default '',
    ran_at         timestamptz not null default now(),
    primary key (entry_id, rule_key)
);
create index if not exists crm_rule_runs_item on app.crm_rule_runs (entity_type_id, item_id, ran_at desc);

-- crm_rule_state: the CRM_RULES mode last seen and since when. Only records that enter a stage after that are ours.
create table if not exists app.crm_rule_state (
    id    boolean primary key default true check (id),
    mode  text not null,
    since timestamptz not null default now()
);

-- +goose Down
drop table if exists app.crm_rule_state;
drop table if exists app.crm_rule_runs;
drop table if exists app.crm_rule_entries;
