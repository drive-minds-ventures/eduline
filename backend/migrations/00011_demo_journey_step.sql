-- +goose Up
-- Test accounts at a given journey step (`eduline seed-demo`: test.<group>.<step>@example.com). The real
-- journey step will come from Bitrix24; until then the app keeps it locally, which starts every sign-in at
-- step 2. Only seed-demo sets this (it refuses to run in prod); null for every real student.
alter table app.students add column demo_journey_step smallint check (demo_journey_step between 2 and 5);

-- +goose Down
alter table app.students drop column demo_journey_step;
