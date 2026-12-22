-- +goose Up
-- The registration forms (Үндсэн анги, Сөүл салбар, Хэлний бэлтгэл) now served by our API (crm/forms.go) in place of
-- eduline-forms. A form saves the contact and deal here first, with our own numbers, and Bitrix24 gets them after.

-- Personal links: a deal's own form link (Bitrix24's robots 237/407 asked eduline-forms for one). The token is the key.
create table if not exists app.form_links (
    token      text primary key,           -- random, 32 bytes base64url
    form       text not null,
    deal_id    bigint not null,
    contact_id bigint,
    issued_at  timestamptz not null default now(),
    expires_at timestamptz not null
);
create index if not exists form_links_deal on app.form_links (deal_id, issued_at desc);

-- Consultants with their own form links: /v1/forms/<form>/<code>.<tag>. A new deal from one is theirs. A new tag
-- (rotate) retires the old links; an inactive consultant's links still work for students but assign nobody.
create table if not exists app.form_consultants (
    code           text primary key check (code ~ '^[a-z0-9][a-z0-9-]{1,39}$'),
    name           text not null,
    bitrix_user_id bigint not null,
    forms          text[] not null default '{}',
    active         boolean not null default true,
    tag            text not null,          -- 16 hex characters
    created_at     timestamptz not null default now(),
    updated_at     timestamptz not null default now()
);

-- Who sent which form (no answers: they are on the contact and deal).
create table if not exists app.form_submissions (
    id         bigserial primary key,
    form       text not null,
    deal_id    bigint not null,
    contact_id bigint not null,
    action     text not null check (action in ('created', 'updated')),
    via        text not null default '',
    consultant text,
    created_at timestamptz not null default now()
);
create index if not exists form_submissions_deal on app.form_submissions (deal_id);

-- eduline-forms' roster (src/consultants.js, Dec 2026). New tags: links from eduline-forms don't carry over.
insert into app.form_consultants (code, name, bitrix_user_id, forms, tag) values
    ('undrakh', 'Ундрах Гантулга', 45, '{seoul}', substr(md5(random()::text || clock_timestamp()::text), 1, 16)),
    ('erdenetulga', 'Эрдэнэтулга Галсанжигмэд', 15241, '{seoul}', substr(md5(random()::text || clock_timestamp()::text), 1, 16)),
    ('khuslen', 'Хүслэн Гансүх', 1233, '{seoul}', substr(md5(random()::text || clock_timestamp()::text), 1, 16)),
    ('namuunaa', 'Намуунаа Сүхбаатар', 1231, '{seoul}', substr(md5(random()::text || clock_timestamp()::text), 1, 16)),
    ('duurenbileg', 'Дүүрэнбилэг Доржрагчаа', 43, '{seoul}', substr(md5(random()::text || clock_timestamp()::text), 1, 16)),
    ('tumendelger', 'Түмэндэлгэр Лхагважав', 35, '{undsen}', substr(md5(random()::text || clock_timestamp()::text), 1, 16)),
    ('purevkhishig', 'Пүрэвхишиг Сүрэнжав', 39, '{undsen}', substr(md5(random()::text || clock_timestamp()::text), 1, 16)),
    ('duurenjargal', 'Дүүрэнжаргал Доржрагчаа', 71, '{undsen}', substr(md5(random()::text || clock_timestamp()::text), 1, 16))
on conflict (code) do nothing;

-- +goose Down
drop table if exists app.form_submissions;
drop table if exists app.form_consultants;
drop table if exists app.form_links;
