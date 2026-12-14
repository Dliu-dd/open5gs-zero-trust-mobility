#!/usr/bin/env bash
set -euo pipefail

out="${1:-pki/generated}"
mkdir -p "$out"
chmod 700 "$out"
openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$out/ca.key" >/dev/null 2>&1
openssl req -x509 -new -sha256 -days 30 -key "$out/ca.key" -subj '/CN=Open5GS ZT lab CA' -out "$out/ca.crt"

issue() {
  local name="$1" san="$2" usage="$3"
  openssl genpkey -algorithm RSA -pkeyopt rsa_keygen_bits:2048 -out "$out/$name.key" >/dev/null 2>&1
  openssl req -new -sha256 -key "$out/$name.key" -subj "/CN=$name" -out "$out/$name.csr"
  printf 'subjectAltName=%s\nextendedKeyUsage=%s\n' "$san" "$usage" > "$out/$name.ext"
  openssl x509 -req -sha256 -days 30 -in "$out/$name.csr" -CA "$out/ca.crt" -CAkey "$out/ca.key" \
    -CAcreateserial -extfile "$out/$name.ext" -out "$out/$name.crt" >/dev/null 2>&1
  rm "$out/$name.csr" "$out/$name.ext"
  chmod 600 "$out/$name.key"
}

issue pep "IP:${PEP_CERT_IP:-127.0.0.30}" serverAuth
issue amf-001 'URI:spiffe://open5gs.local/nf/AMF/amf-001' clientAuth
issue smf-001 'URI:spiffe://open5gs.local/nf/SMF/smf-001' clientAuth
chmod 600 "$out/ca.key"
echo "lab certificates generated in $out (30 day validity)"
