-- +goose Up
-- The staff's own chat (modules/teamchat): groups staff make and name, one chat per team, and one-to-one chats.
-- Kept in its own tables, apart from app.conversations (students), so nothing the student app reads can reach it.

create table app.team_chats (
    id              uuid primary key default gen_random_uuid(),
    kind            text not null check (kind in ('group', 'team', 'direct')),
    title           text not null default '',  -- groups only; a team chat is named after its team, a direct one after the other person
    team            text unique,               -- kind team: its people are whoever is in the team now (staff_members.teams)
    direct_key      text unique,               -- kind direct: both account ids in order, so two people share one chat
    owner_id        uuid references app.accounts (id) on delete set null, -- who made the group, or took it over when they left
    created_at      timestamptz not null default now(),
    last_message_at timestamptz,
    closed_at       timestamptz,               -- a closed group is hidden from everyone; its messages stay
    check ((kind = 'team') = (team is not null)),
    check ((kind = 'direct') = (direct_key is not null))
);

-- Who is in a group or a direct chat. Team chats have no rows here.
create table app.team_chat_members (
    chat_id    uuid not null references app.team_chats (id) on delete cascade,
    account_id uuid not null references app.accounts (id) on delete cascade,
    added_by   uuid references app.accounts (id) on delete set null,
    created_at timestamptz not null default now(),
    primary key (chat_id, account_id)
);
create index team_chat_members_account on app.team_chat_members (account_id);

create table app.team_chat_messages (
    id                bigserial primary key,
    chat_id           uuid not null references app.team_chats (id) on delete cascade,
    sender_id         uuid references app.accounts (id) on delete set null,
    body              text not null default '',
    file              jsonb,  -- {id, name, mime, size}
    event             jsonb,  -- a line the chat wrote itself: {type, title, ids, names} (created, added, removed, left, renamed)
    reply_to          bigint references app.team_chat_messages (id) on delete set null,
    client_message_id text,
    created_at        timestamptz not null default now(),
    edited_at         timestamptz,
    deleted_at        timestamptz -- body and file are emptied too
);
create index team_chat_messages_chat on app.team_chat_messages (chat_id, id desc);
create index team_chat_messages_reply on app.team_chat_messages (reply_to) where reply_to is not null;
create unique index team_chat_messages_client on app.team_chat_messages (chat_id, sender_id, client_message_id)
    where client_message_id is not null;

-- What each person set for a chat, and how far they have read.
create table app.team_chat_prefs (
    chat_id      uuid not null references app.team_chats (id) on delete cascade,
    account_id   uuid not null references app.accounts (id) on delete cascade,
    last_read_id bigint not null default 0,
    muted        boolean not null default false,
    pinned       boolean not null default false,
    primary key (chat_id, account_id)
);

-- The one definition of who is in a chat: active staff only, by team or by name.
create view app.team_chat_people as
select c.id as chat_id, s.account_id
from app.team_chats c
join app.staff_members s on s.active and case when c.kind = 'team' then c.team = any (s.teams)
    else exists (select 1 from app.team_chat_members m where m.chat_id = c.id and m.account_id = s.account_id) end
join app.accounts a on a.id = s.account_id and a.kind = 'staff' and a.deleted_at is null
where c.closed_at is null;

-- +goose Down
drop view app.team_chat_people;
drop table app.team_chat_prefs;
drop table app.team_chat_messages;
drop table app.team_chat_members;
drop table app.team_chats;
