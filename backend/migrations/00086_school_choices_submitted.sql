-- +goose Up
-- When the student sent their list of universities to the consultant. Cleared when the list changes: they send it again.
alter table app.students add column school_choices_submitted_at timestamptz;

-- +goose Down
alter table app.students drop column school_choices_submitted_at;
