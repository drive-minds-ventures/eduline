-- +goose Up
-- Seeded test accounts past the contract (test.<profile>.6@example.com): GET /v1/applications shows them a fixed set
-- of school applications instead of reading Bitrix24, so the post-contract screens can be tried on any server.
-- Was 00047 in #121, which collided with 00047_training_contracts; `if not exists` for databases that ran it then.
alter table app.students add column if not exists demo_after_contract boolean not null default false;

-- +goose Down
alter table app.students drop column if exists demo_after_contract;
