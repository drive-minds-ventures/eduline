-- +goose Up
-- A guardian co-signs their child's contract (contract §8, students under 18). The child signs first; the
-- guardian then reads the exact copy the child signed (student_contracts.body) and signs it, so both
-- signatures stand on the same text (body_sha256 is checked). One co-signature per contract. When staff void
-- the child's contract, this row goes with it (voided rows are never live again).
create table app.guardian_contract_signatures (
  id             uuid primary key default gen_random_uuid(),
  contract_id    uuid not null unique references app.student_contracts (id) on delete cascade,
  guardian_id    uuid not null references app.accounts (id),
  relation       text not null,          -- guardian_links.relation when signing: mother, father, other
  signer_name    text not null,          -- the full name the guardian typed
  signature_svg  text not null,          -- the drawn signature, a small standalone SVG
  body_sha256    text not null,          -- the hash of the text the guardian read (= the contract's)
  signed_at      timestamptz not null default now(),
  ip             text,
  user_agent     text
);

-- +goose Down
drop table app.guardian_contract_signatures;
