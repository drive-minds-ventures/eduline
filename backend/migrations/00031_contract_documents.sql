-- +goose Up
-- A contract can be the document Bitrix24 generated for the deal (stage 4.1 robot, template 53 for Seoul), not
-- the app's own text (template_version bitrix-<document id>): body_sha256 is the SHA-256 of the PDF the student was
-- shown, document_url the document's public link in Bitrix24 if it was shared (for staff), pdf_key the copy of the
-- PDF kept in storage when the student signed. body stays '[]' for these.
alter table app.student_contracts
  add column document_url text,
  add column pdf_key      text;

-- +goose Down
alter table app.student_contracts
  drop column document_url,
  drop column pdf_key;
