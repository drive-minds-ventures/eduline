# Student upload screening

The API enqueues a document ID when an upload completes. The worker reads the
original object and runs local Poppler and Tesseract. It stores a reason code,
issue date, expiry date and check time. The OCR transcript and balance stay
in memory. Historical uploads have no result. Verifying or deleting a file
clears its warning and prevents a late worker from overwriting that decision.
When a known expiry passes after verification, the review reopens. Confirming
the file again after expiry records a new decision.

## Consultant workflow

In the team student list select **Гараар шалгах** to filter the loaded
records to students with warnings on editable cards. The number on the
filter counts students and the number on a row counts documents.
Open the student's card and select **Гараар шалгах**. The list shows each
flagged file and the reason. Open the original, check the school and visa
requirements, then use **Батлах** only when satisfied. If the file needs
replacement, leave it unverified and contact the student. The card refreshes
every 15 seconds. Only staff with record edit and app write access see OCR
fields. There are no outbound notifications or CRM stage changes.

## Rules

- Compare labeled dates against the calendar day in Ulaanbaatar. An expiry
  date is inclusive. Conflicting, impossible, ambiguous or low-confidence
  dates, future issue or test dates and reversed periods need review.
- Passports and identity cards require matching text and an explicit expiry.
  Passport applications and dates more than 20 years ahead trigger review.
  The latter is a plausibility check, not an official validity period.
  When a TD3 block beginning with P< is detected, compare the document,
  birth, expiry, optional and composite check digits and printed expiry
  ([ICAO Doc 9303 part 4](https://www.icao.int/sites/default/files/publications/DocSeries/9303_p4_cons_en.pdf)).
  Missing machine-readable lines leave the printed date check in place.
  A current expiry only clears the date warning. Staff still check identity,
  authenticity and remaining validity at travel. Family documents need review.
- Compare a single clearly labeled KRW balance with an unconditional minimum
  in a school title or the two matching CRM balance requirements. Staff confirm account holder, currency,
  statement period and conditional thresholds. No default age limit is assumed.
- Flag IELTS test dates older than two years per the
  [IELTS recommendation](https://ielts.org/organisations/ielts-for-organisations/verifying-ielts-results).
  Staff check scores and school acceptance for all language evidence.
- The D2 visa checklist displays the ten-day preparation instruction as
  a group hint. No reliable appointment date is available in the snapshot.
  Staff check that window, school-specific deadlines, supporting documents,
  signatures, seals, apostilles, photos and other visual requirements.
- Missing rules, stalled scans after ten minutes, unsupported formats,
  unreadable documents and worker tool failures require manual review.

## Local verification

Apply migrations through 00063 and run the API with its worker. The runtime image
includes wget, heif-convert, Poppler and English, Mongolian and Korean Tesseract models. For a
native worker check all three codes with `tesseract --list-langs`. Set
`TESSDATA_PREFIX` to the directory containing the models if needed.
Native fixture creation also requires cwebp, heif-enc and pdfunite.
Use isolated test storage and a test Postgres database.

```sh
cd backend
TEST_NATIVE_OCR=1 go test ./internal/modules/documents ./internal/modules/crm
```

Upload a synthetic English PDF with PASSPORT and Expiry 2000-01-01 on
separate lines. Confirm an expired warning for that file and verify it.
Check that the badge clears and a replacement starts a fresh scan.
Test JPEG, PNG, WebP and single-image HEIC up to 24 megapixels and PDFs
up to 20 pages. HEIC conversion needs writable temporary space. It uses
a private directory removed after conversion. Use a bounded temporary
filesystem and size the worker for decoder memory peaks.
The worker limits processing time to 80 seconds per file. Run document
parsers in an isolated worker with resource limits and validate accuracy
on approved representative samples before rollout.
