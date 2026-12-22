-- +goose Up
-- When the student said they had transferred the fee ("Төлбөр төлсөн" on the signed contract). Not a payment: staff check it.
alter table app.student_contracts add column payment_reported_at timestamptz;

-- +goose Down
alter table app.student_contracts drop column payment_reported_at;
