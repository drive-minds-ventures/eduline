-- +goose Up
-- The three prices a Seoul (C9) school can have: free, ₩100,000, ₩300,000. Admins keep their names and amounts in one
-- place (Settings → Prices); a school is on the package whose amount its row in app.contract_prices has. What a contract
-- charges still comes from app.contract_prices, so nothing changes for anybody until a person presses something.
create table app.price_packages (
  id         text primary key check (id in ('free', 'low', 'full')),
  position   int not null,
  name       text check (btrim(name) <> ''),     -- null: the dashboard's own word for it
  amount     numeric(14, 2) not null unique,
  product_id int not null,                        -- the Bitrix24 product on the deal (robot 413)
  updated_by text,
  updated_at timestamptz not null default now(),
  check ((id = 'free') = (amount = 0) and amount >= 0) -- only free is 0: the "free schools" rule goes by it
);
insert into app.price_packages (id, position, amount, product_id) values
  ('free', 1, 0, 973), ('low', 2, 100000, 977), ('full', 3, 300000, 981);

-- Each press in the school list: what was done, and the schools' rows before and after, so that it can be undone.
create table app.contract_price_edits (
  id         bigserial primary key,
  what       jsonb not null,          -- package, level or programme, schools by name
  school_ids int[] not null default '{}',
  before     jsonb,                   -- null: a package's own amount or name, which is not undone this way
  after      jsonb,
  made_by    text not null,
  made_at    timestamptz not null default now(),
  undone_by  text,
  undone_at  timestamptz
);

-- +goose Down
drop table app.contract_price_edits;
drop table app.price_packages;
