# Go 1.24+ (remote only)
- SSH dd@100.100.200.103 → `cd ~/workspace && export PATH="$HOME/tools/go/bin:$PATH"`. Local edits and sync only.
- Build → `go build -o bin/ ./cmd/...` (pdp, pep, bridge). Pure Go SQLite, schema in internal/pdp/sqlite/schema.sql.
- Keep Go tests and the mock backend under tests/. Shell entry points go in scripts/. Exercise package APIs only.
- Check → `go test -race ./...`, `go vet ./...`, `bash scripts/smoke_test.sh` (mock backend, loopback 7777/7778/8088).
- PDP → 127.0.0.1:8088. Distinct admin and PEP tokens ≥32 bytes. Seed only empty policy tables.

```bash
export ZT_ADMIN_TOKEN="$(openssl rand -hex 32)" ZT_PEP_TOKEN="$(openssl rand -hex 32)"
export ZT_DB="$PWD/pdp.sqlite3"
bin/pdp seed lab/policies.json
bin/pdp
```

- Shared JSON → internal/policy.Request, Decision. PEP uses verified URI SAN. [Lab](deployment.md).
- Public GET /healthz. PEP POST /v1/authorize.
- Admin GET/POST /v1/policies, PUT/DELETE /v1/policies/{id}, GET /v1/nfs, POST /v1/nfs/{type}/{instance}/{revoke|restore}, GET /v1/audit-logs?limit=100 (1–1000).
- Paths exact, numeric {ref}, subtree /*. Revocation > deny > allow > default deny. Same effect → priority then ID descending.
- ./scripts/sync.sh push or pull → rsync preview to/from ~/workspace only. --apply backs up replacements under destination .sync-backups/. No deletion. Excludes agent-notes, results, runtime, sync.sh. Old ~/open5gs-zero-trust/study-gD8YZizl no longer synced.
- 2026-12-14 remote go test -race ./..., vet, smoke, protected + revoked passed. JSON decisionFailure default removes AMF parse errors, offline HO still times out. ZT_LAB_TEXT_ERRORS=1 for matrix reproduction.
- lab/summary exports runs to CSV in CWD; use fresh output dir. fixed = no HO. Blank counters = unavailable. metrics #1–2 setup, remaining post-setup. No host logs in local results.
