#!/bin/sh
# Run one binary at a time and preserve failed runs as evidence.
set -u
root=$1
probe=$2
app=$3
plain=$4
version=$5
shift 5
failed=0
record() {
  spec=$1
  name=$2
  scenario=$3
  soak=${4:-0}
  binary=$app
  if [ "$scenario" = plain ]; then binary=$plain; fi
  python3 "$(dirname "$0")/native.py" --app "$binary" --probe "$probe" \
    --data "$root/$spec" --output "$root/native/$version-$name" \
    --scenario "$scenario" --soak "$soak" --timeout "$((100+soak))"
  result=$?
  if [ "$result" -ne 0 ]; then failed=1; fi
  printf 'matrix %s status=%s\n' "$name" "$result"
}
for group in "$@"; do
  case "$group" in
    coverage)
      for tier in small medium large stress; do
        record "$tier-db" "$tier-db" full
        record "$tier-mixed" "$tier-mixed-control" full
      done ;;
    launch)
      for n in 1 2 3; do
        record "empty-$version-$n" "empty-first-$n" startup
        record "empty-$version-$n" "empty-restart-$n" startup
        record medium-mixed "medium-startup-$n" startup
      done
      for n in 1 2 3; do record medium-mixed "medium-plain-$n" plain; done
      ;;
    media)
      for mode in images images-jpeg images-png images-hd; do record "medium-$mode" "medium-$mode" full; done
      record small-anomalies small-anomalies full
      ;;
    compare)
      for tier in medium large stress; do record "$tier-mixed" "$tier-mixed-paired" full; done
      ;;
    soak)
      record large-mixed large-soak full 100 ;;
    screenshots)
      record medium-mixed medium-screens screens ;;
    *)
      echo "unknown group: $group" >&2
      exit 1
      ;;
  esac
done
exit "$failed"
