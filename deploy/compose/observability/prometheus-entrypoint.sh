#!/bin/sh
set -eu
umask 077
printf '%s' "${GRATIA_METRICS_SCRAPE_TOKEN:-}" > /tmp/scrape-token
exec /bin/prometheus \
  --config.file=/etc/prometheus/prometheus.yml \
  --storage.tsdb.path=/prometheus \
  --storage.tsdb.retention.time=3d \
  --web.listen-address=0.0.0.0:9090
