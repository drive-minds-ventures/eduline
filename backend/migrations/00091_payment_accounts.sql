-- +goose Up
-- The company account a student transfers their fee to, one per programme (platform/payaccount). They are the accounts
-- the contract templates print (contractdoc/templates 53, 55, 61, 63), as of 25 Dec 2026: when a contract's account
-- changes, change its row too.
create table app.payment_accounts (
  category_id    int primary key,  -- deal pipeline: 3 СУРГАЛТ, 5 ХЭЛНИЙ БЭЛТГЭЛ, 7 ҮНДСЭН АНГИ (mn), 9 ҮНДСЭН АНГИ (kr)
  currency       text not null check (currency in ('MNT', 'KRW')),
  bank_name      text not null check (btrim(bank_name) <> ''),
  account_number text not null check (btrim(account_number) <> ''), -- as the contract prints it
  account_name   text not null check (btrim(account_name) <> ''),
  updated_at     timestamptz not null default now()
);

insert into app.payment_accounts (category_id, currency, bank_name, account_number, account_name) values
  (3, 'MNT', 'ХААН БАНК', '39000500 5128100244', 'ЭДҮЛАЙН'),
  (5, 'MNT', 'ХААН БАНК', '80000500 5128085441', 'Эдүлайн'),
  (7, 'MNT', 'ХААН БАНК', '54000500 5128098325', 'Эдүлайн'),
  (9, 'KRW', '카카오뱅크 (Kakaobank)', '3333-09-5694508', '김수미 (Kim Sumi)');

-- +goose Down
drop table app.payment_accounts;
