-- +goose Up
-- The fields the API never shows (bitrix.Never: register and passport numbers), which our copy of the CRM leaves out
-- of app.crm_records. Kept sealed (AES-GCM, a key derived from CRM_TOKEN_KEY; internal/platform/sealbox) only so
-- the contracts our app makes can print them without asking Bitrix24 (crm/contract_doc.go). No route returns them.
create table if not exists app.crm_secrets (
    entity_type_id integer not null,
    id             bigint not null,
    field          text not null,
    sealed         bytea not null,
    updated_at     timestamptz not null default now(),
    primary key (entity_type_id, id, field)
);

-- +goose Down
drop table if exists app.crm_secrets;
