-- +goose Up
-- phone_verified_at: when the account's phone was verified by SMS. PUT /me/profile (accounts.go) keeps a verified
-- phone instead of overwriting it, and has read this column since fd14c01 (2026-12-10), but no migration made it,
-- so every profile save after sign-up failed with "column does not exist". SMS verification isn't built yet, so it
-- stays null for now. `if not exists`: a database that got the column by hand migrates cleanly too.
alter table app.accounts add column if not exists phone_verified_at timestamptz;

-- +goose Down
alter table app.accounts drop column if exists phone_verified_at;
