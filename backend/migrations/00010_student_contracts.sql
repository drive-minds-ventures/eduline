-- +goose Up
-- Contracts the student signs in the app (journey step 5, "Гэрээ ба төлбөр"; Bitrix24 stage 4.1 ГЭРЭЭ).
-- Each row keeps a snapshot of exactly what was signed (title + body + its SHA-256), so the record still
-- stands when the template changes later. One live signature per student; staff void a row to ask again.
-- Nothing here is written to Bitrix24: the contract fields there belong to eduline-forms (dictionary §9).
create table app.student_contracts (
  id               uuid primary key default gen_random_uuid(),
  student_id       uuid not null references app.students (account_id) on delete cascade,
  template_version text not null,         -- e.g. "draft-2026-12"
  title            text not null,
  body             jsonb not null,        -- [{heading, paragraphs[]}] as shown to the student
  body_sha256      text not null,         -- hex SHA-256 of the canonical JSON of {title, sections}
  signer_name      text not null,         -- the full name the student typed
  signature_svg    text not null,         -- the drawn signature, a small standalone SVG
  signed_at        timestamptz not null default now(),
  ip               text,
  user_agent       text,
  bitrix_deal_id   bigint,                -- the deal the student had when signing, if any
  voided_at        timestamptz,
  voided_by        uuid references app.accounts (id)
);
create unique index student_contracts_live_idx on app.student_contracts (student_id) where voided_at is null;

-- +goose Down
drop table app.student_contracts;
