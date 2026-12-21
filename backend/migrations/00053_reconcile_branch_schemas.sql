-- +goose Up
-- Two branches used version 47. A database that recorded the CRM file
-- migration there still needs the training schema. Preserve both sets of data.
-- +goose StatementBegin
do $$
begin
  if not exists (select 1 from information_schema.columns where table_schema='app'
    and table_name='student_contracts' and column_name='training_class_id') then
    alter table app.student_contracts add column training_class_id uuid references app.course_classes (id) on delete restrict;
    drop index app.student_contracts_live_idx;
    create unique index student_contracts_live_deal_idx on app.student_contracts (student_id)
      where voided_at is null and training_class_id is null;
    create unique index student_contracts_live_training_idx on app.student_contracts (student_id, training_class_id)
      where voided_at is null and training_class_id is not null;
  end if;
end $$;
-- +goose StatementEnd

-- Early checklist builds used 50 and 51 for school forms and verification.
-- Replay the guarded upgrades skipped by databases that recorded those versions.
-- Which build of the phone app each account uses (X-App-Version, platform/appversion): one row per account and
-- platform, written when tokens are issued. Answers "how many students are still on a build older than X" before a
-- minimum version is raised, and shows on the dashboard's App tab. version is "1.3.0"; compare it with
-- string_to_array(version, '.')::int[].
create table if not exists app.app_installs (
    account_id uuid not null references app.accounts (id) on delete cascade,
    platform   text not null check (platform in ('ios', 'android', 'web')),
    version    text not null,
    update_id  text, -- the over-the-air update the build runs, if any
    seen_at    timestamptz not null default now(),
    primary key (account_id, platform)
);

-- The saved stage is kept for smart-process items too (the student's school, visa … items), not only deals, so a
-- student hears when their application moves after the contract. Deals keep entity_type_id 2.
-- Was 00046 in #121, which collided with 00046_contract_prices_c5. A database that ran it as 00046 already has
-- app.bitrix_stages, so this only runs where the old table is still there.
-- +goose StatementBegin
do $$
begin
  if to_regclass('app.bitrix_deal_stages') is not null and to_regclass('app.bitrix_stages') is null then
    alter table app.bitrix_deal_stages rename to bitrix_stages;
    alter table app.bitrix_stages rename column deal_id to item_id;
    alter table app.bitrix_stages add column entity_type_id int not null default 2;
    alter table app.bitrix_stages alter column entity_type_id drop default;
    alter table app.bitrix_stages drop constraint bitrix_deal_stages_pkey;
    alter table app.bitrix_stages add primary key (entity_type_id, item_id);
  end if;
end $$;
-- +goose StatementEnd

-- +goose Down
-- Preserve existing schemas and data owned by earlier migrations.
select 1;
