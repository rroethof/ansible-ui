#!/usr/bin/env bash
# Read-only check using a scoped token supplied by the caller.
set -euo pipefail
: "${AUI_URL:?Set AUI_URL to the HTTPS base URL}"
: "${AUI_TOKEN:?Supply a scoped token}"
case "$AUI_URL" in
  https://*|http://127.0.0.1:*|http://localhost:*) ;;
  *) echo "Use HTTPS outside localhost" >&2; exit 1 ;;
esac
request() {
  printf 'Authorization: Bearer %s\n' "$AUI_TOKEN" | curl -fsS -H @- "${AUI_URL%/}/api/$1"
}
request projects | python3 -c 'import json,sys; assert len(json.load(sys.stdin))==1'
request stats | python3 -c 'import json,sys; assert json.load(sys.stdin)["projects"]==1'
echo "Single-project access verified"
