-- +goose Up
-- The Seoul (C9) contract's confirmation link, issued by our app at 4.1 where it makes the contract and sends its
-- e-mails (crm/confirm.go), in place of eduline-forms' /contract/issue and workflow 727. The student's answer is kept
-- here first; Bitrix24 hears of it through app.crm_unsent (UF_CRM_1795160621745 and …668496, which trigger 149 reads).
create table if not exists app.contract_confirmations (
    token       text primary key,         -- the link's secret (random, 32 bytes base64url)
    deal_id     bigint not null,
    issued_at   timestamptz not null default now(),
    expires_at  timestamptz not null,
    answer      text check (answer in ('confirmed', 'declined')),
    reason      text,
    answered_at timestamptz,
    ip          text,
    user_agent  text
);
create index if not exists contract_confirmations_deal on app.contract_confirmations (deal_id, issued_at desc);

-- +goose Down
drop table if exists app.contract_confirmations;
