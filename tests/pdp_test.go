package tests

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"open5gs-zero-trust/internal/pdp"
)

const rule = `{"id":"a","source_type":"AMF","target_type":"SMF","service":"s","method":"POST","path":"/a","effect":"allow"}`
const request = `{"source_type":"AMF","source_instance":"one","target_type":"SMF","service":"s","method":"POST","path":"/a"}`

func TestAuthorizationLifecycle(t *testing.T) {
	s := newStore(t, filepath.Join(t.TempDir(), "test.db"))
	admin, pep := strings.Repeat("a", 32), strings.Repeat("b", 32)
	h := pdp.Handler(s, admin, pep)
	call := func(method, path, token, body string, status int, contains string) {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status || !json.Valid(w.Body.Bytes()) || !strings.Contains(w.Body.String(), contains) {
			t.Fatalf("%s %s: %d %s", method, path, w.Code, w.Body.String())
		}
	}
	const policies = "/v1/policies"
	const auth = "/v1/authorize"
	const nf = "/v1/nfs/AMF/one/"
	call("GET", policies, pep, "", 401, "")
	call("POST", auth, admin, request, 401, "")
	call("POST", auth, pep, request, 200, "no_matching_policy")
	call("POST", auth, pep, request+"{}", 422, "")
	for _, bad := range []string{`"extra":1`, `"enabled":null`, `"priority":false`, `"source_instance":""`} {
		call("POST", policies, admin, rule[:len(rule)-1]+","+bad+"}", 422, "")
	}
	call("POST", policies, admin, rule, 201, `"version":1`)
	call("GET", policies, admin, "", 200, `"enabled":true`)
	call("POST", auth, pep, request, 200, `"allow":true`)
	call("POST", nf+"revoke", admin, "", 200, `"version":2`)
	call("GET", "/v1/nfs", admin, "", 200, `"instance":"one"`)
	call("POST", auth, pep, request, 200, `"reason":"revoked"`)
	call("GET", "/v1/audit-logs?limit=1", admin, "", 200, `"policy_id":null`)
	call("POST", nf+"restore", admin, "", 200, `"version":3`)
	call("POST", auth, pep, request, 200, `"allow":true`)
	call("PUT", policies+"/b", admin, rule, 422, "")
	call("PUT", policies+"/a", admin, strings.Replace(rule, "allow", "deny", 1), 200, `"version":4`)
	call("POST", auth, pep, request, 200, `"allow":false`)
	s.Close()
	call("POST", auth, pep, request, 503, "decision unavailable")
}
