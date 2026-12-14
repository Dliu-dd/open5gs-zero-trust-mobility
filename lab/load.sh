# Source from the disposable lab only. Cumulative CPU excludes traffic generator.
sample() {
 local pid
 for pid in $(jobs -pr);do
  if [[ -r /proc/$pid/stat ]];then
   awk '$2~/^\((open5gs-.*d|pep|bridge|pdp)\)$/{print $2, $14+$15, $24}' "/proc/$pid/stat"
  fi
 done
}
sample >before.txt
"$root/bin/flow" receive >tcp.txt &
receiver=$!
sleep .15
ue_net "$root/bin/flow" send
wait "$receiver"
sample >after.txt
cat tcp.txt
awk -v hz="$(getconf CLK_TCK)" -v page="$(getconf PAGESIZE)" '
NR==FNR{prev[$1]=$2;next}
($1 in prev){cpu+=$2-prev[$1];rss+=$3;count++;if ($1~/^\((pep|pdp|bridge)\)$/){extra+=$3}}
END{printf "nf_count=%d cpu_ms=%.2f rss_mib=%.2f zt_rss_mib=%.2f\n",count,1000*cpu/hz,rss*page/1048576,extra*page/1048576}' before.txt after.txt
