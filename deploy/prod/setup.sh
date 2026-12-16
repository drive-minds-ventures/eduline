#!/usr/bin/env bash
# One-time setup of a production server (Ubuntu), run from the deploy checkout: deploy/prod/setup.sh
#  - Docker Engine + Compose from Docker's apt repository
#  - firewall: SSH, HTTP, HTTPS only (Docker's own published ports are 80 and 443 only; see compose.prod.yaml)
#  - ./.env from env.example with the secrets generated (kept if it exists)
#  - the nightly database backup timer (eduline-backup)
# Safe to run again. SSH password login is left alone: turn it off yourself once your key works
# (see README.md), so nobody gets locked out.
set -euo pipefail
cd "$(dirname "$(readlink -f "$0")")/../.."
dir=$(pwd)
user=$(id -un)

if ! command -v docker >/dev/null; then
	sudo install -m 0755 -d /etc/apt/keyrings
	sudo curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc
	sudo chmod a+r /etc/apt/keyrings/docker.asc
	. /etc/os-release
	echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu $VERSION_CODENAME stable" |
		sudo tee /etc/apt/sources.list.d/docker.list >/dev/null
	sudo apt-get update -q
	sudo apt-get install -yq docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
	sudo usermod -aG docker "$user"
	echo "docker installed; $user is in the docker group (log in again, or use sudo docker until then)"
fi

sudo ufw allow OpenSSH >/dev/null
sudo ufw allow 80/tcp >/dev/null
sudo ufw allow 443 >/dev/null
sudo ufw --force enable >/dev/null
echo "firewall: $(sudo ufw status | head -1)"

if [[ ! -f .env ]]; then
	cp deploy/prod/env.example .env
	sed -i \
		-e "s|^AUTH_JWT_SECRET=$|AUTH_JWT_SECRET=$(openssl rand -hex 32)|" \
		-e "s|^POSTGRES_PASSWORD=$|POSTGRES_PASSWORD=$(openssl rand -hex 24)|" \
		-e "s|^CRM_TOKEN_KEY=$|CRM_TOKEN_KEY=$(openssl rand -base64 32 | tr '+/' '-_' | tr -d '=')|" \
		.env
	echo ".env created with generated secrets: fill in the rest (Bitrix24, object storage, ACME_EMAIL)"
fi
chmod 600 .env

sudo tee /etc/systemd/system/eduline-backup.service >/dev/null <<UNIT
[Unit]
Description=Eduline: dump the production database
After=docker.service

[Service]
Type=oneshot
User=$user
WorkingDirectory=$dir
ExecStart=$dir/deploy/prod/backup.sh
UNIT
sudo tee /etc/systemd/system/eduline-backup.timer >/dev/null <<UNIT
[Unit]
Description=Eduline: nightly database backup

[Timer]
OnCalendar=*-*-* 03:30:00
Persistent=true

[Install]
WantedBy=timers.target
UNIT
sudo systemctl daemon-reload
sudo systemctl enable --now eduline-backup.timer >/dev/null
echo "backups: nightly at 03:30 into the object storage (journalctl -u eduline-backup)"
