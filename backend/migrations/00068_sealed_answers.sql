-- +goose Up
-- Identity numbers people type in our app (passport, register, residence card numbers) are kept sealed (AES-GCM, a
-- key derived from CRM_TOKEN_KEY; internal/platform/sealbox), apart from the plain answers they belong to
-- (crm/sealed_answers.go). Without the key they stay in the plain answers as before.

-- The identity fields of a university item's admissions details (app.crm_extras key 'admissions').
create table if not exists app.crm_extras_sealed (
    entity_type_id integer not null,
    item_id        bigint not null,
    sealed         bytea not null,
    updated_at     timestamptz not null default now(),
    primary key (entity_type_id, item_id)
);

-- The identity answers of a student's form (app.advisor_forms.answers).
create table if not exists app.advisor_forms_sealed (
    student_id uuid not null,
    form_key   text not null,
    sealed     bytea not null,
    updated_at timestamptz not null default now(),
    primary key (student_id, form_key),
    foreign key (student_id, form_key) references app.advisor_forms (student_id, form_key) on delete cascade
);

-- +goose Down
drop table if exists app.advisor_forms_sealed;
drop table if exists app.crm_extras_sealed;
