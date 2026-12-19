-- +goose Up
-- The student e-mails our app sends in place of Bitrix24's robots (crm/emails.go, CRM_EMAILS). One row per e-mail a
-- dashboard move queued, so a job that runs twice sends once, and staff can see what went out.
create table app.crm_emails (
  move_id     uuid not null,            -- the stage move that queued it
  email_key   text not null,            -- the robot step it stands for, e.g. deal-355-0
  deal_id     bigint not null,
  stage_id    text not null,
  to_addr     text not null default '',
  subject     text not null default '',
  status      text not null,            -- sent, skipped (its condition no longer holds), no_address
  created_at  timestamptz not null default now(),
  primary key (move_id, email_key)
);
create index crm_emails_deal on app.crm_emails (deal_id, created_at desc);

-- +goose Down
drop table app.crm_emails;
