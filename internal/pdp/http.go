package pdp

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"unicode/utf8"

	"open5gs-zero-trust/internal/pdp/sqlite"
	"open5gs-zero-trust/internal/policy"
)

type object map[string]any

func send(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func fail(w http.ResponseWriter, status int, detail string) {
	send(w, status, object{"detail": detail})
}

func respond(w http.ResponseWriter, status int, body any, err error) {
	switch err {
	case nil:
		send(w, status, body)
	case sqlite.ErrMissing:
		fail(w, 404, err.Error())
	case sqlite.ErrExists:
		fail(w, 409, err.Error())
	default:
		fail(w, 503, "decision unavailable")
	}
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if dec.Decode(v) != nil || dec.Decode(new(any)) != io.EOF {
		fail(w, 422, "invalid request")
		return false
	}
	return true
}

func authenticated(token string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if len(token) < 32 || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			fail(w, 401, "unauthorized")
			return
		}
		next(w, r)
	}
}

func Handler(s *sqlite.Store, adminToken, pepToken string) http.Handler {
	mux := http.NewServeMux()
	admin := func(pattern string, f http.HandlerFunc) { mux.HandleFunc(pattern, authenticated(adminToken, f)) }
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { send(w, 200, object{"status": "ok"}) })
	mux.HandleFunc("POST /v1/authorize", authenticated(pepToken, func(w http.ResponseWriter, r *http.Request) {
		var req policy.Request
		if !decode(w, r, &req) {
			return
		}
		if !req.Valid() {
			fail(w, 422, "missing decision attributes")
			return
		}
		d, err := s.Authorize(req)
		respond(w, 200, d, err)
	}))
	admin("GET /v1/policies", func(w http.ResponseWriter, r *http.Request) {
		list, err := s.List()
		respond(w, 200, list, err)
	})
	save := func(w http.ResponseWriter, r *http.Request) {
		var p policy.Rule
		if !decode(w, r, &p) {
			return
		}
		update := r.Method == http.MethodPut
		status := 201
		if update {
			if r.PathValue("id") != p.ID {
				fail(w, 422, "policy ID mismatch")
				return
			}
			status = 200
		}
		v, err := s.Put(p, update)
		respond(w, status, object{"version": v}, err)
	}
	admin("POST /v1/policies", save)
	admin("PUT /v1/policies/{id}", save)
	admin("DELETE /v1/policies/{id}", func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Remove(r.PathValue("id"))
		respond(w, 200, object{"version": v}, err)
	})
	for _, action := range []string{"revoke", "restore"} {
		admin("POST /v1/nfs/{type}/{instance}/"+action, func(w http.ResponseWriter, r *http.Request) {
			typ, id := r.PathValue("type"), r.PathValue("instance")
			if utf8.RuneCountInString(typ) > 256 || utf8.RuneCountInString(id) > 256 {
				fail(w, 422, "invalid NF identity")
				return
			}
			v, err := s.SetRevoked(typ, id, action == "revoke")
			respond(w, 200, object{"version": v}, err)
		})
	}
	admin("GET /v1/nfs", func(w http.ResponseWriter, r *http.Request) {
		list, err := s.Revoked()
		respond(w, 200, object{"revoked": list}, err)
	})
	admin("GET /v1/audit-logs", func(w http.ResponseWriter, r *http.Request) {
		n := 100
		if q := r.URL.Query(); q.Has("limit") {
			var err error
			n, err = strconv.Atoi(q.Get("limit"))
			if err != nil || n < 1 || n > 1000 {
				fail(w, 422, "invalid limit")
				return
			}
		}
		entries, err := s.Audit(n)
		respond(w, 200, entries, err)
	})
	return mux
}
