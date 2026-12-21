-- +goose Up
-- The registration form is already per school choice. Schools can also require
-- an existing workbook form for a particular degree. Shared forms are filled once.
create table if not exists app.school_required_forms (
  school_id uuid not null,
  degree text not null,
  form_key text not null references app.application_forms(key) on delete cascade,
  primary key (school_id, degree, form_key),
  foreign key (school_id, degree) references app.school_requirement_sets on delete cascade,
  check (form_key <> 'school_application' and left(form_key, 10) <> 'admission_')
);

-- +goose Down
drop table app.school_required_forms;
