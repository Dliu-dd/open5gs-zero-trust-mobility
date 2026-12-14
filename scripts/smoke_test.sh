#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d)"
chmod 700 "$tmp"
cleanup() {
  for pid in "${pep_pid:-}" "${pdp_pid:-}" "${backend_pid:-}"; do
    if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; fi
  done
  wait 2>/dev/null || true
  rm -rf "$tmp"
}
trap cleanup EXIT

export ZT_DB="$tmp/policies.sqlite3"
export ZT_ADMIN_TOKEN="$(openssl rand -hex 32)"
export ZT_PEP_TOKEN="$(openssl rand -hex 32)"
go_bin="${GO_BIN:-go}"
"$go_bin" build -o "$tmp/" ./cmd/pep ./cmd/pdp ./tests/mockbackend
"$tmp/pdp" seed lab/policies.json
PEP_CERT_IP=127.0.0.1 bash lab/make_certs.sh "$tmp/pki"
"$tmp/pdp" >"$tmp/pdp.log" 2>&1 &
pdp_pid=$!
"$tmp/mockbackend" >"$tmp/backend.log" 2>&1 &
backend_pid=$!

wait_ready() {
  local pid="$1" port="$2" logfile="$3"
  for _ in {1..30}; do
    kill -0 "$pid" 2>/dev/null || break
    if curl --noproxy '*' -fsS --max-time 1 "http://127.0.0.1:$port/healthz" >/dev/null 2>&1; then
      return 0
    fi
    sleep 0.2
  done
  cat "$logfile" >&2
  return 1
}
wait_ready "$pdp_pid" 8088 "$tmp/pdp.log"
wait_ready "$backend_pid" 7778 "$tmp/backend.log"

PEP_LISTEN=127.0.0.1:7777 \
PEP_SERVER_CERT="$tmp/pki/pep.crt" PEP_SERVER_KEY="$tmp/pki/pep.key" \
PEP_CLIENT_CA="$tmp/pki/ca.crt" PEP_PDP_URL=http://127.0.0.1:8088/v1/authorize \
PEP_PDP_TOKEN="$ZT_PEP_TOKEN" PEP_BACKEND_URL=http://127.0.0.1:7778 \
PEP_BACKEND_PROTOCOL=h1 PEP_TARGET_NF_TYPE=SMF PEP_TARGET_NF_INSTANCE=smf-001 \
PEP_SERVICE=nsmf-pdusession "$tmp/pep" >"$tmp/pep.log" 2>&1 &
pep_pid=$!

for _ in {1..30}; do
  if curl --noproxy "*" --http2 -sS --cacert "$tmp/pki/ca.crt" --cert "$tmp/pki/amf-001.crt" \
    --key "$tmp/pki/amf-001.key" -o /dev/null \
    https://127.0.0.1:7777/nsmf-pdusession/v1/sm-contexts 2>/dev/null; then break; fi
  sleep 0.2
done

request() {
  local identity="$1"
  curl --noproxy "*" --http2 -sS --cacert "$tmp/pki/ca.crt" --cert "$tmp/pki/$identity.crt" \
    --key "$tmp/pki/$identity.key" -X POST -o /dev/null -w '%{http_code}' \
    https://127.0.0.1:7777/nsmf-pdusession/v1/sm-contexts
}
expect() {
  local actual="$1" wanted="$2" label="$3"
  if [[ "$actual" != "$wanted" ]]; then
    echo "$label: expected $wanted, got $actual" >&2
    cat "$tmp/pep.log" "$tmp/pdp.log" "$tmp/backend.log" >&2
    exit 1
  fi
  echo "$label: $actual"
}

if curl --noproxy "*" --http2 -sS --cacert "$tmp/pki/ca.crt" -o /dev/null https://127.0.0.1:7777/ 2>"$tmp/no-cert.log"; then exit 1; fi
grep -q 'client didn.t provide a certificate' "$tmp/pep.log" || { cat "$tmp/no-cert.log" "$tmp/pep.log"; exit 1; }
echo 'missing certificate rejected' 
expect "$(request amf-001)" 201 allow
expect "$(request smf-001)" 403 default_deny
curl --noproxy "*" -fsS -X POST -H "Authorization: Bearer $ZT_ADMIN_TOKEN" \
  http://127.0.0.1:8088/v1/nfs/AMF/amf-001/revoke >/dev/null
expect "$(request amf-001)" 403 revoked
curl --noproxy "*" -fsS -X POST -H "Authorization: Bearer $ZT_ADMIN_TOKEN" \
  http://127.0.0.1:8088/v1/nfs/AMF/amf-001/restore >/dev/null
expect "$(request amf-001)" 201 restored
kill "$pdp_pid"
wait "$pdp_pid" 2>/dev/null || true
pdp_pid=""
expect "$(request amf-001)" 503 fail_closed

echo 'smoke test passed'
