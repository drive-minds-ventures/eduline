-- +goose Up
-- The signed copy as one file: the contract (the PDF the student read, or the app's own text set as pages), then a
-- signature page (the drawn signatures, names, times) and an audit page (who signed what, when, from where, and
-- the hash of the text they read). Built in the background (job contract.finalize) after the student signs, and
-- again after a guardian co-signs; each build is a new object, so the first copy stays. signed_pdf_sha256 is the
-- SHA-256 of the built file, which can't carry its own hash.
alter table app.student_contracts
  add column signed_pdf_key    text,
  add column signed_pdf_sha256 text,
  add column signed_pdf_at     timestamptz;

-- +goose Down
alter table app.student_contracts
  drop column signed_pdf_key,
  drop column signed_pdf_sha256,
  drop column signed_pdf_at;
