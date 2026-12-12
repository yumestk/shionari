#!/bin/bash
# Run from this spike directory. Captures the actual Wails window, not a browser preview.
set -euo pipefail
mode=${1:?usage: tools/native-check.sh MODE DATA_DIR OUTPUT_STEM [narrow]}
data=${2:?}
out=${3:?}
narrow=${4:-}
test ! -e "$out.json"
app="$PWD/bin/reader"
set -- "$app" "-data=$data" "-qa=$mode" "-qa-result=$out.json"
if [[ "$narrow" == narrow ]]; then set -- "$@" -narrow; fi
profile='(version 1)(allow default)(deny network-outbound)(deny network-inbound)'
if /usr/bin/sandbox-exec -p "$profile" /usr/bin/curl -fsS --connect-timeout 3 https://1.1.1.1 -o /dev/null 2>"$out.network.txt"; then
    echo "Outbound network denial did not take effect" >&2
    exit 1
fi
/usr/bin/sandbox-exec -p "$profile" "$@" >"$out.log" 2>&1 &
pid=$!
trap 'kill -TERM "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true' EXIT
for ((i=0;i<240;i++)); do
    [[ -f "$out.json" ]] && break
    kill -0 "$pid"
    sleep .25
done
test -f "$out.json"
/usr/bin/python3 - "$out.json" <<'PY'
import json, sys
with open(sys.argv[1]) as f:
    result = json.load(f)
print({k:v for k,v in result.items() if k!="rows"})
assert result["ok"], result["error"]
PY
if [[ -x bin/window-id ]]; then
    wid="$(bin/window-id "$pid")"
else
    wid="$(swift tools/window-id.swift "$pid")"
fi
/usr/sbin/screencapture -x -o -l"$wid" "$out.png"
