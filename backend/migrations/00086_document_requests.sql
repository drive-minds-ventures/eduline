-- +goose Up
-- A consultant asked the student for one line of their document box. The line stays at the top of the app's list
-- until a file newer than requested_at arrives (documents.go); asking again moves requested_at.
create table app.document_requests (
  student_id   uuid not null references app.accounts (id) on delete cascade,
  requirement  text not null,
  requested_by uuid references app.accounts (id) on delete set null,
  requested_at timestamptz not null default now(),
  primary key (student_id, requirement)
);

-- +goose Down
drop table app.document_requests;
