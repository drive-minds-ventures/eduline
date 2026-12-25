-- +goose Up
-- Register and passport numbers typed on our side stay here (crm/secret_writes.go): what Bitrix24 still has never
-- replaces them.
alter table app.crm_secrets add column if not exists ours boolean not null default false;

-- +goose Down
alter table app.crm_secrets drop column if exists ours;
