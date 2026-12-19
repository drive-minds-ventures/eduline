-- +goose Up
-- Where a consultant meets students (an office or a fixed meeting link): every meeting a student books takes it.
alter table app.staff_members add column meeting_location text not null default '';

-- +goose Down
alter table app.staff_members drop column meeting_location;
