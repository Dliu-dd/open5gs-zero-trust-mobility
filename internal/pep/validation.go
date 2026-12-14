package pep

import (
	"crypto/x509"
	"errors"
	"path"
	"strings"
)

// The TLS stack has already verified this certificate against PEP_CLIENT_CA.
// A single, unambiguous URI SAN supplies the NF identity.
func NFIdentity(cert *x509.Certificate) (string, string, error) {
	if cert == nil || len(cert.URIs) != 1 {
		return "", "", errors.New("exactly one URI SAN required")
	}
	u := cert.URIs[0]
	parts := strings.Split(u.Path, "/")
	if u.Scheme != "spiffe" || u.Host != "open5gs.local" || u.RawQuery != "" || u.Fragment != "" ||
		len(parts) != 4 || parts[0] != "" || parts[1] != "nf" || parts[2] == "" || parts[3] == "" ||
		strings.ContainsAny(parts[2]+parts[3], "%\\") {
		return "", "", errors.New("invalid NF URI SAN")
	}
	return parts[2], parts[3], nil
}

func SafePath(p string, escaped string) bool {
	return strings.HasPrefix(p, "/") && escaped == p && path.Clean(p) == p && !strings.Contains(p, "//")
}
