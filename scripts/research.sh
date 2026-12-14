#!/bin/bash
# Run only on the Linux lab host, using the installed Open5GS and UERANSIM.
set -euo pipefail
cd "$(dirname "$0")/.."
[[ $(uname -s) == Linux && -x $HOME/open5gs/install/bin/open5gs-amfd && -x UERANSIM/cmake-build/nr-ue ]] || exit 2
export PATH="$HOME/tools/go/bin:$PATH"
root=$PWD
mkdir -p runs
out=$(mktemp -d "$root/runs/study-XXXXXXXX")
echo "$out"
if [[ ! -d PacketRusher ]];then
 git clone --depth 1 --branch v2.0.0 https://github.com/HewlettPackard/PacketRusher.git PacketRusher
fi
[[ $(git -C PacketRusher rev-parse HEAD) == 6fef144296d4b1595e690a3d8e55c2a25407077b ]]
mkdir -p bin "$out/csv"
(cd PacketRusher && go build -o ../bin/packetrusher ./cmd)
go build -o bin/ ./cmd/... ./lab/flow ./lab/summary
go test -race ./...
go vet ./...
bash scripts/smoke_test.sh
for batch in stationary matrix confirm;do
 bash "scripts/$batch.sh" "$out/$batch"
done
cd "$out/csv"
"$root/bin/summary" ../matrix ../confirm ../stationary
echo "CSV $PWD"
