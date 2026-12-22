-- +goose Up
-- Our own numbers for records our app makes (crmsync/ids.go, CRM_OWN_IDS): from 90,000,000 up, far above Bitrix24's,
-- one sequence for every type. A record made here exists under our number at once; Bitrix24's number is added here
-- when it has made the record, and from then on changes go to that number and Bitrix24's changes come back to ours.
-- Records Bitrix24 made keep their Bitrix24 number and have no row here.
create sequence if not exists app.crm_own_id_seq start with 90000000 minvalue 90000000;
create table if not exists app.crm_ids (
    own_id         bigint primary key,
    entity_type_id integer not null,
    bitrix_id      bigint,
    made_at        timestamptz not null default now(),
    mapped_at      timestamptz,
    unique (entity_type_id, bitrix_id)
);

-- +goose Down
drop table if exists app.crm_ids;
drop sequence if exists app.crm_own_id_seq;
