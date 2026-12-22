-- +goose Up
-- Our database is the main record, and staff still edit in Bitrix24 (step 3 of "Running Eduline without Bitrix24").
-- was: what our copy had in the fields a change sets, when it was saved. Before the change is sent, Bitrix24's value is
-- compared with it: a field someone changed in Bitrix24 meanwhile is not overwritten. That part of the change is kept
-- as refused, with theirs (Bitrix24's values), for the person to keep theirs or take Bitrix24's.
alter table app.crm_unsent add column if not exists was jsonb;
alter table app.crm_unsent add column if not exists theirs jsonb;

-- +goose Down
alter table app.crm_unsent drop column if exists theirs;
alter table app.crm_unsent drop column if exists was;
