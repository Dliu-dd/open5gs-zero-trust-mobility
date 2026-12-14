package tests

import (
	"database/sql"
	"path/filepath"
	"testing"

	"open5gs-zero-trust/internal/pdp/sqlite"
	"open5gs-zero-trust/internal/policy"
)

func newStore(t *testing.T, path string) *sqlite.Store {
	t.Helper()
	s, err := sqlite.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func TestSeedAtomic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s := newStore(t, path)
	if s.Seed([]byte("["+rule+","+rule+"]")) == nil {
		t.Fatal("duplicate accepted")
	}
	data := []byte("[" + rule + "]")
	if err := s.Seed(data); err != nil {
		t.Fatal(err)
	}
	if s.Seed(data) == nil {
		t.Fatal("reseeded")
	}
	list, err := s.List()
	if err != nil || list.Version != 1 || len(list.Policies) != 1 {
		t.Fatal(list, err)
	}
}

func TestAuditFailureDenies(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	s := newStore(t, path)
	if err := s.Seed([]byte("[" + rule + "]")); err != nil {
		t.Fatal(err)
	}
	req := policy.Request{SourceType: "AMF", SourceInstance: "one", TargetType: "SMF", Service: "s", Method: "POST", Path: "/a"}
	if d, err := s.Authorize(req); err != nil || !d.Allow {
		t.Fatal(d, err)
	}
	// Simulate an audit write failure on this test's private database.
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec("DROP TABLE audit"); err != nil {
		t.Fatal(err)
	}
	if d, err := s.Authorize(req); err == nil || d.Allow {
		t.Fatal(d, err)
	}
}
