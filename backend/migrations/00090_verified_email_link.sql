-- +goose Up
-- Signing up linked an app account to whoever has the same phone number or e-mail in the CRM, though neither was
-- proven: anyone could see another student's journey by typing their number (accounts/bitrixlink.go).

-- email_verified_at: when the account's e-mail was proven with a code (sign-up or password reset). Null for an account
-- made by an old app build, which asks for no code.
alter table app.accounts add column email_verified_at timestamptz;

-- match_contact_id: the CRM contact with the same phone (or an unproven e-mail). The account isn't linked until staff
-- say it is the same person. match_refused_at: they said it isn't, so the account gets a contact of its own.
alter table app.students add column match_contact_id bigint, add column match_refused_at timestamptz;
create index students_match_contact on app.students (match_contact_id) where match_contact_id is not null;

-- +goose Down
drop index app.students_match_contact;
alter table app.students drop column match_contact_id, drop column match_refused_at;
alter table app.accounts drop column email_verified_at;
