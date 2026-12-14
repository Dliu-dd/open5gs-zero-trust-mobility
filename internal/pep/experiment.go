package pep

import (
	"strings"
	"sync"
	"time"

	"open5gs-zero-trust/internal/policy"
)

// Lease is an opt-in lab comparison for one UE. It does not track policy
// invalidations. Hits are logged at the PEP and never extend the deadline.
type Lease struct {
	mu       sync.Mutex
	key      policy.Request
	decision policy.Decision
	deadline time.Time
}

func (l *Lease) Lookup(k policy.Request, now time.Time) (policy.Decision, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if k == l.key && now.Before(l.deadline) {
		return l.decision, true
	}
	return policy.Decision{}, false
}
func (l *Lease) Remember(k policy.Request, d policy.Decision, started time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !d.Allow {
		l.deadline = time.Time{}
		return
	}
	if k.Method == "POST" && k.Service == "nsmf-pdusession" && strings.HasSuffix(k.Path, "/modify") {
		l.key, l.decision, l.deadline = k, d, started.Add(2*time.Second)
	}
}
