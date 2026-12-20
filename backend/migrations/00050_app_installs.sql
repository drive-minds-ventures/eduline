-- +goose Up
-- Which build of the phone app each account uses (X-App-Version, platform/appversion): one row per account and
-- platform, written when tokens are issued. Answers "how many students are still on a build older than X" before a
-- minimum version is raised, and shows on the dashboard's App tab. version is "1.3.0"; compare it with
-- string_to_array(version, '.')::int[].
create table if not exists app.app_installs (
    account_id uuid not null references app.accounts (id) on delete cascade,
    platform   text not null check (platform in ('ios', 'android', 'web')),
    version    text not null,
    update_id  text, -- the over-the-air update the build runs, if any
    seen_at    timestamptz not null default now(),
    primary key (account_id, platform)
);

-- +goose Down
drop table if exists app.app_installs;
