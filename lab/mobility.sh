pr="$root/bin/packetrusher"
sed -e 's/"208"/"001"/g;s/"93"/"01"/g;s/0000000120/0000000001/' \
 -e 's/    ip: "127.0.0.1"/    ip: "192.0.2.2"/g;s/- ip: "127.0.0.1"/- ip: "192.0.2.1"/' \
 -e '/^    sd:/d;s/^  key:.*/  key: "465B5CE8B199B49FAA5F0A2EE238A6BC"/;s/^  opc:.*/  opc: "E8ED289DEBA952E4283B54E88E6183CA"/' \
 "$root/PacketRusher/config/config.yml" >pr.yml
ue_net "$pr" --config "$dir/pr.yml" --tunnel-backend userspace multi-ue -n 1 --tunnel --number-of-gnbs 2 --control-socket "$dir/pr.sock" >pr.log 2>&1 &
prpid=$!
for i in {1..50}; do [[ -S pr.sock ]] && break; sleep .1; done
control() { "$pr" control --socket "$dir/pr.sock" --ue 1 --timeout 4s --action "$@"; }
control wait >state.json
jq -e '.ues[0].ready and .ues[0].gnb=="000008"' state.json >/dev/null
# Count GTP-U data without filtering packets or recording payloads.
for ip in 192.0.2.2 192.0.2.3;do
 iptables -A OUTPUT -o core -d "$ip" -p udp --dport 2152
done
counters(){
 iptables -nvxL OUTPUT | awk -v phase="$1" '/dpt:2152/{print "n3",phase,$(NF-2),$1}'
}
nsenter -t "$uepid" -n ping -D -I 10.45.0.2 -i .005 -W 1 10.45.0.1 >echo.log &
probe=$!
sleep .4
counters initial
echo "case $mode $scenario $fault $interval $rounds"
case "$fault" in
 offline|expired|both|revokeddown)
  if [[ $fault == revokeddown ]];then
   curl -fsS -X POST -H "Authorization: Bearer $saved_admin" http://127.0.0.1:8088/v1/nfs/AMF/amf-001/revoke >revoked.json
   echo "revoked $(date +%s.%N)"
  fi
  kill "$pdp_pid"
  wait "$pdp_pid" || :
  if [[ $fault == both ]];then kill "$standby_pid";wait "$standby_pid" || :;fi
  echo "offline $(date +%s.%N)"
  if [[ $fault == expired ]];then sleep 2;fi
  ;;
 revoke|stale)
  curl -fsS -X POST -H "Authorization: Bearer $saved_admin" http://127.0.0.1:8088/v1/nfs/AMF/amf-001/revoke >revoked.json
  echo "revoked $(date +%s.%N)"
  if [[ $fault == stale ]];then sleep 2;fi
  ;;
esac
event() {
 local target=$1 rc=0
 echo "event $target $(date +%s.%N)"
 if [[ $scenario == fixed ]];then sleep 1;else
  control "$scenario" --target "$target" >state.json 2>err || rc=$?
 fi
 echo "ack $rc $(date +%s.%N)"
 sleep "$interval"
 control inspect >post.json 2>/dev/null || echo '{}' >post.json
 jq -r '["state",.ues[0].gnb,.ues[0].ready,.ues[0].active_pdu_sessions[0]]|@tsv' post.json
}
for ((i=1;i<=rounds;i++));do
 target=$(printf '00000%d' "$((8+i%2))")
 event "$target"
done
case "$fault" in
 offline|expired|both|revokeddown)
  ZT_ADMIN_TOKEN="$saved_admin" ZT_PEP_TOKEN="$saved_pep" "$root/bin/pdp" >restart.log 2>&1 &
  for i in {1..50};do curl -fsS http://127.0.0.1:8088/healthz >/dev/null 2>&1 && break; sleep .05; done
  curl -fsS http://127.0.0.1:8088/healthz >/dev/null
  counters restored
  echo "recovered $(date +%s.%N)"
  sleep 1
  control inspect >post.json 2>/dev/null || echo '{}' >post.json
  jq -r '["after",.ues[0].gnb,.ues[0].ready,.ues[0].active_pdu_sessions[0]]|@tsv' post.json
  ;;
esac
counters end
echo "end $(date +%s.%N)"
kill -INT "$probe" || :
wait "$probe" || :
awk '/Initiating (NGAP|Xn) UE Handover/{print "start",$1} /Initiating Handover Notify|Handover completed successfully/{print "finish",$1}' pr.log
echo "parse_errors $(grep -c 'cannot parse HTTP response' amf.log || :)"
if [[ -f pep.log ]]; then grep 'metric via' pep.log || :;fi
awk '/icmp_seq=/{gsub(/\[|\]/,"",$1);sub("icmp_seq=","",$6); sub("time=","",$8); print "ping",$1,$6,$8} /packets transmitted|^rtt/{print}' echo.log
