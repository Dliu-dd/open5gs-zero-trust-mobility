package sqlite

import (
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"

	"open5gs-zero-trust/internal/policy"
)

//go:embed schema.sql
var schema string
var (
	ErrMissing = errors.New("policy not found")
	ErrExists  = errors.New("policy exists")
)

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA busy_timeout=5000; PRAGMA journal_mode=WAL;" + schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) transaction(fn func(*sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func version(tx *sql.Tx) (int, error) {
	var v int
	err := tx.QueryRow("SELECT value FROM meta WHERE key='version'").Scan(&v)
	return v, err
}

func insert(tx *sql.Tx, p policy.Rule) error {
	b, err := json.Marshal(p)
	if err != nil {
		return err
	}
	result, err := tx.Exec("INSERT INTO policies(id,body) VALUES(?,?) ON CONFLICT(id) DO NOTHING", p.ID, string(b))
	if err != nil {
		return err
	}
	if n, err := result.RowsAffected(); err != nil {
		return err
	} else if n == 0 {
		return ErrExists
	}
	return nil
}

func (s *Store) Seed(data []byte) error {
	var rules []policy.Rule
	if err := json.Unmarshal(data, &rules); err != nil {
		return err
	}
	if len(rules) == 0 {
		return errors.New("empty seed")
	}
	return s.transaction(func(tx *sql.Tx) error {
		var count int
		if err := tx.QueryRow("SELECT COUNT(*) FROM policies").Scan(&count); err != nil {
			return err
		}
		if count != 0 {
			return errors.New("database already has policies")
		}
		for _, p := range rules {
			if err := insert(tx, p); err != nil {
				return err
			}
		}
		_, err := tx.Exec("UPDATE meta SET value=value+? WHERE key='version'", len(rules))
		return err
	})
}

func (s *Store) change(fn func(*sql.Tx) error) (int, error) {
	var v int
	err := s.transaction(func(tx *sql.Tx) error {
		if err := fn(tx); err != nil {
			return err
		}
		return tx.QueryRow("UPDATE meta SET value=value+1 WHERE key='version' RETURNING value").Scan(&v)
	})
	return v, err
}

func (s *Store) Put(p policy.Rule, replace bool) (int, error) {
	return s.change(func(tx *sql.Tx) error {
		if !replace {
			return insert(tx, p)
		}
		b, err := json.Marshal(p)
		if err != nil {
			return err
		}
		return requireRow(tx.Exec("UPDATE policies SET body=? WHERE id=?", string(b), p.ID))
	})
}

func requireRow(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n == 0 {
		return ErrMissing
	}
	return err
}

func (s *Store) Remove(id string) (int, error) {
	return s.change(func(tx *sql.Tx) error { return requireRow(tx.Exec("DELETE FROM policies WHERE id=?", id)) })
}

func (s *Store) SetRevoked(typ, id string, revoke bool) (int, error) {
	return s.change(func(tx *sql.Tx) error {
		q := "DELETE FROM revoked WHERE nf_type=? AND instance=?"
		if revoke {
			q = "INSERT OR IGNORE INTO revoked VALUES(?,?)"
		}
		_, err := tx.Exec(q, typ, id)
		return err
	})
}

type NF struct {
	Type     string `json:"nf_type"`
	Instance string `json:"instance"`
}

func (s *Store) Revoked() ([]NF, error) {
	rows, err := s.db.Query("SELECT nf_type,instance FROM revoked ORDER BY nf_type,instance")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []NF{}
	for rows.Next() {
		var n NF
		if err := rows.Scan(&n.Type, &n.Instance); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func rules(tx *sql.Tx) ([]policy.Rule, error) {
	rows, err := tx.Query("SELECT body FROM policies ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []policy.Rule{}
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, err
		}
		var p policy.Rule
		if err := json.Unmarshal(data, &p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

type Snapshot struct {
	Version  int           `json:"version"`
	Policies []policy.Rule `json:"policies"`
}

func (s *Store) List() (Snapshot, error) {
	var out Snapshot
	err := s.transaction(func(tx *sql.Tx) error {
		var err error
		if out.Version, err = version(tx); err != nil {
			return err
		}
		out.Policies, err = rules(tx)
		return err
	})
	return out, err
}

// Never return an allow until the matching audit entry has committed.
func (s *Store) Authorize(r policy.Request) (policy.Decision, error) {
	var d policy.Decision
	err := s.transaction(func(tx *sql.Tx) error {
		v, err := version(tx)
		if err != nil {
			return err
		}
		var revoked bool
		if err = tx.QueryRow("SELECT EXISTS(SELECT 1 FROM revoked WHERE nf_type=? AND instance=?)", r.SourceType, r.SourceInstance).Scan(&revoked); err != nil {
			return err
		}
		var ps []policy.Rule
		if !revoked {
			ps, err = rules(tx)
			if err != nil {
				return err
			}
		}
		d = policy.Evaluate(r, ps, revoked, v)
		body, err := json.Marshal(r)
		if err != nil {
			return err
		}
		_, err = tx.Exec("INSERT INTO audit(at,request,allow,reason,policy_id,policy_version) VALUES(?,?,?,?,?,?)", time.Now().UTC().Format(time.RFC3339Nano), string(body), d.Allow, d.Reason, d.PolicyID, v)
		return err
	})
	if err != nil {
		return policy.Decision{}, err
	}
	return d, nil
}

type Entry struct {
	ID      int64           `json:"id"`
	At      string          `json:"at"`
	Request json.RawMessage `json:"request"`
	policy.Decision
}

func (s *Store) Audit(limit int) ([]Entry, error) {
	rows, err := s.db.Query("SELECT id,at,request,allow,reason,policy_id,policy_version FROM audit ORDER BY id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var body string
		if err := rows.Scan(&e.ID, &e.At, &body, &e.Allow, &e.Reason, &e.PolicyID, &e.PolicyVersion); err != nil {
			return nil, err
		}
		e.Request = json.RawMessage(body)
		out = append(out, e)
	}
	return out, rows.Err()
}
