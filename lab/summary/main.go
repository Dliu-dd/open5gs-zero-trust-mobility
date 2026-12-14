// Convert completed lab runs into CSV without copying host logs or subscriber identifiers.
package main

import (
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

func check(err error) {
	if err != nil {
		panic(err)
	}
}
func number(s string) float64 { v, err := strconv.ParseFloat(s, 64); check(err); return v }
func fmt3(x float64) string   { return fmt.Sprintf("%.3f", x) }
func median(x []float64) string {
	if len(x) == 0 {
		return ""
	}
	y := slices.Clone(x)
	slices.Sort(y)
	return fmt3((y[(len(y)-1)/2] + y[len(y)/2]) / 2)
}
func table(name, header string) *csv.Writer {
	f, e := os.Create(name + ".csv")
	check(e)
	w := csv.NewWriter(f)
	check(w.Write(strings.Fields(header)))
	return w
}
func fields(s string) map[string]string {
	m := map[string]string{}
	for _, v := range strings.Fields(s) {
		k, v, ok := strings.Cut(v, "=")
		if ok {
			m[k] = v
		}
	}
	return m
}
func read(path string) []string {
	data, e := os.ReadFile(path)
	check(e)
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}
func ms(s string) float64 {
	t, e := time.Parse(time.RFC3339Nano, s)
	check(e)
	return float64(t.UnixMilli())
}
func write(w *csv.Writer, values ...any) {
	row := []string{}
	for _, v := range values {
		row = append(row, fmt.Sprint(v))
	}
	check(w.Write(row))
}

type event struct {
	target, state, ready, pdu, rc string
	at                            float64
	start, finish                 float64
}

func mobility(path string, summary, events, metrics, probes, n3 *csv.Writer) {
	id := strings.TrimSuffix(filepath.Base(path), ".txt")
	var parseErrors string
	var mode, scenario, fault, pause, after string
	var ev []event
	var times, periods, primary []float64
	var tx, rx, ok, hits, backup, fail, deny, attempts int
	var maxgap, last, end, restore float64
	var sequence int
	for _, line := range read(path) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "n3":
			write(n3, id, f[1], f[2], f[3])
		case "parse_errors":
			parseErrors = f[1]
		case "case":
			mode, scenario, fault, pause = f[1], f[2], f[3], f[4]
		case "event":
			ev = append(ev, event{target: f[1], at: number(f[2]) * 1000})
		case "ack":
			ev[len(ev)-1].rc = f[1]
		case "state":
			e := &ev[len(ev)-1]
			if len(f) >= 3 {
				e.state, e.ready = f[1], f[2]
			}
			if len(f) >= 4 {
				e.pdu = f[3]
			}
		case "after":
			after = strings.Join(f[1:], "/")
		case "recovered":
			restore = number(f[1]) * 1000
		case "end":
			end = number(f[1]) * 1000
		case "start", "finish":
			t := ms(f[1])
			for j := len(ev) - 1; j >= 0; j-- {
				if t >= ev[j].at-1 {
					if f[0] == "start" {
						ev[j].start = t
					} else {
						ev[j].finish = t
					}
					break
				}
			}
		case "ping":
			t := number(f[1]) * 1000
			if last != 0 {
				maxgap = max(maxgap, t-last)
			}
			last = t
			write(probes, id, f[2], fmt3(t-ev[0].at), f[3])
		default:
			if strings.Contains(line, "packets transmitted") {
				tx = int(number(f[0]))
				rx = int(number(f[3]))
			}
			if !strings.Contains(line, "metric via=") {
				continue
			}
			m := fields(line)
			sequence++
			write(metrics, id, sequence, m["via"], m["us"], m["ok"], m["allow"], m["reason"])
			if sequence <= 2 {
				continue
			}
			attempts++
			if m["ok"] != "true" {
				fail++
				continue
			}
			if m["allow"] == "false" {
				deny++
			}
			switch m["via"] {
			case "primary":
				primary = append(primary, number(m["us"])/1000)
			case "lease":
				hits++
			case "standby":
				backup++
			}
		}
	}
	if tx == 0 || len(ev) == 0 || end == 0 || last == 0 {
		panic("incomplete " + path)
	}
	if scenario == "fixed" {
		ev = nil
	}
	for j, e := range ev {
		duration := ""
		if e.finish >= e.start && e.start > 0 {
			duration = fmt3(e.finish - e.start)
		}
		if j > 0 {
			periods = append(periods, e.at-ev[j-1].at)
		}
		success := e.rc == "0" && e.state == e.target && e.ready == "true" && e.pdu == "1" && duration != ""
		if success {
			ok++
			times = append(times, e.finish-e.start)
		}
		write(events, id, j+1, e.target, e.rc, e.state, e.ready, e.pdu, duration, success, fmt3(e.at-ev[0].at))
	}
	recovery := ""
	if restore != 0 {
		recovery = fmt3(end - restore)
	}
	write(summary, id, mode, scenario, fault, pause, median(periods), len(ev), ok, median(times), tx, tx-rx, fmt3(100*float64(tx-rx)/float64(tx)), fmt3(maxgap), fmt3(max(0, end-last)), attempts, median(primary), hits, backup, fail, deny, after, recovery, parseErrors)
}
func stationary(path string, w *csv.Writer) {
	var start, finish time.Time
	var rtt, mbps, cpu, rss, extra, count string
	var auth []string
	for _, line := range read(path) {
		if strings.Contains(line, "Registration is successful") || strings.Contains(line, "PDU Session establishment is successful") {
			t, err := time.Parse("2006-01-02 15:04:05.000", line[1:24])
			check(err)
			if strings.Contains(line, "Registration") {
				start = t
			} else {
				finish = t
			}
		}
		if strings.HasPrefix(line, "rtt ") {
			rtt = strings.Split(strings.Split(line, " = ")[1], "/")[1]
		}
		if strings.Contains(line, "metric via=") {
			auth = append(auth, fields(line)["us"])
		}
		if strings.HasPrefix(line, "tcp_bytes=") {
			mbps = fields(line)["mbps"]
		}
		if strings.HasPrefix(line, "nf_count=") {
			m := fields(line)
			cpu, rss, extra, count = m["cpu_ms"], m["rss_mib"], m["zt_rss_mib"], m["nf_count"]
		}
	}
	if start.IsZero() || finish.IsZero() || rtt == "" || mbps == "" || count == "" {
		panic("incomplete " + path)
	}
	f := strings.Split(strings.TrimSuffix(filepath.Base(path), ".txt"), "-")
	auth = append(auth, "", "")
	write(w, f[0], f[1], finish.Sub(start).Milliseconds(), rtt, mbps, cpu, rss, extra, count, auth[0], auth[1])
}
func main() {
	if len(os.Args) < 2 {
		panic("summary RUN_DIRECTORY ...")
	}
	summary := table("matrix", "run mode scenario fault pause_s median_period_ms events confirmed median_signal_ms tx lost lost_pct max_reply_gap_ms trailing_silence_ms decisions_after_setup primary_median_ms hits standby errors denies post_restore_state restore_observation_ms parse_errors")
	events := table("events", "run n requested_gnb cli_exit gnb ready pdu signal_ms confirmed relative_ms")
	n3 := table("n3", "run phase destination cumulative_packets")
	checks := table("checks", "run outcome")
	metrics := table("decisions", "run n via us ok allow reason")
	probes := table("probes", "run sequence relative_ms rtt_ms")
	stat := table("stationary", "pair mode registration_to_pdu_ms ping_mean_ms tcp_mbps cpu_ms rss_mib zt_rss_mib processes create_us modify_us")
	for _, dir := range os.Args[1:] {
		files, e := filepath.Glob(filepath.Join(dir, "*.txt"))
		check(e)
		for _, path := range files {
			if filepath.Base(path) == "revoked.txt" {
				lines := read(path)
				if lines[len(lines)-1] != "AMF revoked, SM context denied" {
					panic("missing revocation evidence")
				}
				write(checks, "stationary-revoked", lines[len(lines)-1])
				continue
			}
			if filepath.Base(dir) == "stationary" {
				stationary(path, stat)
			} else {
				mobility(path, summary, events, metrics, probes, n3)
			}
		}
	}
	for _, w := range []*csv.Writer{summary, events, metrics, probes, stat, n3, checks} {
		w.Flush()
		check(w.Error())
	}
}
