-- +goose Up
-- The contract text our app fills in (CRM_CONTRACTS), kept here so making a contract never waits on Bitrix24. Copied
-- once from the Bitrix24 template each pipeline's robot used (crm/contract_doc.go).
create table app.contract_templates (
    template_id text primary key,
    paras       jsonb not null,
    source      text not null default 'bitrix24',
    loaded_at   timestamptz not null default now()
);

-- +goose Down
drop table app.contract_templates;
