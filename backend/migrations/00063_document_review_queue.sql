-- +goose Up
-- Reopen a review only when expiry occurred after the last staff decision.
create or replace view app.document_ocr_reviews as
select id, student_id, requirement, label, filename, content_type, size_bytes, uploaded_at,
 verified_at is not null and not stale as verified, ocr_issued_on, ocr_expires_on,
 case when stale then 'expired'
      when verified_at is not null then null
      when ocr_reason='pending' and uploaded_at < now()-interval '10 minutes' then 'delayed'
      when ocr_reason='date_ok' and ocr_expires_on < (now() at time zone 'Asia/Ulaanbaatar')::date then 'expired'
      else ocr_reason end as reason,
 stale
from (
 select d.*, coalesce(ocr_expires_on >= (verified_at at time zone 'Asia/Ulaanbaatar')::date
   and ocr_expires_on < (now() at time zone 'Asia/Ulaanbaatar')::date, false) as stale
 from app.student_documents d where status='uploaded' and deleted_at is null
) active;

create view app.document_review_counts as
 select student_id, count(*) as review_count from app.document_ocr_reviews
 where reason not in ('date_ok','pending') group by student_id;

-- +goose Down
drop view app.document_review_counts;
drop view app.document_ocr_reviews;
create view app.document_ocr_reviews as
select id, student_id, requirement, label, filename, content_type, size_bytes, uploaded_at,
 verified_at is not null as verified, ocr_issued_on, ocr_expires_on,
 case when verified_at is not null then null
      when ocr_reason='pending' and uploaded_at < now()-interval '10 minutes' then 'delayed'
      when ocr_reason='date_ok' and ocr_expires_on < (now() at time zone 'Asia/Ulaanbaatar')::date then 'expired'
      else ocr_reason end as reason
from app.student_documents where status='uploaded' and deleted_at is null;
