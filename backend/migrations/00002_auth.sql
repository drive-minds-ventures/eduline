-- +goose Up
-- Our own auth (replaces Supabase Auth). Passwords: bcrypt. Refresh tokens and one-time codes are stored
-- only as SHA-256 hashes, so a database leak doesn't hand out sessions.

-- One live account per e-mail (case-insensitive).
drop index if exists app.accounts_email_idx;
create unique index accounts_email_key on app.accounts (lower(email)) where deleted_at is null;

create table app.credentials (
  account_id    uuid primary key references app.accounts (id) on delete cascade,
  password_hash text not null,
  updated_at    timestamptz not null default now()
);

create table app.refresh_tokens (
  id          uuid primary key default gen_random_uuid(),
  account_id  uuid not null references app.accounts (id) on delete cascade,
  family      uuid not null, -- all rotations of one sign-in; reuse of a revoked token revokes the family
  token_hash  bytea not null unique,
  expires_at  timestamptz not null,
  revoked_at  timestamptz,
  user_agent  text,
  created_at  timestamptz not null default now()
);
create index refresh_tokens_account_idx on app.refresh_tokens (account_id);

create table app.auth_codes (
  id          bigserial primary key,
  account_id  uuid not null references app.accounts (id) on delete cascade,
  purpose     text not null check (purpose in ('password_reset', 'email_verify', 'phone_verify')),
  code_hash   bytea not null,
  attempts    int not null default 0,
  expires_at  timestamptz not null,
  used_at     timestamptz,
  created_at  timestamptz not null default now()
);
create index auth_codes_lookup_idx on app.auth_codes (account_id, purpose, created_at desc);

-- +goose Down
drop table app.auth_codes;
drop table app.refresh_tokens;
drop table app.credentials;
drop index app.accounts_email_key;
create index accounts_email_idx on app.accounts (lower(email));
