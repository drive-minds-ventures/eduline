-- +goose Up
-- Staff announcements (dashboard → Mobile app → Announcements) reach each student as one row of their inbox.
-- The row points back at the announcement so the dashboard can count who read it; deleting an announcement keeps
-- what students already received.
alter table app.notifications add column announcement_id uuid references app.announcements (id) on delete set null;
create index notifications_announcement_idx on app.notifications (announcement_id) where announcement_id is not null;
-- The bell's dot: "does this account have anything unread?"
create index notifications_unread_idx on app.notifications (account_id) where read_at is null;
create index announcements_created_idx on app.announcements (created_at desc, id desc);

-- +goose Down
drop index app.announcements_created_idx;
drop index app.notifications_unread_idx;
drop index app.notifications_announcement_idx;
alter table app.notifications drop column announcement_id;
