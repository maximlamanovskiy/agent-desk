package resources

import (
	"agent-desk/internal/contract"
	"crypto/rand"
	"database/sql"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	_ "github.com/ncruces/go-sqlite3/driver"
	_ "github.com/ncruces/go-sqlite3/embed"
)

func TestPollReapsOnlyContestedClaims(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	s := Scope{Profile: t.TempDir(), Open: map[string]int64{"owner": 2}}
	head, tail := s.waiter(t), s.waiter(t)
	tx := claimsTx(t)
	if _, err := tx.ExecContext(ctx, "INSERT INTO resources(name,description,capacity) VALUES('tests','All projects',1),('build','Build',1)"); err != nil {
		t.Fatal(err)
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO resource_claims(id,name,owner,generation,kind,reason) VALUES
 ('other','build','owner',1,'manual',''),
 ('holder','tests','owner',1,'manual',''),
 ('abandoned','tests','owner',1,'wait',''),
 (?1,'tests','owner',2,'wait',''),
 ('later','tests','owner',1,'wait',''),
 (?2,'tests','owner',2,'wait','')`, head.Key, tail.Key)
	if err != nil {
		t.Fatal(err)
	}
	poll := func(c contract.Command, status string) {
		t.Helper()
		r, err := s.Apply(ctx, tx, c)
		if err != nil || r["status"] != status {
			t.Fatalf("poll expected %s, got %v (%v)", status, r, err)
		}
	}
	poll(tail, "waiting")
	checkSequence(t, tx, "1,2,4,5,6")
	poll(head, "running")
	checkSequence(t, tx, "1,4,5,6")
	if err = s.Reap(ctx, tx); err != nil {
		t.Fatal(err)
	}
	checkSequence(t, tx, "4,6")
}

func claimsTx(t *testing.T) *sql.Tx {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	tx, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { tx.Rollback() })
	for _, stmt := range []string{Schema, ClaimsSchema, ClaimIndex} {
		if _, err = tx.ExecContext(t.Context(), stmt); err != nil {
			t.Fatal(err)
		}
	}
	return tx
}

func (s Scope) waiter(t *testing.T) contract.Command {
	t.Helper()
	id := rand.Text()
	f, err := os.Create(filepath.Join(s.Profile, "job-"+id))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	return contract.Command{Actor: "owner", Op: "resourceRun", Key: id, Fields: map[string]string{"job": id, "name": "tests", "mode": "wait", "resume": "true"}}
}

func checkSequence(t *testing.T, tx *sql.Tx, want string) {
	t.Helper()
	var got string
	if err := tx.QueryRowContext(t.Context(), "SELECT group_concat(seq ORDER BY seq) FROM resource_claims").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("claim sequence %q, want %q", got, want)
	}
}
