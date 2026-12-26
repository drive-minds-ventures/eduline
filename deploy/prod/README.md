# Production server

One server runs the API, Postgres and the student app's web export behind Caddy (`compose.prod.yaml`). Files live in the object storage
(`S3_*`). The app's landing page (`app.eduline.mn`, `apps/landing-page`) is served from here too; the company website is on
Bitrix24 Sites (`https://eduline.bitrix24.site`), and `eduline.mn` redirects there. Deploys happen only by hand.

| Address | What |
|---|---|
| `https://api.eduline.mn` | The API: the mobile app (`EXPO_PUBLIC_API_URL`), Bitrix24's outbound events, `/docs` |
| `https://staff.eduline.mn` | Staff dashboard (served by the API at `/admin`; staff sign in with Bitrix24) |
| `https://student.eduline.mn` | The student app in a browser (Expo web export, calls `api.eduline.mn`) |
| `https://eduline.mn` | Redirects (302) to the company website, `https://eduline.bitrix24.site` (`SITE_DOMAIN`, `SITE_URL`) |
| `https://app.eduline.mn` | The app's landing page, `/privacy` and `/support` (the App Store's privacy and support URLs). Static files from `apps/landing-page`, mounted into Caddy: a `git pull` publishes a change |

```
api.eduline.mn     ──┐                         ┌──► backend :8080 ──► db
staff.eduline.mn   ──┼──► Caddy :80/:443 ──────┤    (/admin on api.* redirects to staff.*)
student.eduline.mn ──┤    (HTTPS, all four)    └──► the app's web export (static, in the Caddy image)
app.eduline.mn     ──┘                         └──► apps/landing-page (static, mounted)
```

Only ports 22, 80 and 443 are open externally. Postgres and Prometheus publish only on host loopback.

## First time

1. **DNS:** A records `api`, `staff`, `student`, `app` and the bare `eduline.mn` pointing at the server, TTL 300. Caddy needs them, and port 80,
   to get the certificates.
2. **Code:** a read-only deploy key on the server (`ssh-keygen -t ed25519 -f ~/.ssh/github_eduline -N ''`), its `.pub`
   added at GitHub → repo → Settings → Deploy keys, then
   `GIT_SSH_COMMAND='ssh -i ~/.ssh/github_eduline' git clone git@github.com:drive-minds-ventures/eduline.git ~/eduline`
   and `git -C ~/eduline config core.sshCommand 'ssh -i ~/.ssh/github_eduline'`.
3. `cd ~/eduline && deploy/prod/setup.sh`: Docker, firewall, `.env` with generated secrets, nightly backups.
   Log out and in again (docker group).
4. **Fill in `.env`:** `ACME_EMAIL`, Bitrix24 (`BITRIX_WEBHOOK_URL`, `BITRIX_APP_TOKEN`, `BITRIX_CLIENT_ID`/`SECRET`)
   and object storage (`S3_*`). `env.example` explains each one.
5. **Bitrix24:**
   - The staff sign-in application: a server local application, "script only", scopes crm, user, task, lists.
     Handler path `https://staff.eduline.mn/v1/auth/staff/bitrix/callback`, initial installation path
     `https://staff.eduline.mn/bitrix/install`. Bitrix24 can only finish installing it once the server is up: open
     the app in Bitrix24 again after the first deploy.
   - The outbound webhook goes to `https://api.eduline.mn/webhooks/bitrix`.
6. **Object storage:** the bucket needs CORS for `https://staff.eduline.mn` and `https://student.eduline.mn` (PUT and
   GET), because the browsers upload straight to signed links. The phones don't need it.
7. `deploy/prod/deploy.sh`, then check `https://api.eduline.mn/readyz` → `{"ok":true,"bitrix":true}`.
8. **The app:** `EXPO_PUBLIC_API_URL=https://api.eduline.mn` in the EAS production environment, then a new build.
9. **Staff:** nothing to add by hand. Sign in at `https://<STAFF_DOMAIN>` with Bitrix24: a portal employee is added
   on their first sign-in, a Bitrix24 portal administrator as admin, everyone else as viewer with no teams (an admin
   then sets roles and teams under Тохиргоо → Ажилтнууд). Extranet users are refused; a deactivated person stays out.
10. **SSH:** once you can log in with your key, turn off password logins:
   `sudo sed -i 's/^#\?PasswordAuthentication.*/PasswordAuthentication no/' /etc/ssh/sshd_config && sudo systemctl reload ssh`.
   Check `/etc/ssh/sshd_config.d/` too: a file there can switch it back on.

**Test students** (optional): `docker compose exec backend /eduline seed-test-students` creates the app's test
accounts (`test.academy@example.com`, `test.<group>.<step>@example.com`, password `demo1234`, the ones the app's login
screen lists). Only students: no staff, posts or training data. They are never linked to Bitrix24. Safe to re-run.

**Stamp and signature on the contracts:** once, from a company contract (`.docx`) that has both pictures in it, copied to
the server: `docker compose exec -T backend /eduline contract-seal < contract.docx`, then delete the copy. Contracts made
after that have them. Run it again with a new file to change them. Never put that file in the repository: it is public.

## Every deploy

```bash
cd ~/eduline
git pull --ff-only origin main
deploy/prod/deploy.sh              # origin/main
deploy/prod/deploy.sh v1.2.0       # a tag or commit
deploy/prod/deploy.sh HEAD backend # only the API and the staff dashboard it serves
```

It backs up the database, checks out the ref, then rebuilds and restarts what changed and waits until all is healthy.
Use the backend-only form when the release does not change other services. The API runs new migrations on start.
The backend-only form also updates `topdf`, the small service that turns the Word contracts into PDFs. **The release that
adds `topdf` needs the full form once** (without `backend`): the API can't make a contract while it isn't running.
A failed build leaves the old containers running. `.git/eduline-deploys`
lists what was deployed when.

### The order of a release

The step-by-step list to tick off is `docs/RELEASE_CHECKLIST.md`.

1. **Server first.** Merge, deploy, and let the smoke check pass (below). The new server must serve the app builds
   that are already on phones: CI checks that on every PR (root `AGENTS.md`, "Old app versions").
2. **Then the app**, if the release has one: build, send to the stores, and once it is live set
   `APP_LATEST_VERSION_*` ("App versions" below). Never send a build that needs a route production doesn't have.
3. **Mark what shipped.** Tag the commit a store build was made from as `app-v<version>` (`git tag app-v1.3.0 <commit> &&
   git push origin app-v1.3.0`) and copy its contract to `backend/api/released/<version>.yaml`
   (`backend/api/released/README.md`). From then on CI protects that build.

### Smoke check

`deploy.sh` ends by running `deploy/prod/smoke.sh`: it calls the API the way the oldest supported app build does
(its version headers included) and fails if the server is down or tells that build to update. Run it by hand any
time, also against another server: `deploy/prod/smoke.sh https://api.eduline.mn`.

To make it sign in as well (profile, journey, document box, token refresh, sign out), give it a test student in
`.env`: `SMOKE_EMAIL` and `SMOKE_PASSWORD`, e.g. `test.higher@example.com` from `seed-test-students`. Without
them it says which checks it skipped. It writes nothing except that one sign-in.

### Going back

When a deploy misbehaves (the smoke check fails, errors climb in Grafana, staff report it), go back first and
find the cause after:

```bash
deploy/prod/deploy.sh previous backend   # the commit that ran before this one (from .git/eduline-deploys)
deploy/prod/deploy.sh <commit or tag>    # or name it
```

Run `previous` again to go back one more: a deploy you went back from is skipped, so it never returns to the bad
one. A version older than the smoke check has no `smoke.sh`; `deploy.sh` says so and checks nothing, so look at it
yourself.

- **The database is not rolled back, and doesn't need to be.** The older server starts on the newer database:
  it ignores migrations it doesn't know. That only holds while migrations *add* (a table, a nullable column) and
  remove in a later release, which is the rule. If the bad release had a migration that removed or rewrote
  something, going back needs the backup `deploy.sh` took just before it ("Day to day", restoring): everything
  written since is lost, so decide that with the team.
- **Going back past migration 00105 (December 2026)** needs one correction before anyone calculates payroll. The older
  server reads the overtime rate from each pay rule, where the newer one left 0 ("the company's setting"), and would
  pay overtime at the plain wage instead of 1.5 times:

  ```sql
  update app.fin_pay_rules set rule = jsonb_set(rule, '{overtimeMultiplier}', '1.5') where rule ->> 'overtimeMultiplier' = '0';
  ```

  Before the newer server runs again, put 0 back where this set 1.5, so those people follow the setting.
- **Phones are not rolled back.** A store build stays where it is, so the older server must serve it: the app's
  routes ignore request fields they don't know, for exactly this case. If the newest build can't work with the
  older server at all, fix forward instead.
- **A bad app build** can't be recalled either. If only JavaScript is wrong, send an over-the-air update
  (`apps/student/AGENTS.md`, "Over-the-air updates"). Otherwise send a fixed build for review and, if the bad one
  loses data or can't be used, raise `APP_MIN_VERSION_*` to the fixed one once it is live.

## App versions

The server and the dashboard deploy together; the phone app doesn't. A build stays on a student's phone until they
update it, so the server must keep working with older builds (the rules are in the root `AGENTS.md`, "Old app
versions"). **Deploy the server first, then send the app build to the stores**: never the other way round.

Every app request says which build made it. Two settings per platform in `.env` decide what an older build sees:

| Setting | Effect on a build below it |
|---|---|
| `APP_LATEST_VERSION_IOS` / `_ANDROID` | "An update is available" on the home screen, with a button to the store. Everything still works. |
| `APP_MIN_VERSION_IOS` / `_ANDROID` | A full-screen "update the app". Nothing else works until they update. Needs `APP_STORE_URL_*`. |

- **When a new build is live in a store:** set `APP_LATEST_VERSION_*` to it and `deploy/prod/deploy.sh HEAD backend`.
- **One month later:** raise `APP_MIN_VERSION_*` to it, after checking how many students that would stop:

  ```bash
  docker compose exec db psql -U eduline -c "select platform, version, count(*) from app.app_installs
    where seen_at > now() - interval '30 days' group by 1, 2 order by 1, string_to_array(version, '.')::int[]"
  ```

  The same numbers are in Prometheus as `eduline_app_requests_total{platform, version}`.
- **To take a minimum back** (a store pulled the new build, say): empty the setting and deploy the backend again.
  It takes effect at once; no app release is needed.

Builds made before the app sent its version are counted as `none` and are never refused.

## Server telemetry

The production Compose stack defines Prometheus and Node Exporter. Prometheus scrapes the API on the private
Compose network and stores up to 15 days of samples, with a 1 GiB retention threshold for blocks. The active
write-ahead log and head can temporarily take additional space. API metrics include HTTP duration and status
by route template, Go runtime and process stats, database pool usage and connectivity, and chat fanout
readiness. Host metrics cover CPU, load, memory and filesystems. Labels omit request URLs, identifiers,
query strings, headers and payloads. Grafana Cloud hosts the dashboards and stores a selected set of metrics.
The phone app and API send scrubbed exceptions separately through Sentry.

### Student and guardian signup email

Before releasing the updated student app, set `MAIL_DRIVER=resend`, `MAIL_FROM` (a sender on a verified
domain), and `RESEND_API_KEY` in the server's private environment. Use a sending-only key restricted to
the verified domain, separate from test credentials. For Compose, keep the root `.env` readable only
by its owner (`chmod 600 .env`). Use `docker compose config --quiet` for validation. The full rendered
config can expose secrets. Never put the key in Expo, the student app's tracked `.env`, or build arguments.
Authentication codes use `MAIL_AUTH_FROM` (default `Eduline <noreply@contact.eduline.mn>`).
Other messages continue using `MAIL_FROM`. Verify both sender domains when they differ. Deploy the API first. Production rejects signup code requests when delivery is
disabled. Local development with the log driver prints codes to the private API log.

New builds request a six-digit code at `/v1/auth/signup/code` and create the account through
`/v1/auth/signup/verify`. Codes expire after ten minutes or five failed attempts. Requests are limited to
one per minute and five per hour per address. This cache assumes one API process. Restarts clear pending
codes and limits. Use a shared store before scaling out. Existing accounts sign in as before.
Parents first check the code from the student profile at `/v1/auth/signup/invite` without consuming it. Guardian signup includes `guardianInvite` in both requests. The API checks it before sending email and redeems it in the account creation transaction. Existing accounts accept invitations after login.

Password resets use a separate 15-minute code. Only the latest code works. The updated app requests
`reportStatus` on `/v1/auth/password/forgot` to distinguish an unknown email from a delivery error.
This lets unauthenticated callers check whether an email is registered. Older builds still get the
generic response. Monitor request rates and keep the public auth rate limiter enabled.

The legacy `/v1/auth/signup` remains public for installed builds, so email ownership is not guaranteed
for every account. Do not grant privileges based on a signup email alone.

### Grafana Cloud rollout

1. In Grafana Cloud, open the stack's Prometheus metrics connection settings. Copy the remote-write URL and
   metrics instance ID. Create a stack-scoped access policy token with `metrics:write`.
2. From the production checkout for the release, generate the config with the URL and instance ID:

   ```bash
   bash deploy/prod/prepare-grafana-cloud.sh https://prometheus-REGION.grafana.net/api/prom/push METRICS_INSTANCE_ID
   ```

3. In the server's root `.env`, set the following and keep the existing
   `GRAFANA_CLOUD_METRICS_TOKEN` or supply the new metrics-write token.

   ```dotenv
   COMPOSE_FILE=compose.prod.yaml
   PROMETHEUS_CONFIG=./.telemetry/prometheus.yml
   ```

   When upgrading from the two-file setup, save the old `COMPOSE_FILE` value for rollback.
   The old checkout needs both files for forwarding. Switch the setting during the release
   before Compose runs on the new checkout. Regenerate the file in step 2 when scrape targets
   change. Only Prometheus mounts the token. The generated file contains no token.
4. Validate the Compose model and Prometheus config from that same checkout before restarting services:

   ```bash
   docker compose config --quiet
   docker compose run --rm --no-deps --entrypoint /bin/promtool prometheus check config /etc/prometheus/prometheus.yml
   ```

5. Deploy the approved release with `deploy/prod/deploy.sh <ref>`. Check `/readyz`, Prometheus targets and
   `up{environment="production",job=~"eduline|host"}` in Grafana Cloud. Both API and host should be 1.
   Open both dashboards and check that the newest sample is recent. Then verify the phone with a preview build
   and confirm the Sentry alert destination before relying on alerts outside the dashboards.

If forwarding fails, use the local Prometheus targets and logs. To pause cloud forwarding, remove
`PROMETHEUS_CONFIG` from `.env`, keep the token variable defined and run `docker compose up -d --no-deps prometheus`. This restores the
local configuration while keeping the stored metrics.

### Dashboard metrics

| Panel | What it measures | Why it matters |
|---|---|---|
| Scrape targets | `up` is 1 for a successful scrape and 0 for a failed scrape. Check the timestamp as well. | Shows whether the API or host measurements can be trusted. |
| API dependencies | Postgres ping and chat fanout readiness. Each is 1 when ready. | Explains broad API failures or loss of live chat updates. |
| Alerts | Number of firing Prometheus rules. | Shows active incidents. If data has stopped arriving, check local Prometheus directly. |
| HTTP requests per second | Request volume and 5xx errors per second. Excludes 501 from the error series. | Helps distinguish traffic spikes from errors at ordinary traffic levels. |
| API p95 response time | Approximate latency below which 95% of HTTP responses completed. | Shows slow requests that an average can hide. |
| Database connection pool | Checked-out connections and the configured maximum. | A pool near its limit can make API requests wait. |
| Host CPU load | 1-, 5- and 15-minute averages. | Sustained load near or above the CPU core count warrants investigation. |
| Host available memory | Memory Linux can use for new work, with free memory in the Mac preview. | Shrinking headroom increases the risk of swapping or process kills. |
| Host root disk available | Available fraction of the root filesystem. | Low space can interrupt Postgres writes, backups and container builds. |
| Metrics export queue and failures | Pending samples and failed sends per second. | Growing queues indicate delayed delivery. Check local Prometheus if the cloud graph goes stale. |
| Requests by workflow | Requests grouped into intake, applications, documents, contracts, payments and other areas. | Shows which student or staff workflows are active. |
| Server errors by workflow | 5xx responses grouped by workflow, excluding 501. | Identifies the workflow affected by an API incident. |
| p95 latency by workflow | Slow-end latency grouped by workflow. | Pinpoints slow operations even when they succeed. |
| Background job attempts | Successful, retried and terminal attempts by job type. | Separates transient failures from work the queue gave up on. Attempts include retries. |
| Client-side failures | Reported failures by operation and platform, from opted-in sessions. | Surfaces app-side issues such as failed uploads or chat sends. Use Sentry to inspect an individual report. |

The production dashboards are defined in `deploy/prod/grafana/dashboards/`. Generate import files with
`python3 deploy/prod/grafana/export-cloud.py <output-directory>`. In Grafana Cloud, import each file and
select the stack's Prometheus data source. For local troubleshooting, forward the server's Prometheus port:

```bash
ssh -N -L 127.0.0.1:9090:127.0.0.1:9090 user@server
```

The [local Alerts page](http://127.0.0.1:9090/alerts) shows scrape failures, dependency failures, elevated HTTP 5xx,
recurring critical client failures, metrics export failures and low disk space. Alert rules are evaluated on the
Eduline server. External notifications and whole-host outage detection require a configured contact point or
an external uptime check.

### Sentry error reporting

Create separate API, admin and student projects in the same Sentry organization. Set `SENTRY_DSN` and
`ADMIN_SENTRY_DSN` on the host and redeploy with the usual Compose build. The admin DSN is public build
configuration and its HTTPS origin is added to the dashboard's connection policy. Configure the project
to discard IP addresses. The API sends recovered panics and selected service failures, with stack locations
and fixed descriptions. The dashboard reports unhandled browser errors.

For the student app, set `EXPO_PUBLIC_SENTRY_DSN`, `SENTRY_ORG` and `SENTRY_PROJECT` in each EAS environment
that should report. Store `SENTRY_AUTH_TOKEN` as a sensitive EAS variable so the Expo plugin can upload
source maps and debug files on EAS Build. For OTA releases, export the corresponding values in the release
shell and publish from `apps/student` with:

```bash
npm run update:sentry -- --channel production --environment production --message "Release notes"
```

This runs EAS Update and uploads the generated maps from `dist`. A switch in the student and guardian
profiles enables JavaScript error reports for the account's session. It is off by default and unavailable
to minors and students whose age is unknown. A guardian's switch covers their own session. Native crash
upload is disabled pending a verified native scrubber and consent lifecycle. Test with a new preview build
and an update on that preview channel. Check symbolication and inspect the captured event before enabling
production collection. Review the App Store privacy labels and Play Data Safety form before release.

The **Client-side failures** panel shows aggregate counts from opted-in sessions by operation and platform.
Caught client failures are also grouped in Sentry for document upload, contract signing and co-signing, chat
send and attachments, push registration, and refreshing the guardian profile. The app sends fixed operation
names and stack locations and limits repeated reports to one per operation per minute in the active session.
Expected cancellations are omitted. API failures already appear in server telemetry. Counting a client
failure does not refresh credentials, retry the user's action or queue reports offline. Cold-start events
before consent loads and native crashes remain outside this reporting path.

### Workflow coverage

Grafana groups requests by a fixed set of workflow areas. Sentry uses the same area names for API and client
errors, and adds a fixed component name for terminal job and provider failures. These signals show where
the software is failing. They do not measure completion of a student's case or the delivery of an external
message. Operators should use the application and its audit trail to investigate a specific case.

| Reference-pack area | Signals available now | Coverage to add with the workflow |
|---|---|---|
| Intake, identity and guardians | Sign-in, account, package and guardian API errors, plus consented client diagnostics | Staff-only intake verification and sensitive-field access audit reports |
| D4, D2 Mongolia and D2 Seoul | School and application-status API requests, CRM activity, document and contract errors | Case and application creation, intake rescheduling, independent application outcomes, visa, collateral and departure milestones |
| Finance | Existing finance routes and server errors | Approved fee and refund rules, gateway reconciliation and duplicate-invoice detection |
| Training | Existing course, enrollment and attendance API routes | Capacity, recurring payment and attendance business checks as the workflows are implemented |
| Bitrix24 handover and messaging | Webhook and CRM requests, retry and terminal job counts, provider request failures | Per-transition ownership checks and detection of duplicate messages, documents, invoices and follow-on records |

For the first D2 Mongolia intake rehearsal, verify assignment, checklist submission, document review, payment
confirmation and the agreed departure milestone on demo records. Compare the audit trail before and after a
retry or intake-date change. Workflow metrics cannot substitute for that check. Product funnels, EAS release
health and host-outage alert delivery require their own instrumentation or destination.

## Day to day

```bash
docker compose ps                                # what runs, and its health
docker compose logs -f backend                   # the API log
docker compose exec db psql -U eduline eduline   # the database
deploy/prod/backup.sh                            # a backup now, into the object storage (14 days kept)
docker compose run --rm backup-store             # the backups there
```

Backups go to the object storage (`S3_*`, folder `db-backups`), not to this server's disk: the dump waits in a
temporary folder only until its upload is checked. `BACKUP_S3_BUCKET` in `.env` puts them in a bucket of their own;
the bucket has to exist already. Restoring one:

```bash
docker compose run --rm -T backup-store sh -c 'rclone cat "$BACKUP_DEST/<file>.dump"' \
  | docker compose exec -T db pg_restore -U eduline -d eduline --clean --if-exists
```

### Encrypting students' files

With `FILE_ENCRYPTION_KEY` set, the server encrypts (AES-256-GCM) students' documents, card files, contracts, receipts,
KT sheets and chat files before they are in the bucket (`backend/internal/platform/storage/sealed.go`). Without it they
are stored as sent, protected only by the bucket's credentials and whatever the storage provider does itself.

1. Deploy the release and check it. An older server can't open encrypted files, so set the key when you no longer
   expect to roll back past this release.
2. Make the key: `openssl rand -base64 32 | tr '+/' '-_' | tr -d '='`. Keep a copy outside this server and outside the
   bucket (a password manager): **without it every encrypted file is lost, and the database's backup doesn't have it.**
3. Put it in `.env` as `FILE_ENCRYPTION_KEY` and restart the backend and the OCR worker (both need it).
4. Send a test document from the app and open it in the app and in the dashboard.

What stays unencrypted by us: files sent before the key was set; a document sent from the phone for the seconds until
the server encrypts it (and for good if the app never confirmed the upload); post pictures; the staff's shared folders
(`files/`); the company seal; the database backups in `db-backups` (passport and register numbers are sealed inside
them, names and phone numbers are not). Encrypted files are downloaded through the API (`/v1/file/…`), not from the bucket.

### API traces in Grafana Cloud

Set `TRACE_OTLP_ENDPOINT` to the stack's full OTLP HTTP endpoint ending in `/v1/traces`,
`TRACE_OTLP_INSTANCE_ID` to the ID shown on the OpenTelemetry connection page, and
`TRACE_OTLP_TOKEN` to a stack-scoped `traces:write` credential. The API samples 5% of HTTP
requests by default and exports traces asynchronously. Set `TRACE_SAMPLE_RATE=0` to disable
sampling. The API adds timing for PostgreSQL queries and Bitrix24 calls without their SQL,
URLs, headers, or payloads. Health probes and WebSocket sessions stay out of the sample.

Import `deploy/prod/grafana/cloud/eduline-api-traces.json` into Grafana Cloud. The table
shows sampled requests for the chosen time range. Click a trace ID to inspect how much
time the request spent in the API and its dependencies.
