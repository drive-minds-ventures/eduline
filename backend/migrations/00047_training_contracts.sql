-- +goose Up
-- Training students sign a contract per class enrollment (1A -> 1B -> 2A...) while study-abroad
-- students still keep at most one live deal contract (training_class_id is null).
alter table app.student_contracts
  add column training_class_id uuid references app.course_classes (id) on delete restrict;

drop index app.student_contracts_live_idx;

create unique index student_contracts_live_deal_idx
  on app.student_contracts (student_id)
  where voided_at is null and training_class_id is null;

create unique index student_contracts_live_training_idx
  on app.student_contracts (student_id, training_class_id)
  where voided_at is null and training_class_id is not null;

-- +goose Down
drop index app.student_contracts_live_training_idx;
drop index app.student_contracts_live_deal_idx;
alter table app.student_contracts drop column training_class_id;
create unique index student_contracts_live_idx
  on app.student_contracts (student_id)
  where voided_at is null;
