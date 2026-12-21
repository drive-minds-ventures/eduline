-- +goose Up
alter table app.student_documents
 add column ocr_reason text,
 add column ocr_issued_on date,
 add column ocr_expires_on date,
 add column ocr_checked_at timestamptz;

create view app.document_ocr_reviews as
select id, student_id, requirement, label, filename, content_type, size_bytes, uploaded_at,
 verified_at is not null as verified, ocr_issued_on, ocr_expires_on,
 case when verified_at is not null then null
      when ocr_reason='pending' and uploaded_at < now()-interval '10 minutes' then 'delayed'
      when ocr_reason='date_ok' and ocr_expires_on < (now() at time zone 'Asia/Ulaanbaatar')::date then 'expired'
      else ocr_reason end as reason
from app.student_documents where status='uploaded' and deleted_at is null;

-- +goose Down
drop view app.document_ocr_reviews;
alter table app.student_documents drop column ocr_reason, drop column ocr_issued_on,
 drop column ocr_expires_on, drop column ocr_checked_at;
