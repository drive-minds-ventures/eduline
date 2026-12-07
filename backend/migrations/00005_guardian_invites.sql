-- +goose Up
/* ───────────── Module 2: guardian invites ─────────────
   A student adds a parent (guardian_links, status 'invited') and gets a one-time invite code to send
   them; there is no SMS sender yet. The parent signs up, then accepts with the code: the link becomes
   'active' and their account a guardian. Only a hash of the code is kept. */
alter table app.guardian_links
  add column invite_code_hash  bytea,       -- sha256 of the code; null once accepted or revoked
  add column invite_expires_at timestamptz,
  add column accepted_at       timestamptz,
  add column updated_at        timestamptz not null default now();
create unique index guardian_links_invite_idx on app.guardian_links (invite_code_hash) where invite_code_hash is not null;
create trigger guardian_links_touch before update on app.guardian_links for each row execute function app.touch_updated_at();

-- +goose Down
drop trigger guardian_links_touch on app.guardian_links;
drop index app.guardian_links_invite_idx;
alter table app.guardian_links
  drop column updated_at, drop column accepted_at, drop column invite_expires_at, drop column invite_code_hash;
