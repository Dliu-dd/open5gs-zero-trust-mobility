#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-results/matrix}
mkdir -p "$out"
run(){
 local f="$out/$1-$2-$3-$4.txt"
 if [[ -f $f ]] && grep -q 'packets transmitted' "$f";then return;fi
 echo "$*"
 bash scripts/study.sh "$@" text >"$f" 2>&1 || { tail -6 "$f"; return 1; }
 tail -2 "$f"
}
for s in ng-handover xn-handover;do
 for m in baseline protected;do run "$m" "$s" normal .55 8;done
done
for s in fixed ng-handover xn-handover;do run protected "$s" offline .65 1;done
for s in ng-handover xn-handover;do
 for m in baseline protected;do run "$m" "$s" normal 1.5 5;done
 for m in protected lease;do run "$m" "$s" slow .6 6;done
 for m in lease standby;do run "$m" "$s" offline .65 1;done
done
for m in protected lease standby;do run "$m" ng-handover revoke .65 1;done
run lease ng-handover expired .65 1
run lease ng-handover stale .65 1
run standby ng-handover both .65 1
