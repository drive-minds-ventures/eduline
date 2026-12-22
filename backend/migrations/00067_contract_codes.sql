-- +goose Up
-- Contract codes (crm/contract_doc.go): D2KR2709-000001 = program and branch, intake year and month, then a number that
-- starts again for each intake. Given once, when the contract is made, and printed on it ({Id}); a voided contract
-- keeps its code. Contracts made before this have none.
alter table app.contract_app_documents add column if not exists code text unique;
create table if not exists app.contract_code_counters (
    prefix text primary key,
    last   integer not null
);

-- +goose Down
drop table if exists app.contract_code_counters;
alter table app.contract_app_documents drop column if exists code;
