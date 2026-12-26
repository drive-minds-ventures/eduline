-- +goose Up
-- Months closed before the income report had Mongolia's mediation fees were reported without them. Their fees must not
-- be added to the first open month instead (finance/mediation.go).
alter table app.fin_month_closes add column before_mediation boolean not null default false;
update app.fin_month_closes set before_mediation = true where branch = 'mn' and not exists (select 1 from app.fin_mediation_fees);

-- +goose Down
alter table app.fin_month_closes drop column before_mediation;
