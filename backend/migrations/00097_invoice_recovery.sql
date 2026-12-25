-- +goose Up
-- Keep historical references and ledger links. Only a voided direct transfer
-- releases a bank statement number. Provider payments remain globally unique per mode.
alter table app.qpay_invoices add column retired_at timestamptz,
 drop constraint qpay_invoices_mode_provider_payment_key;
update app.qpay_invoices i set retired_at=p.voided_at from app.fin_payments p
 where i.ledger_id=p.id and p.method='bank' and p.voided_at is not null
 and i.mode in ('bank','mock') and i.provider_payment like 'bank-%';
create unique index invoice_active_payment on app.qpay_invoices(mode,provider_payment)
 where retired_at is null or provider_payment not like 'bank-%';
create index invoice_retired_ref on app.qpay_invoices(mode,split_part(reference,'_',1)) where retired_at is not null;

-- +goose Down
-- Refuse rollback rather than resurrect cancelled invoices.
-- +goose StatementBegin
do $$ begin
 if exists(select 1 from app.qpay_invoices where retired_at is not null) then
  raise exception 'Retired invoices require the recovery schema';
 end if;
end $$;
-- +goose StatementEnd
drop index app.invoice_active_payment;
drop index app.invoice_retired_ref;
alter table app.qpay_invoices drop column retired_at, add unique(mode,provider_payment);
