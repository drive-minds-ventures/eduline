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

Only ports 22, 80 and 443 are open. The API and Postgres have no published ports.

## First time

1. **DNS:** A records `api`, `staff`, `student`, `app` and the bare `eduline.mn` pointing at the server, TTL 300. Caddy needs them, and port 80,
   to get the certificates.
2. **Code:** a read-only deploy key on the server (`ssh-keygen -t ed25519 -f ~/.ssh/github_eduline -N ''`), its `.pub`
   added at GitHub → repo → Settings → Deploy keys, then
   `GIT_SSH_COMMAND='ssh -i ~/.ssh/github_eduline' git clone git@github.com:drive-minds-ventures/eduline.git ~/eduline`
   and `git -C ~/eduline config core.sshCommand 'ssh -i ~/.ssh/github_eduline'`.
3. `cd ~/eduline && deploy/prod/setup.sh`: Docker, firewall, `.env` with generated secrets, nightly backups.
   Log out and in again (docker group).
4. **Fill in `.env`:** `ACME_EMAIL`, Bitrix24 (`BITRIX_WEBHOOK_URL`, `BITRIX_APP_TOKEN`, `BITRIX_CLIENT_ID`/`SECRET`) and the
   object storage (`S3_*`). `env.example` explains each one.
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

## Every deploy

```bash
cd ~/eduline
deploy/prod/deploy.sh              # origin/main
deploy/prod/deploy.sh v1.2.0       # a tag or commit
```

It backs up the database, checks out the ref, then rebuilds and restarts what changed and waits until all is healthy.
The API runs new migrations on start. A failed build leaves the old containers running. `.git/eduline-deploys`
lists what was deployed when.

## Day to day

```bash
docker compose ps                                # what runs, and its health
docker compose logs -f backend                   # the API log (password-reset codes too, while MAIL_DRIVER=log)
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
