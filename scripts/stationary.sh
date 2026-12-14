#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
out=${1:-results/stationary}
mkdir -p "$out"
for i in {1..8}; do
 modes='baseline protected'
 ((i%2)) || modes='protected baseline'
 for mode in $modes;do
  file="$out/$i-$mode.txt"
  if [[ -f $file ]] && grep -q '^nf_count=' "$file";then continue;fi
  echo "$file"
  bash scripts/study.sh "$mode" stationary load >"$file" 2>&1 || { tail "$file";exit 1; }
  tail -2 "$file"
 done
done
bash scripts/study.sh revoked stationary normal >"$out/revoked.txt" 2>&1
