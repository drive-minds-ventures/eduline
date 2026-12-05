-- Things the dashboard keeps that Bitrix24 has no field for (D2 Korea student card):
--   key 'exam'        {"fromStage": "..."}   the university item is in the exam step (no Bitrix24 stage for it yet)
--   key 'materials'   {"<id>": true}          ticks on the university's own extra materials
--   key 'admissions'  {"<field>": "..."}      the student's admissions details (shared/admissions.ts)
--   key 'fee'         {"deferred": true, ...} the consultant went ahead before the student paid our fee
--   key 'later'       {"reason": "..."}       why the student was moved to "contact later"
CREATE TABLE IF NOT EXISTS record_extras (
  entity_type_id INTEGER NOT NULL,
  item_id INTEGER NOT NULL,
  key TEXT NOT NULL,
  value TEXT NOT NULL,
  updated_by TEXT NOT NULL,
  updated_at TEXT NOT NULL DEFAULT (datetime('now')),
  PRIMARY KEY (entity_type_id, item_id, key)
);
CREATE INDEX IF NOT EXISTS record_extras_key ON record_extras(key);

-- Per university: the order of the online application, interview and exam steps (and which it doesn't have),
-- and the extra documents it asks for. Saved when a consultant changes them, used for the next student.
CREATE TABLE IF NOT EXISTS school_prefs (
  school_key TEXT PRIMARY KEY,
  steps TEXT,
  materials TEXT,
  updated_by TEXT NOT NULL,
  updated_at TEXT NOT NULL DEFAULT (datetime('now'))
);
