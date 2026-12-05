-- A shared view can also be shown to other teams, e.g. D4's arrival list for the Seoul team's pick-up service.
-- Comma-separated team ids; empty means only the view's own team.
ALTER TABLE saved_views ADD COLUMN audience TEXT NOT NULL DEFAULT '';
