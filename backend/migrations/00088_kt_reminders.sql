-- +goose Up
-- When a student was last reminded of a KT bill, by the hourly job or by the KT agent's "Remind" button: at most one
-- reminder a day (Seoul), and the dashboard's bill list shows it.
alter table app.kt_bills add column reminded_at timestamptz;

-- What the student had marked paid when the bill's amount changed, so they owe only the difference (null = nothing).
alter table app.kt_bills add column paid_before_krw bigint;

-- When staff said a payment the student had marked didn't arrive; a new receipt clears it.
alter table app.kt_bills add column not_received_at timestamptz;

-- The KT agent's inbox reads only the KT chats (app.conversations.program = 'kt').
create index conversations_kt on app.conversations (last_message_at desc, id) where program = 'kt';

-- +goose Down
drop index app.conversations_kt;
alter table app.kt_bills drop column not_received_at;
alter table app.kt_bills drop column paid_before_krw;
alter table app.kt_bills drop column reminded_at;
