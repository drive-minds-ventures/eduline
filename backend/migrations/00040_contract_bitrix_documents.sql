-- +goose Up
-- Our copy of the contracts Bitrix24 generated for deals (stage 4.1 robot; contracts/bitrixdoc.go): each document's
-- PDF is kept in storage once, under pdf_key, and the app reads it from there. Bitrix24 is asked again only to see
-- whether staff generated a newer one (checked_at, at most every few minutes) and before the student signs.
create table app.contract_bitrix_documents (
  id             bigint primary key,      -- the document's id in Bitrix24
  deal_id        bigint not null,
  template_id    text not null,
  title          text not null,
  public_url     text,                    -- the document's public link in Bitrix24, once shared
  bitrix_updated text not null,           -- Bitrix24's updateTime: a regenerated document gets a new one
  pdf_key        text not null,
  pdf_sha256     text not null,
  stored_at      timestamptz not null default now(),
  checked_at     timestamptz not null default now() -- when Bitrix24 last said this is the deal's newest contract
);
create index contract_bitrix_documents_deal_idx on app.contract_bitrix_documents (deal_id, id desc);

-- +goose Down
drop table app.contract_bitrix_documents;
