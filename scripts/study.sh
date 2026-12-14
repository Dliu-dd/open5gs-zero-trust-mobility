#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $# -ge 2 && $# -le 6 ]] || exit 2
[[ $1 =~ ^(baseline|protected|revoked|standby|lease)$ ]] || exit 2
[[ $2 =~ ^(stationary|fixed|ng-handover|xn-handover)$ ]] || exit 2
[[ ${3:-normal} =~ ^(normal|load|offline|slow|expired|both|stale|revoke|revokeddown)$ ]] || exit 2
[[ ${4:-1} =~ ^[0-9]*[.]?[0-9]+$ && ${5:-1} =~ ^[1-9][0-9]?$ && ${6:-json} =~ ^(json|text)$ ]] || exit 2
[[ $2 == stationary || -x bin/packetrusher ]] || { echo 'Missing bin/packetrusher' >&2; exit 1; }
exec sudo -n unshare --net --pid --fork --mount-proc --kill-child bash lab/inside.sh "$PWD" "$HOME/open5gs" "$@"
