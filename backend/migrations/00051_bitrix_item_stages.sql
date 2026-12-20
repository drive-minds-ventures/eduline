-- +goose Up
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
delete from app.bitrix_stages where entity_type_id <> 2;
alter table app.bitrix_stages drop constraint bitrix_stages_pkey;
alter table app.bitrix_stages drop column entity_type_id;
alter table app.bitrix_stages add constraint bitrix_deal_stages_pkey primary key (item_id);
alter table app.bitrix_stages rename column item_id to deal_id;
alter table app.bitrix_stages rename to bitrix_deal_stages;
