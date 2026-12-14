package tests

import (
	"crypto/x509"
	"net/url"
	"testing"

	"open5gs-zero-trust/internal/pep"
)

func TestNFIdentity(t *testing.T) {
	u, _ := url.Parse("spiffe://open5gs.local/nf/AMF/amf-001")
	typ, id, err := pep.NFIdentity(&x509.Certificate{URIs: []*url.URL{u}})
	if err != nil || typ != "AMF" || id != "amf-001" {
		t.Fatalf("identity: %q %q %v", typ, id, err)
	}
	bad, _ := url.Parse("spiffe://evil.local/nf/AMF/amf-001")
	if _, _, err := pep.NFIdentity(&x509.Certificate{URIs: []*url.URL{bad}}); err == nil {
		t.Fatal("accepted bad trust domain")
	}
}

func TestSafePath(t *testing.T) {
	if !pep.SafePath("/nsmf-pdusession/v1/sm-contexts", "/nsmf-pdusession/v1/sm-contexts") {
		t.Fatal("normal path rejected")
	}
	for _, p := range []string{"/a/../b", "/a//b", "/a/./b"} {
		if pep.SafePath(p, p) {
			t.Fatalf("accepted %s", p)
		}
	}
	if pep.SafePath("/a/b", "/a%2Fb") {
		t.Fatal("accepted encoded slash")
	}
}
