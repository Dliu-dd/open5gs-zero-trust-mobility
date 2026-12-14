#!/bin/bash
# Repeat the failure cases with SBI JSON responses. Separate files per fresh lab.
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-results/confirm}
mkdir -p "$out"
run(){
 local n=$1
 shift
 local f="$out/json$n-$1-$2-$3.txt"
 if [[ -f $f ]] && grep -q 'packets transmitted' "$f";then return;fi
 echo "$f"
 bash scripts/study.sh "$@" json >"$f" 2>&1 || { tail -6 "$f"; return 1; }
 grep -E '^state|^parse_errors|packets transmitted' "$f"
}
for n in 1 2;do
 for s in ng-handover xn-handover;do
  for m in protected standby lease;do run "$n" "$m" "$s" offline .65 1;done
 done
done
for m in standby lease; do run 1 "$m" ng-handover revokeddown .65 1;done
for s in ng-handover xn-handover;do run 1 lease "$s" normal .55 8;done
