package tests

import (
	"open5gs-zero-trust/internal/pep"
	"open5gs-zero-trust/internal/policy"
	"testing"
	"time"
)

func TestLeaseScopeAndExpiry(t *testing.T) {
	var l pep.Lease
	now := time.Now()
	r := policy.Request{SourceInstance: "one", Method: "POST", Service: "nsmf-pdusession", Path: "/sm-contexts/1/modify"}
	l.Remember(r, policy.Decision{Allow: true}, now)
	if _, hit := l.Lookup(r, now.Add(time.Second)); !hit {
		t.Fatal("expected hit")
	}
	for _, k := range []string{"SourceInstance", "Path"} {
		other := r
		if k == "SourceInstance" {
			other.SourceInstance = "two"
		} else {
			other.Path = "/sm-contexts/2/modify"
		}
		if _, hit := l.Lookup(other, now); hit {
			t.Fatal(k)
		}
	}
	if _, hit := l.Lookup(r, now.Add(2*time.Second)); hit {
		t.Fatal("extended lease")
	}
	r.Path = "/sm-contexts"
	l.Remember(r, policy.Decision{Allow: true}, now)
	if _, hit := l.Lookup(r, now); hit {
		t.Fatal("cached create")
	}
}
