-- +goose Up
-- Facebook Messenger and Instagram Direct, answered in the customer centre (modules/social).

-- A Facebook page and the Instagram account linked to it, connected by an admin in Settings.
create table app.social_pages (
    id             uuid primary key default gen_random_uuid(),
    page_id        text not null unique,                    -- Meta's number for the page
    name           text not null,
    ig_id          text unique,                             -- the linked Instagram account; null = none
    ig_name        text not null default '',
    side           text not null check (side in ('mn', 'kr')),
    -- Where the customer centre's list gets this page's people: Bitrix24's open line (as before) or the page itself.
    -- One of the two, so nobody is in the list twice.
    chats_from     text not null default 'bitrix' check (chats_from in ('bitrix', 'direct')),
    direct_since   timestamptz,
    bitrix_sources text[] not null default '{}',            -- SOURCE_ID of the open lines that bring the same chats
    human_agent    boolean not null default false,          -- Meta approved "Human Agent": 7 days to answer, not 24 hours
    token_sealed   bytea,                                   -- sealed with CRM_TOKEN_KEY; null = disconnected
    token_ends_at  timestamptz,
    status         text not null default 'ok' check (status in ('ok', 'expired', 'error', 'off')),
    problem        text not null default '',
    checked_at     timestamptz,
    last_event_at  timestamptz,                             -- the last thing Meta told us about this page
    connected_by   uuid references app.accounts (id) on delete set null,
    created_at     timestamptz not null default now(),
    updated_at     timestamptz not null default now(),
    check ((chats_from = 'direct') = (direct_since is not null))
);
create trigger social_pages_touch before update on app.social_pages for each row execute function app.touch_updated_at();

-- One person's chat with one page. In app.customer_intakes its deal_id is the thread's number below zero: who picked the
-- person up and the answers are kept there, as for a Bitrix24 deal (crm/customers_social.go).
create table app.social_threads (
    id              bigserial primary key,
    page            uuid not null references app.social_pages (id),
    channel         text not null check (channel in ('facebook', 'instagram')),
    person_id       text not null,                          -- Meta's number for the person, only good for this page
    name            text not null default '',
    username        text not null default '',               -- Instagram
    name_checked_at timestamptz,
    contact_id      bigint,                                 -- their card, once handed over or recognised by a person
    deal_id         bigint,
    waiting_since   timestamptz,                            -- in the customer centre since; null = not there
    last_in_at      timestamptz,                            -- by Meta's clock: the reply window is counted from it
    last_out_at     timestamptz,
    last_text       text not null default '',
    last_at         timestamptz not null default now(),
    seen_at         timestamptz,                            -- read by whoever answers them
    created_at      timestamptz not null default now(),
    unique (page, channel, person_id)
);
create index social_threads_waiting on app.social_threads (waiting_since) where waiting_since is not null;
create index social_threads_contact on app.social_threads (contact_id) where contact_id is not null;
create index social_threads_last on app.social_threads (last_at);

create table app.social_messages (
    id          bigserial primary key,
    thread_id   bigint not null references app.social_threads (id) on delete cascade,
    mid         text unique,                                -- Meta's number; null until a reply of ours is accepted
    from_person boolean not null,
    origin      text not null default 'person' check (origin in ('person', 'dashboard', 'elsewhere')), -- elsewhere: Bitrix24, the page's own inbox
    sender_id   uuid references app.accounts (id) on delete set null,
    client_id   text,                                       -- the browser's number for a reply: pressing twice sends once
    body        text not null default '',
    attachments jsonb not null default '[]',                -- [{id, name, mime, size, state, kind}]; url only while it is being copied
    status      text not null default 'received' check (status in ('received', 'sending', 'sent', 'failed', 'unknown')),
    problem     text not null default '',
    deleted     boolean not null default false,             -- the person took it back
    sent_at     timestamptz not null,
    created_at  timestamptz not null default now(),
    unique (thread_id, client_id)
);
create index social_messages_thread on app.social_messages (thread_id, sent_at desc, id desc);

-- What Meta sent, until a job has read it (then it goes). Kept apart from app.jobs, whose rows stay for a week.
create table app.social_events (
    id         bigserial primary key,
    body       text not null,
    created_at timestamptz not null default now()
);

-- +goose Down
drop table app.social_events;
drop table app.social_messages;
delete from app.customer_intakes where deal_id < 0;
drop table app.social_threads;
drop table app.social_pages;
