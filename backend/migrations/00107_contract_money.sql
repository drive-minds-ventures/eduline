-- +goose Up
-- The Seoul fee's numbers move from the sheet's own rules to Settings → Rules, where the contract reads them too. The
-- fee for each further free school becomes one step: the old list's second number. app.crm_sheet_rules stays until a
-- later release, so the previous server still works.
insert into app.org_settings (key, value)
select k, v from (
  select 'fees.kr.free_step' as k, value #> '{free,1}' as v from app.crm_sheet_rules
  union all select 'fees.kr.full_price', value -> 'full' from app.crm_sheet_rules
  union all select 'fees.kr.full_again', value -> 'fullAgain' from app.crm_sheet_rules
  union all select 'fees.kr.cancelled', value -> 'cancelled' from app.crm_sheet_rules
) x where jsonb_typeof(v) = 'number'
on conflict (key) do nothing;

-- Settings → Prices: a package's name as staff read it in the picker; null: Bitrix24's own.
alter table app.contract_prices add column name text check (name is null or btrim(name) <> '');

-- What a fee type cost before a change: a contract made then keeps its amount, and is still asked to pay it.
create table app.contract_price_changes (
  id          bigserial primary key,
  category_id integer not null,
  fee_type    integer not null,
  price       numeric(14,2) not null,
  discount    numeric(5,2) not null,
  valid_until timestamptz not null default now()
);
create index contract_price_changes_type on app.contract_price_changes (category_id, fee_type);

-- The agency fee's packages (зуучлалын төлбөр), which were in the code. option_id is the Bitrix24 list option and stays
-- the key. 1991 (the normal 1,650,000₮) is an option of another Bitrix24 field: bitrix/agency_option.go.
-- 1709: contract 8.1.6 takes 500,000₮ off 1,650,000₮ for a student with a relative at Eduline.
create table app.agency_prices (
  option_id      integer primary key,
  entity_type_id integer not null check (entity_type_id in (1042, 1046)),
  name           text not null check (btrim(name) <> ''),
  amount         bigint not null check (amount between 0 and 999999999999),
  sort           integer not null,
  updated_by     text,
  updated_at     timestamptz not null default now()
);
insert into app.agency_prices (option_id, entity_type_id, name, amount, sort) values
  (2585, 1046, 'Үндсэн', 990000, 10), (2587, 1046, 'Урамшуулалтай', 495000, 20), (2589, 1046, 'Урамшуулалтай', 0, 30),
  (1991, 1042, 'Үндсэн', 1650000, 10), (1705, 1042, 'Голч дүнгийн тэтгэлэг', 1150000, 20), (1703, 1042, 'Голч дүнгийн тэтгэлэг', 0, 30),
  (1707, 1042, 'Гэр бүлийн тэтгэлэг', 850000, 40), (1709, 1042, 'Хамаатан садны тэтгэлэг', 1150000, 50),
  (1711, 1042, 'Сургалтын төвийн 4 сар суралцагч', 1237500, 60), (1713, 1042, 'Сургалтын төвийн 6 сар суралцагч', 825000, 70),
  (1717, 1042, 'Урамшуулал', 825000, 80), (1715, 1042, 'Урамшуулал', 0, 90);

-- What a package cost until it was changed: a student who signed before then keeps that price.
create table app.agency_price_changes (
  id         bigserial primary key,
  option_id  integer not null references app.agency_prices (option_id) on delete cascade,
  amount     bigint not null,
  valid_until timestamptz not null default now()
);
create index agency_price_changes_option on app.agency_price_changes (option_id, valid_until);

-- The day a student's agency fee started to run: when the school said yes (D2 Mongolia), when the visa code or the
-- invitation came (D4). The contracts give them 3 working days from it. Filled by the trigger below, once per record.
create table app.agency_fee_starts (
  entity_type_id integer not null,
  item_id        bigint not null,
  started_at     timestamptz not null default now(),
  primary key (entity_type_id, item_id)
);

-- The same rule as bitrix.AgencyAsked.
create function app.agency_fee_asked(et integer, stage text, invitation jsonb) returns boolean language sql immutable as $$
  select case et
    when 1046 then stage in ('DT1046_25:UC_1NFBPZ', 'DT1046_25:UC_N5RWDO', 'DT1046_25:UC_BKCXGD', 'DT1046_25:UC_3V444Z',
      'DT1046_31:NEW', 'DT1046_31:UC_N7DNTQ', 'DT1046_31:PREPARATION')
    when 1042 then stage = 'DT1042_21:PREPARATION' or (stage in ('DT1042_21:NEW', 'DT1042_21:UC_41LF8J', 'DT1042_21:CLIENT')
      and coalesce(invitation, 'null'::jsonb) not in ('null', 'false', '""', '[]', '{}', '0'))
    else false end
$$;

-- +goose StatementBegin
create function app.note_agency_fee_start() returns trigger language plpgsql as $$
begin
  if app.agency_fee_asked(new.entity_type_id, new.fields->>'stageId', new.fields->'UF_CRM_9_1787829180581') then
    insert into app.agency_fee_starts (entity_type_id, item_id) values (new.entity_type_id, new.id) on conflict do nothing;
  end if;
  return null;
end $$;
-- +goose StatementEnd
create trigger crm_records_agency_fee after insert or update of fields on app.crm_records
  for each row when (new.entity_type_id in (1042, 1046) and new.deleted_at is null) execute function app.note_agency_fee_start();

-- Students already past that point were not asked yet: their 3 working days start now, so nobody is late at once.
insert into app.agency_fee_starts (entity_type_id, item_id)
  select entity_type_id, id from app.crm_records where entity_type_id in (1042, 1046) and deleted_at is null
    and app.agency_fee_asked(entity_type_id, fields->>'stageId', fields->'UF_CRM_9_1787829180581')
  on conflict do nothing;

-- +goose Down
drop trigger crm_records_agency_fee on app.crm_records;
drop function app.note_agency_fee_start();
drop function app.agency_fee_asked(integer, text, jsonb);
drop table app.agency_fee_starts;
drop table app.agency_price_changes;
drop table app.contract_price_changes;
drop table app.agency_prices;
alter table app.contract_prices drop column name;
delete from app.org_settings where key like 'fees.kr.%';
