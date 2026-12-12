-- +goose Up
-- A deal that reached its success stage before the student paid (Seoul "continue unpaid") is held out of bonuses and
-- income until the fee is confirmed; then it counts from the fee date (finance/contracts.go sync).
alter table app.fin_contracts add column fee_pending boolean not null default false;

-- +goose Down
alter table app.fin_contracts drop column fee_pending;
