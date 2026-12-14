#!/usr/bin/env bash
# wait-healthy.sh <container> <timeout-seconds>
set -euo pipefail
CONTAINER="${1:?container}"
TIMEOUT="${2:-90}"
DEADLINE=$(( $(date +%s) + TIMEOUT ))
while :; do
  STATUS="$(docker inspect -f '{{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}' "$CONTAINER" 2>/dev/null || echo missing)"
  case "$STATUS" in
    healthy) echo "$CONTAINER healthy"; exit 0 ;;
    missing|exited|dead) echo "$CONTAINER $STATUS" >&2; exit 1 ;;
  esac
  if [ "$(date +%s)" -ge "$DEADLINE" ]; then
    echo "$CONTAINER not healthy after ${TIMEOUT}s (last: $STATUS)" >&2
    docker logs --tail 40 "$CONTAINER" 2>&1 || true
    exit 1
  fi
  sleep 3
done
