-- +goose Up
-- The last stage the API saw for each app student's Bitrix24 deal. A Bitrix24 event only says that a deal changed,
-- not what changed: the student gets "your application moved" only when the stage read now differs from this one.
-- moved_at is Bitrix24's movedTime for that stage, so an older read that arrives late can't overwrite a newer one.
create table app.bitrix_deal_stages (
  deal_id    bigint primary key,
  stage_id   text not null,
  moved_at   timestamptz,
  updated_at timestamptz not null default now()
);

-- +goose Down
drop table app.bitrix_deal_stages;
