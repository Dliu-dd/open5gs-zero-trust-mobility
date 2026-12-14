package tests

import (
	"encoding/json"
	"testing"

	"open5gs-zero-trust/internal/policy"
)

func TestMatch(t *testing.T) {
	for _, tc := range []struct {
		pattern, path string
		want          bool
	}{
		{"/a/*", "/a", true}, {"/a/*", "/a/b", true}, {"/a/*", "/ab", false},
		{"/a/{ref}/modify", "/a/42/modify", true}, {"/a/{ref}/modify", "/a/text/modify", false},
		{"/a/{ref}/modify", "/a/42/modify/x", false}, {"/a", "/ab", false},
	} {
		req := policy.Request{SourceType: "AMF", SourceInstance: "one", TargetType: "SMF", Service: "s", Method: "POST", Path: tc.path}
		allow := policy.Rule{ID: "match", Enabled: true, SourceType: req.SourceType, TargetType: req.TargetType, Service: req.Service, Method: req.Method, Path: tc.pattern, Effect: "allow"}
		if policy.Evaluate(req, []policy.Rule{allow}, false, 1).Allow != tc.want {
			t.Errorf("%s vs %s", tc.pattern, tc.path)
		}
	}
}
func TestPrecedence(t *testing.T) {
	var p policy.Rule
	if err := json.Unmarshal([]byte(`{"id":"a","source_type":"AMF","source_instance":"one","target_type":"SMF","service":"s","method":"POST","path":"/a/*","effect":"allow"}`), &p); err != nil {
		t.Fatal(err)
	}
	r := policy.Request{SourceType: "AMF", SourceInstance: "one", TargetType: "SMF", Service: "s", Method: "POST", Path: "/a/b"}
	check := func(want string, allow bool, rules ...policy.Rule) {
		t.Helper()
		d := policy.Evaluate(r, rules, false, 1)
		if d.MatchedID() != want || d.Allow != allow {
			t.Fatalf("%+v, want %q", d, want)
		}
	}
	check("", false)
	check("a", true, p)
	b := p
	b.ID = "b"
	check("b", true, p, b)
	p.Priority = 10
	check("a", true, p, b)
	b.Effect = "deny"
	b.Priority = -100
	b.ID = "b-deny"
	check("b-deny", false, p, b)
	b.Enabled = false
	check("a", true, p, b)
	r.SourceInstance = "two"
	check("", false, p)
	r.SourceInstance = "one"
	r.Method = "DELETE"
	check("", false, p)
}
