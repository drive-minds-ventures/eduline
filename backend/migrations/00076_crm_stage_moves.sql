-- +goose Up
-- crm_stage_moves: every stage a record of our CRM copy has been at, in order, however it got there (a read from
-- Bitrix24, a dashboard save, a robot). The robot engine goes through them (crm/stage_rules.go noteEntries), so a
-- record that leaves a stage and comes back between two sweeps gets the stage's robots again, and one that passes
-- through a stage gets them once, as Bitrix24 runs them on entry. Before this, a sweep only compared the record's
-- stage now with the last one it had seen.
create table if not exists app.crm_stage_moves (
    id             bigserial primary key,
    entity_type_id integer not null,
    item_id        bigint not null,
    stage_id       text not null,
    at             timestamptz not null default now()
);
create index if not exists crm_stage_moves_item on app.crm_stage_moves (entity_type_id, item_id, id);

-- When one of our changes last reached Bitrix24: a read that started before then doesn't overwrite the record
-- (crmsync read.go save), or our copy would go back to the old stage and forward again, running its robots twice.
alter table app.crm_records add column if not exists sent_at timestamptz;

-- The last move each entry was made from. Null: noted by comparing stages, as before.
alter table app.crm_rule_entries add column if not exists move_id bigint;

-- At commit, so a read that writes Bitrix24's older stage and then puts back our unsent one in the same transaction
-- is no move. A record's move is written only when its stage differs from its last one.
-- +goose StatementBegin
create or replace function app.crm_note_stage_move() returns trigger language plpgsql as $$
declare
    cur   text;
    moved text;
    last  text;
begin
    select r.fields->>'stageId', r.fields->>'movedTime' into cur, moved from app.crm_records r
        where r.entity_type_id = new.entity_type_id and r.id = new.id and r.deleted_at is null;
    if coalesce(cur, '') = '' then
        return null;
    end if;
    select m.stage_id into last from app.crm_stage_moves m
        where m.entity_type_id = new.entity_type_id and m.item_id = new.id order by m.id desc limit 1;
    if last is not distinct from cur then
        return null;
    end if;
    insert into app.crm_stage_moves (entity_type_id, item_id, stage_id, at) values (new.entity_type_id, new.id, cur,
        case when moved ~ '^\d{4}-\d{2}-\d{2}T' then moved::timestamptz else now() end);
    return null;
end $$;
-- +goose StatementEnd

drop trigger if exists crm_records_stage_moved on app.crm_records;
create constraint trigger crm_records_stage_moved after update of fields on app.crm_records
    deferrable initially deferred for each row
    when (old.fields->>'stageId' is distinct from new.fields->>'stageId')
    execute function app.crm_note_stage_move();

drop trigger if exists crm_records_stage_added on app.crm_records;
create constraint trigger crm_records_stage_added after insert on app.crm_records
    deferrable initially deferred for each row
    when (new.fields->>'stageId' is not null)
    execute function app.crm_note_stage_move();

-- +goose Down
drop trigger if exists crm_records_stage_added on app.crm_records;
drop trigger if exists crm_records_stage_moved on app.crm_records;
drop function if exists app.crm_note_stage_move();
alter table app.crm_rule_entries drop column if exists move_id;
alter table app.crm_records drop column if exists sent_at;
drop table if exists app.crm_stage_moves;
