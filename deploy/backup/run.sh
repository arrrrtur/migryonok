#!/bin/sh
# Раз в сутки, в BACKUP_HOUR по UTC, запускает backup.sh. После сбоя повторяет через час.
set -eu

for v in BACKUP_AGE_RECIPIENT BACKUP_S3_ENDPOINT BACKUP_S3_BUCKET BACKUP_S3_ACCESS_KEY_ID BACKUP_S3_SECRET_ACCESS_KEY; do
  eval "value=\${$v:-}"
  [ -n "$value" ] || { echo "задайте $v в .env или уберите backup из COMPOSE_PROFILES" >&2; exit 1; }
done

hour="${BACKUP_HOUR:-22}"
while true; do
  if backup.sh; then
    now=$(date +%s)
    next=$((now - now % 86400 + hour * 3600))
    [ "$next" -gt "$now" ] || next=$((next + 86400))
    sleep $((next - now))
  else
    echo "копия не удалась, старые копии на месте, повтор через час" >&2
    sleep 3600
  fi
done
