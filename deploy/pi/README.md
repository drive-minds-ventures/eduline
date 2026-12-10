# Dev server on the Raspberry Pi

The Pi runs the API (with Postgres and S3) and the student app's web preview on one public ngrok address,
and deploys `main` by itself.

| Address | What |
|---|---|
| `https://<NGROK_DOMAIN>/` | Student app, web build (`web.Dockerfile`) |
| `https://<NGROK_DOMAIN>/v1/…`, `/admin/v1/…`, `/docs` | The Go API (`Caddyfile` lists its paths) |
| `https://<NGROK_DOMAIN>/admin/` | Staff dashboard (served by the API) |
| `https://<NGROK_DOMAIN>/eduline/…` | Files: signed links to the S3 bucket (chat attachments, documents, covers) |
| `http://<Pi's IP>:8081` | The same, on the local network |
| `http://localhost:4040` (on the Pi) | ngrok's request inspector |

```
ngrok ──► web (Caddy :80) ──► /v1, /admin, /docs, /healthz, /readyz, /openapi.yaml, /webhooks ──► backend :8080
                         ├──► /eduline/* (the bucket; signed links only) ──► s3 :9000
                         └──► everything else ──► the app's static web build
```

## Automatic deploys

A systemd timer runs `deploy.sh` every 2 minutes. When `origin/main` has moved, it resets the checkout to it and
runs `docker compose up -d --build`: the API applies new migrations on start, and only the parts whose
files changed are rebuilt. A failed build leaves the old containers running and is tried again on the next run.

```bash
journalctl -u eduline-deploy -f          # deploy log
deploy/pi/deploy.sh --force              # deploy now, even if nothing changed
systemctl list-timers eduline-deploy     # when it runs next
sudo systemctl disable --now eduline-deploy.timer   # stop deploying
```

To follow another branch: `DEPLOY_BRANCH=<branch> deploy/pi/install.sh` (plain `deploy/pi/install.sh` goes back to
`main`). A deploy runs the `deploy.sh` of the branch it deploys, so that branch needs this folder.

## Setting up a Pi

1. Docker: Docker's apt repository (docs.docker.com/engine/install/debian), then `sudo usermod -aG docker $USER`
   and log in again.
2. A checkout just for deploys (it gets `git reset --hard`; don't develop in it):
   `git clone git@github.com:drive-minds-ventures/eduline.git ~/eduline-pi`
3. `~/eduline-pi/.env`: the variables at the top of `compose.pi.yaml` (ngrok token and domain, a JWT secret,
   `COMPOSE_FILE=compose.yaml:compose.pi.yaml`). Optional: `backend/.env` with `BITRIX_WEBHOOK_URL`.
4. `deploy/pi/deploy.sh --force`, then `deploy/pi/install.sh`.
