-- +goose Up
-- Which Bitrix24 deal stage means what in the app, one row per pipeline an admin changed in Settings → Stages
-- (platform/stagemap). A pipeline without a row goes by the defaults in internal/bitrix/mapping.go. Replaces the
-- stage → step map of 00001, which nothing ever read or wrote: the five steps follow what the student does in the app.
drop table app.stage_maps;
create table app.stage_maps (
  category_id    int primary key,  -- deal pipeline: 5 ХЭЛНИЙ БЭЛТГЭЛ, 7 ҮНДСЭН АНГИ (mn), 9 ҮНДСЭН АНГИ (kr)
  consult_stage  text not null check (consult_stage <> ''), -- STATUS_ID: reaching it tells the student a consultant took them on
  contract_stage text not null check (contract_stage <> ''), -- from here on the contract opens
  updated_by     text not null,
  updated_at     timestamptz not null default now()
);

-- +goose Down
drop table app.stage_maps;
create table app.stage_maps (
  group_id         text not null references app.groups (id),
  bitrix_stage_id  text not null,
  step             smallint not null check (step between 1 and 5),
  sort             int not null default 0,
  hidden           boolean not null default false,
  primary key (group_id, bitrix_stage_id)
);
