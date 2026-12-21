#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/../.."
if [[ $# != 2 || ! "$1" =~ ^https://prometheus-[a-zA-Z0-9-]+(\.[a-zA-Z0-9-]+)*\.grafana\.net/api/prom/push$ || ! "$2" =~ ^[0-9]+$ ]]; then
  echo "Usage: $0 https://prometheus-<region>.grafana.net/api/prom/push <numeric metrics instance ID>" >&2
  exit 2
fi

mkdir -p .telemetry
config=$(mktemp .telemetry/prometheus.yml.XXXXXX)
trap 'rm -- "$config"' EXIT
cat deploy/prod/prometheus.yml > "$config"
printf '\nremote_write:\n  - name: grafana_cloud\n    url: %s\n    basic_auth:\n      username: "%s"\n      password_file: /run/secrets/grafana_metrics_token\n' "$1" "$2" >> "$config"
cat >> "$config" <<'YAML'
    queue_config:
      max_shards: 2
      capacity: 3000
      max_samples_per_send: 1000
    write_relabel_configs:
      - source_labels: [__name__]
        regex: '(up|ALERTS|eduline_(http_request_duration_seconds_(bucket|count)|database_up|chat_fanout_up|database_pool_(acquired|max)_connections|mobile_active_students|ocr_(queue_ready|review_documents|scans_total|scan_duration_seconds_(bucket|sum|count)|container_cpu_seconds_total|container_memory_bytes)|job_attempts_total|client_failures_total)|node_(load[0-9]+|memory_(MemAvailable_bytes|free_bytes)|filesystem_(avail|size)_bytes)|prometheus_remote_storage_samples_(pending|failed_total))'
        action: keep
      - source_labels: [__name__, mountpoint]
        regex: 'node_filesystem_(avail|size)_bytes;[^/].*|node_filesystem_(avail|size)_bytes;/.+'
        action: drop
      - target_label: environment
        replacement: production
YAML

# The container runs as a different UID. This file contains only the endpoint and instance ID.
chmod 644 "$config"
mv -- "$config" .telemetry/prometheus.yml
trap - EXIT
printf '%s\n' 'Prepared .telemetry/prometheus.yml. Supply the metrics-write token through Compose.'
