#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
mode=${1:-protected}
[[ $mode == baseline || $mode == protected || $mode == revoked ]] || exit 2
export PATH="$HOME/tools/go/bin:$PATH"
if [[ $mode != baseline ]]; then
 go build -o bin/ ./cmd/...
fi
exec sudo -n unshare --net --pid --fork --mount-proc --kill-child bash lab/inside.sh "$PWD" "$HOME/open5gs" "$mode"
