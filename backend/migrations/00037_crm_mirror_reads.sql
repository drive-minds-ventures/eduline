-- +goose Up
-- The dashboard reads our copy of Bitrix24 (internal/crmsync/serve.go): lists by pipeline and stage, and a
-- student's items by contact.
create index crm_records_stage_idx on app.crm_records (entity_type_id, (fields->>'categoryId'), (fields->>'stageId')) where deleted_at is null;
create index crm_records_contact_idx on app.crm_records (entity_type_id, (fields->>'contactId')) where deleted_at is null;

-- +goose Down
drop index app.crm_records_contact_idx;
drop index app.crm_records_stage_idx;
