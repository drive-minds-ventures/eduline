-- Staff who may sign in. Owners (OWNER_EMAILS) can sign in without a row and are always admins.
CREATE TABLE IF NOT EXISTS staff (
  email TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  teams TEXT NOT NULL DEFAULT '',          -- comma-separated team ids from shared/teams.ts
  role TEXT NOT NULL DEFAULT 'staff',      -- staff | accountant | manager | admin
  bitrix_user_id INTEGER,                  -- filled when the person connects Bitrix24
  active INTEGER NOT NULL DEFAULT 1,
  lang TEXT,                               -- mn | en | ko
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- Each person's Bitrix24 sign-in (OAuth), encrypted with TOKEN_KEY.
CREATE TABLE IF NOT EXISTS bitrix_tokens (
  email TEXT PRIMARY KEY,
  bitrix_user_id INTEGER NOT NULL,
  access_sealed TEXT NOT NULL,
  refresh_sealed TEXT NOT NULL,
  expires_at INTEGER NOT NULL,             -- epoch seconds
  refreshed_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- Who did what. Never edited from the app.
CREATE TABLE IF NOT EXISTS audit_log (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  at TEXT NOT NULL DEFAULT (datetime('now')),
  actor_email TEXT NOT NULL,
  actor_name TEXT NOT NULL,
  view_as TEXT,                            -- set when an admin acted while viewing as someone else
  action TEXT NOT NULL,                    -- update | stage | create | delete | test.create | test.cleanup | staff.* ...
  entity_type_id INTEGER,
  item_id INTEGER,
  title TEXT,
  changes TEXT,                            -- JSON [{code,label,before,after}]
  via TEXT,                                -- person | webhook
  ok INTEGER NOT NULL DEFAULT 1,
  error TEXT
);
CREATE INDEX IF NOT EXISTS audit_item ON audit_log(entity_type_id, item_id);
CREATE INDEX IF NOT EXISTS audit_actor ON audit_log(actor_email, at);

-- Test students made from Admin → Test students, so they can be found and removed.
CREATE TABLE IF NOT EXISTS test_records (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  created_by TEXT NOT NULL,
  created_at TEXT NOT NULL DEFAULT (datetime('now')),
  entity_type_id INTEGER NOT NULL,
  item_id INTEGER NOT NULL,
  contact_id INTEGER,
  title TEXT NOT NULL,
  removed_at TEXT
);

-- Saved filters and columns (Advanced mode).
CREATE TABLE IF NOT EXISTS saved_views (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  owner_email TEXT NOT NULL,
  team TEXT,
  name TEXT NOT NULL,
  config TEXT NOT NULL,
  shared INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL DEFAULT (datetime('now'))
);

-- Last time Bitrix24 told us a record changed (outbound events).
CREATE TABLE IF NOT EXISTS record_changes (
  entity_type_id INTEGER NOT NULL,
  item_id INTEGER NOT NULL,
  event TEXT NOT NULL,
  at TEXT NOT NULL DEFAULT (datetime('now')),
  PRIMARY KEY (entity_type_id, item_id)
);
