-- +goose Up
-- Documents the robots make (crm/documents_made.go): a document template filled in from an item and its contact, as
-- a PDF in storage. Staff open them from the card; a robot's to-do can link to one.
create table if not exists app.crm_documents (
    id             bigserial primary key,
    entity_type_id integer not null,
    item_id        bigint not null,
    contact_id     bigint,
    template_id    text not null,
    title          text not null,
    pdf_key        text not null,
    pdf_sha256     text not null,
    made_by        text not null default '',
    made_at        timestamptz not null default now()
);
create index if not exists crm_documents_item on app.crm_documents (entity_type_id, item_id);
create index if not exists crm_documents_contact on app.crm_documents (contact_id) where contact_id is not null;

-- +goose Down
drop table if exists app.crm_documents;
