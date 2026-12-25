-- +goose Up
-- A student every school turned down can apply again under a separate deal with its own contract (Cyberio, 25 Dec
-- 2026), so a signed contract is the only live one of its deal, not of its student.
create unique index student_contracts_live_per_deal_idx
  on app.student_contracts (student_id, coalesce(bitrix_deal_id, 0))
  where voided_at is null and training_class_id is null;

drop index app.student_contracts_live_deal_idx;

-- +goose Down
-- Fails while a student has two live contracts: void one first.
create unique index student_contracts_live_deal_idx
  on app.student_contracts (student_id)
  where voided_at is null and training_class_id is null;

drop index app.student_contracts_live_per_deal_idx;
