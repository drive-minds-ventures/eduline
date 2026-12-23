-- +goose Up
alter table app.qpay_invoices
 drop constraint qpay_invoices_mode_check, drop constraint qpay_invoices_check1, drop constraint qpay_invoices_check2,
 add constraint invoice_mode check (mode in ('mock','sandbox','live','bank')),
 add constraint bank_destination check (mode <> 'bank' or (transfer is not null and jsonb_typeof(transfer)='object' and qr='' and links='[]')),
 add constraint invoice_journey check (journey is null or mode='mock' or (mode='bank' and (journey->>'Category') in ('5','7','9'))),
 add constraint invoice_currency check (currency='MNT' or (currency='KRW' and transfer is not null and journey is not null and journey->>'Category'='9')),
 add column progressed_at timestamptz;
alter table app.transfer_proofs add column mode text not null default 'mock' check(mode in ('mock','bank'));
-- +goose Down
-- Refuse rollback while bank records exist.
alter table app.qpay_invoices drop constraint invoice_mode, drop constraint bank_destination, drop constraint invoice_journey,
 drop constraint invoice_currency, drop column progressed_at,
 add constraint qpay_invoices_mode_check check(mode in ('mock','sandbox','live')),
 add constraint qpay_invoices_check1 check(journey is null or mode='mock'),
 add constraint qpay_invoices_check2 check(currency='MNT' or (currency='KRW' and mode='mock' and transfer is not null and journey is not null));
alter table app.transfer_proofs add constraint only_mock check(mode='mock');
alter table app.transfer_proofs drop column mode;
