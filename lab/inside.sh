#!/bin/bash
set -euo pipefail
[[ $$ == 1 && $EUID == 0 ]] || exit 2
root=$1
ogs=$2
mode=$3
scenario=${4:-stationary}
fault=${5:-normal}
interval=${6:-1}
rounds=${7:-1}
if [[ ${8:-json} == text ]];then export ZT_LAB_TEXT_ERRORS=1;fi
install=$ogs/install
ulimit -c 0
umask 077
dir=$(mktemp -d /tmp/ztlab.XXXXXXXX)
cd "$dir"
echo "lab=$dir mode=$mode"
cleanup() {
 set +e
 if [[ -n ${nrfpid:-} ]]; then
  kill "$nrfpid" 2>/dev/null
  wait "$nrfpid" 2>/dev/null
 fi
 if [[ -n ${uepid:-} ]]; then
  kill -KILL "$uepid" 2>/dev/null
  wait "$uepid" 2>/dev/null
 fi
 for p in $(jobs -pr); do
  if [[ $p != "${nrfpid:-}" && $p != "${mongopid:-}" ]]; then kill "$p" 2>/dev/null; fi
 done
 sleep .6
 if [[ -n ${mongopid:-} ]]; then
  kill "$mongopid" 2>/dev/null
  wait "$mongopid" 2>/dev/null
 fi
 sleep .6
 chmod 700 "$dir"
 rm -rf -- "$dir/mongo" "$dir/pki" "$dir/lib"
 rm -f -- "$dir/pep" "$dir/open5gs-amfd" "$dir/open5gs-scpd"
}
trap cleanup EXIT
ip link set lo up
ip tuntap add name ogstun mode tun
ip addr add 10.45.0.1/16 dev ogstun
ip link set ogstun up
mkdir mongo
mongod --bind_ip 127.0.0.1 --nounixsocket --dbpath "$dir/mongo" --wiredTigerCacheSizeGB 0.25 >mongo.log 2>&1 &
mongopid=$!
for i in {1..40}; do mongo --quiet --eval 'db.runCommand({ping:1}).ok' 2>/dev/null | grep -qx 1 && break; sleep .2; done
bash "$ogs/misc/db/open5gs-dbctl" add 001010000000001 465B5CE8B199B49FAA5F0A2EE238A6BC E8ED289DEBA952E4283B54E88E6183CA >db.log
for nf in nrf scp ausf udm udr pcf bsf nssf upf smf amf; do
 sed "s|^    file: .*|    file: $dir/$nf.log|" "$install/etc/open5gs/$nf.yaml" >"$nf.yaml"
done
if [[ $scenario != stationary ]]; then
 ip link add core type veth peer name ran
 ip addr add 192.0.2.1/29 dev core
 ip link set core up
 unshare -n sleep 240 &
 uepid=$!
 sleep .15
 ip link set ran netns "$uepid"
 ue_net() { nsenter -t "$uepid" -n "$@"; }
 ue_net ip link set lo up
 ue_net ip addr add 192.0.2.2/29 dev ran
 ue_net ip addr add 192.0.2.3/29 dev ran
 ue_net ip link set ran up
 sed -i '/^    ngap:/{n;s/127.0.0.5/192.0.2.1/;}' amf.yaml
 sed -i '/^    gtpu:/{n;s/127.0.0.7/192.0.2.1/;}' upf.yaml
fi
for r in ue gnb; do
 sed -e "s/'999'/'001'/" -e "s/'70'/'01'/" -e 's/imsi-99970/imsi-00101/' "$root/UERANSIM/config/open5gs-$r.yaml" >"$r.yaml"
done
if [[ $mode != baseline ]]; then
 sed -i '/^    sbi:/{n; /addr: 127.0.0.4/a\        advertise: 127.0.0.31
 }' smf.yaml
 cp -a "$install/lib/x86_64-linux-gnu" lib
 cp "$install/bin/open5gs-amfd" "$install/bin/open5gs-scpd" "$root/bin/pep" .
 chmod 711 "$dir"
 chmod 755 open5gs-* pep
 for spec in amf:61001 scp:61002; do
  nf=${spec%:*}
  touch "$nf.log"
  chown "${spec#*:}" "$nf.log" "$nf.yaml"
 done
 for pair in 31:61001 4:61002 30:0; do
  iptables -A OUTPUT -d "127.0.0.${pair%:*}" -p tcp --dport 7777 -m owner ! --uid-owner "${pair#*:}" -j REJECT
 done
 iptables -A OUTPUT -d 127.0.1.10 -p tcp --dport 7777 -m owner ! --uid-owner 61003 -j REJECT
 bash "$root/lab/make_certs.sh" pki
 chmod 711 pki
 chmod 644 pki/ca.crt pki/pep.crt
 chown 61003 pki/pep.key
 export ZT_DB="$dir/audit.sqlite3"
 export ZT_ADMIN_TOKEN=$(openssl rand -hex 32) ZT_PEP_TOKEN=$(openssl rand -hex 32)
 "$root/bin/pdp" seed "$root/lab/policies.json"
 if [[ $mode == standby ]];then
  ZT_LAB_STANDBY=1 "$root/bin/pdp" >standby.log 2>&1 &
  standby_pid=$!
 fi
 [[ $fault != slow ]] || export ZT_LAB_DELAY=1
 "$root/bin/pdp" >pdp.log 2>&1 &
 pdp_pid=$!
 for i in {1..50}; do curl -fsS http://127.0.0.1:8088/healthz >/dev/null 2>&1 && break; sleep .2; done
 curl -fsS http://127.0.0.1:8088/healthz >/dev/null
 if [[ $mode == revoked ]]; then
  audit_token=$ZT_ADMIN_TOKEN
  curl -fsS -X POST -H "Authorization: Bearer $ZT_ADMIN_TOKEN" http://127.0.0.1:8088/v1/nfs/AMF/amf-001/revoke
 fi
 if [[ $scenario != stationary ]];then
  saved_admin=$ZT_ADMIN_TOKEN
  saved_pep=$ZT_PEP_TOKEN
 fi
 unset ZT_ADMIN_TOKEN
 ZT_LAB_STRATEGY="$mode" PEP_SERVER_CERT=pki/pep.crt PEP_SERVER_KEY=pki/pep.key PEP_CLIENT_CA=pki/ca.crt PEP_PDP_URL=http://127.0.0.1:8088/v1/authorize PEP_PDP_TOKEN="$ZT_PEP_TOKEN" PEP_BACKEND_URL=http://127.0.1.10:7777 PEP_TARGET_NF_TYPE=SMF PEP_TARGET_NF_INSTANCE=smf-001 PEP_SERVICE=nsmf-pdusession PEP_SCP_SMF=1 setpriv --reuid=61003 --regid=61003 --clear-groups ./pep >pep.log 2>&1 &
 unset ZT_PEP_TOKEN
 "$root/bin/bridge" >bridge.log 2>&1 &
fi
for nf in nrf scp ausf udm udr pcf bsf nssf upf smf amf; do
 if [[ $mode != baseline && ( $nf == amf || $nf == scp ) ]]; then
  uid=61001
  if [[ $nf == scp ]]; then uid=61002; fi
  LD_LIBRARY_PATH="$dir/lib" setpriv --reuid="$uid" --regid="$uid" --clear-groups "./open5gs-${nf}d" -c "$dir/$nf.yaml" >"$nf.out" 2>&1 &
 else
  "$install/bin/open5gs-${nf}d" -c "$dir/$nf.yaml" >"$nf.out" 2>&1 &
 fi
 if [[ $nf == nrf ]]; then nrfpid=$!; sleep .6; fi
done
sleep 3
if [[ $scenario != stationary ]]; then
 source "$root/lab/mobility.sh"
 exit 0
fi
unshare -n sleep 120 &
uepid=$!
sleep .2
ip link add radio type veth peer name ue-radio
ip link set ue-radio netns "$uepid"
ip addr add 192.0.2.1/30 dev radio
ip link set radio up
ue_net() { nsenter -t "$uepid" -n "$@"; }
ue_net ip link set lo up
ue_net ip addr add 192.0.2.2/30 dev ue-radio
ue_net ip link set ue-radio up
sed -i 's/^linkIp:.*/linkIp: 192.0.2.1/' gnb.yaml
sed -i 's/127.0.0.1/192.0.2.1/' ue.yaml
"$root/UERANSIM/cmake-build/nr-gnb" -c gnb.yaml >gnb.log 2>&1 &
sleep 1
nsenter -t "$uepid" -n "$root/UERANSIM/cmake-build/nr-ue" -c ue.yaml >ue.log 2>&1 &
for i in {1..60}; do
 if [[ $mode == revoked ]] && grep -q "allow=false" pep.log; then break; fi
 if ue_net ip link show uesimtun0 >/dev/null 2>&1; then break; fi
 sleep .25
done
grep -Ei 'Registration is successful|PDU Session establishment is successful|TUN interface' ue.log || tail -8 ue.log
if [[ $mode != baseline ]]; then
 if [[ $mode == protected ]];then
  for i in {1..50};do grep -q 'allow=true policy=amf-modify-sm-context ' pep.log && break; sleep .05;done
 fi
 tail -6 pep.log
 if [[ $mode == revoked ]]; then
  grep -q 'Initial Registration is successful' ue.log
  grep -q 'allow=false.*version=3' pep.log
  if ue_net ip link show uesimtun0 >/dev/null 2>&1; then exit 1; fi
  audit=$(curl -fsS -H "Authorization: Bearer $audit_token" 'http://127.0.0.1:8088/v1/audit-logs?limit=1')
  [[ $audit == *'"reason":"revoked"'* && $audit == *'"allow":false'* ]]
  echo "AMF revoked, SM context denied"
  exit 0
 fi
 grep -q 'allow=true policy=amf-create-sm-context ' pep.log
 grep -q 'allow=true policy=amf-modify-sm-context ' pep.log
 for addr in 127.0.0.4 127.0.1.10; do
  rc=0
  setpriv --reuid=61001 --regid=61001 --clear-groups timeout 1 bash -c 'exec 3<>"/dev/tcp/$1/7777"' _ "$addr" 2>/dev/null || rc=$?
  [[ $rc == 1 || $rc == 124 ]] || exit 1
  echo "AMF direct connection blocked $addr"
 done
fi
ue_net ip -br addr show uesimtun0
ue_net ping -I uesimtun0 -c 5 -i .25 -W 1 10.45.0.1 >ping.log
cat ping.log
grep -q "5 packets transmitted, 5 received" ping.log
if [[ $fault == load ]];then
 source "$root/lab/load.sh"
fi
