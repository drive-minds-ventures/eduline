# Student upload screening

The API enqueues a document ID when an upload completes. The worker reads the
original object and runs local Poppler and Tesseract. It stores a reason code,
issue date, expiry date and check time. Failed storage reads retry with backoff.
An upload still pending after ten minutes requires review.
Blank pages are skipped if another page contains text.
The OCR transcript and balance stay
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

## Dedicated worker

Build both targets from the repository root with BuildKit.

```sh
docker build -f backend/Dockerfile --target ocr -t eduline-ocr .
docker build -f backend/Dockerfile -t eduline-api .
```

The default API image serves the dashboard. Only the OCR target installs
the document tools and language models. Its entrypoint runs one scan at a
time as UID 10001, with one Postgres connection and an optional private metrics port.
Provide DATABASE_URL, S3_ENDPOINT, S3_BUCKET, S3_REGION, S3_USE_SSL,
S3_ACCESS_KEY and S3_SECRET_KEY for the same database and object store.
Give the worker read access to the existing upload objects. It does not
create buckets or need JWT, Bitrix, mail or push credentials.

Apply migrations through 00063 before starting the worker. Replace all
old general workers and API instances that claim jobs without filtering
by kind. The API and general workers now skip document.ocr jobs, even
with WORKER_INLINE=true. The OCR process ignores every other job.
With no OCR process, uploads stay queued and the dashboard flags pending
scans after ten minutes. Start one replica to limit total concurrency.

GOMAXPROCS=1 and OMP_THREAD_LIMIT=1 keep Go and Tesseract parallelism low.
GOMEMLIMIT=96MiB is a soft Go heap/runtime target. Native decoders,
Tesseract and temporary files consume additional memory. Check large
scans under load before deploying with these limits.
Allow time for worker shutdown. An interrupted scan may be retried.
`compose.yaml` and `compose.prod.yaml` each define the full `ocr` service.
Production uses only `COMPOSE_FILE=compose.prod.yaml`. See the [Grafana Cloud rollout](../deploy/prod/README.md#grafana-cloud-rollout) before upgrading. The worker waits for the backend
health check at startup and runs independently afterwards.
It has a read-only root filesystem, a 64 MiB temporary filesystem, a one-CPU
quota and a 512 MiB container memory limit. Verify these limits with real
uploads before rollout. A backend-only deploy does not rebuild the worker.

Local Compose uses the local database and S3 service. Production defaults
to the API database and bucket credentials. For restricted access, set
`OCR_DATABASE_URL` and the pair `OCR_S3_ACCESS_KEY`, `OCR_S3_SECRET_KEY`.
The worker needs object reads, queue claims and updates, document reads
and updates, and audit inserts. No API secrets or host ports are required.

The worker itself never migrates the database. Starting the entire stack
or starting OCR with its dependencies can start the API, which has
`MIGRATE_ON_START=true`. For configuration-only checks, use
`docker compose config --quiet` without starting any services.

## Local verification

Run the API and the dedicated OCR worker with the same test storage. The OCR
image includes heif-convert, Poppler and English, Mongolian and Korean models. For a
native worker check all three codes with `tesseract --list-langs`. Set
`TESSDATA_PREFIX` to the directory containing the models if needed.
Native fixture creation also requires cwebp, heif-enc and pdfunite.
Use isolated test storage and a test Postgres database.

```sh
cd backend
TEST_NATIVE_OCR=1 go test ./internal/modules/documents ./internal/modules/crm ./internal/platform/jobs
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

## Grafana operations

The API's existing private metrics listener reports ready OCR jobs and flagged
documents using the same database view as the consultant queue. Mobile adoption
counts each active student once using their latest mobile sign-in or token
refresh over 30 days. It excludes web sessions and deleted accounts.
The top 20 versions per platform are shown separately. These totals describe
current database state, independent of the dashboard time selector.

For the separate worker set METRICS_ADDR=:9091 on the private monitoring
network. Prometheus expects the service name ocr at port 9091. Do not expose
this port publicly. Use a private cgroup v2 namespace for CPU and memory
metrics. The worker reads cpu.stat and memory.current so native tools count
toward usage. No host mounts or Docker socket are needed.

Scan time includes download and decoding, excluding queue wait. Readability
and failure percentages cover attempts in the selected Grafana interval.
A readable expired passport still requires staff review. An idle worker
has no percentage until scans occur. Missing telemetry is never filled with
zero. After deploying the API and OCR images, regenerate the Prometheus
Cloud configuration with deploy/prod/prepare-grafana-cloud.sh using the
migrated stack's write endpoint and metrics instance ID. Reload Prometheus
and verify up{job="ocr",environment="production"} and the eduline_ocr_ series.
