#!/usr/bin/env bash
# Installs the eduline-deploy systemd timer for this checkout: deploy/pi/deploy.sh every 2 minutes and
# after boot, as the user running this script. Run once from the Pi's deploy checkout: deploy/pi/install.sh
set -euo pipefail
dir=$(cd "$(dirname "$(readlink -f "$0")")/../.." && pwd)
user=$(id -un)

sudo tee /etc/systemd/system/eduline-deploy.service >/dev/null <<UNIT
[Unit]
Description=Eduline Pi: deploy origin/main when it changes
Wants=network-online.target
After=network-online.target docker.service

[Service]
Type=oneshot
User=$user
WorkingDirectory=$dir
ExecStart=$dir/deploy/pi/deploy.sh
TimeoutStartSec=30min
UNIT

sudo tee /etc/systemd/system/eduline-deploy.timer >/dev/null <<UNIT
[Unit]
Description=Eduline Pi: check origin/main every 2 minutes

[Timer]
OnBootSec=1min
OnUnitInactiveSec=2min

[Install]
WantedBy=timers.target
UNIT

sudo systemctl daemon-reload
sudo systemctl enable --now eduline-deploy.timer
echo "installed for $dir (user $user). Logs: journalctl -u eduline-deploy -f"
