-- +goose Up
-- Seeded test accounts past the contract (test.<profile>.6@example.com): GET /v1/applications shows them a fixed set
-- of school applications instead of reading Bitrix24, so the post-contract screens can be tried on any server.
alter table app.students add column demo_after_contract boolean not null default false;

-- +goose Down
alter table app.students drop column demo_after_contract;
