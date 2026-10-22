#!/bin/sh
set -eu
umask 077
printf '%s' "${GRATIA_METRICS_SCRAPE_TOKEN:-}" > /tmp/scrape-token
cfg=/tmp/prometheus.yml
cp /etc/prometheus/prometheus.yml "$cfg"
# Public Grafana redirects bare /metrics to the HTTPS subpath. Scrape the subpath
# on the Docker network so Prometheus does not follow that redirect.
if [ "${GF_SERVER_SERVE_FROM_SUB_PATH:-false}" = "true" ]; then
  awk '
    /^  - job_name: grafana$/ { grafana = 1 }
    grafana && /^    metrics_path: \/metrics$/ {
      print "    metrics_path: /grafana/metrics"
      grafana = 0
      next
    }
    { print }
  ' "$cfg" > "$cfg.new"
  mv "$cfg.new" "$cfg"
fi
exec /bin/prometheus \
  --config.file="$cfg" \
  --storage.tsdb.path=/prometheus \
  --storage.tsdb.retention.time=3d \
  --web.listen-address=0.0.0.0:9090
