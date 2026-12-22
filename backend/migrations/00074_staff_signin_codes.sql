-- +goose Up
-- Staff sign in with a code sent by e-mail (STAFF_EMAIL_CODES), in place of Bitrix24 sign-in once Bitrix24 goes.
alter table app.auth_codes drop constraint if exists auth_codes_purpose_check;
alter table app.auth_codes add constraint auth_codes_purpose_check
  check (purpose in ('password_reset', 'email_verify', 'phone_verify', 'staff_signin'));

-- +goose Down
delete from app.auth_codes where purpose = 'staff_signin';
alter table app.auth_codes drop constraint if exists auth_codes_purpose_check;
alter table app.auth_codes add constraint auth_codes_purpose_check
  check (purpose in ('password_reset', 'email_verify', 'phone_verify'));
