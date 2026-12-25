package composition

import (
	"agent-desk/internal/codex"
	"agent-desk/internal/contract"
	"agent-desk/internal/sessions"
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

type resourceFixture struct {
	*testing.T
	*Desk
}

func resourceDesk(t *testing.T) resourceFixture {
	t.Helper()
	r := resourceFixture{t, databaseFor(t)}
	r.Profile = t.TempDir()
	r.RequireConnection = true
	for _, actor := range []string{"a", "b", "c"} {
		r.event(actor, "SessionStart", "test")
	}
	r.must(resourceCommand("a", "createResource", map[string]string{"description": "Tests"}))
	return r
}

func resourceCommand(actor, op string, fields map[string]string) contract.Command {
	fields["name"] = "tests"
	return contract.Command{Actor: actor, Op: op, Key: rand.Text(), Fields: fields}
}

func (r resourceFixture) must(c contract.Command) contract.Result {
	r.Helper()
	res, err := r.Call(r.Context(), c)
	if err != nil {
		r.Fatal(c.Op, err)
	}
	return res
}

func (r resourceFixture) event(actor, event, conn string) {
	r.Helper()
	r.must(contract.Command{Actor: actor, Op: "observe", Key: rand.Text(), Fields: map[string]string{"event": event, "connectionId": conn, "agent": "codex"}})
}

func TestResourceAuthority(t *testing.T) {
	t.Parallel()
	r := resourceDesk(t)
	r.must(r.userEdit("setResourceLimit"))
	for _, op := range []string{"createResource", "setResourceLimit", "deleteResource"} {
		expectError(t, r.Desk, resourceCommand("a", op, map[string]string{"description": "Changed", "limit": "3"}), "forbidden")
	}
	res := r.must(resourceCommand("b", "createResource", map[string]string{"description": "Changed"}))
	if res["limit"] != 2 || res["description"] != "Tests" {
		t.Fatal(res)
	}
}

func TestResourceGeneration(t *testing.T) {
	t.Parallel()
	r := resourceDesk(t)
	acquire := resourceCommand("a", "acquireResource", map[string]string{"reason": "Review"})
	hold := r.must(acquire)["hold"].(string)
	expectError(t, r.Desk, r.userEdit("deleteResource"), "capacity_reached")
	expectError(t, r.Desk, resourceCommand("b", "releaseResource", map[string]string{"hold": hold}), "not_found")
	r.event("a", "Stop", "test")
	if r.must(resourceCommand("b", "acquireResource", map[string]string{"reason": "Check"}))["status"] != "busy" {
		t.Fatal("idle owner lost its hold")
	}
	r.event("a", "SessionStart", "new")
	expectError(t, r.Desk, acquire, "stale_revision")
	acquire.Key = rand.Text()
	current := r.must(acquire)["hold"].(string)
	r.event("a", "SessionEnd", "test")
	expectError(t, r.Desk, resourceCommand("a", "releaseResource", map[string]string{"hold": hold}), "not_found")
	if r.must(acquire)["hold"] != current {
		t.Fatal("stale event revoked new hold")
	}
}

func TestResourceOwnerCrash(t *testing.T) {
	t.Parallel()
	r := resourceDesk(t)
	r.event("a", "SessionStart", "::2147483647")
	r.must(resourceCommand("a", "acquireResource", map[string]string{"reason": "Review"}))
	changed, err := sessions.Disconnect(t.Context(), r.DB, codex.Adapter{})
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	if r.must(resourceCommand("b", "acquireResource", map[string]string{"reason": "Check"}))["status"] != "running" {
		t.Fatal("abandoned lease")
	}
}

func (r resourceFixture) job(actor string) contract.Command {
	r.Helper()
	job := rand.Text()
	file, err := os.Create(filepath.Join(r.Profile, "job-"+job))
	if err != nil {
		r.Fatal(err)
	}
	r.Cleanup(func() { file.Close() })
	if err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		r.Fatal(err)
	}
	cmd := resourceCommand(actor, "resourceRun", map[string]string{"mode": "wait", "job": job})
	cmd.Key = job
	return cmd
}

func TestResourceFIFO(t *testing.T) {
	t.Parallel()
	r := resourceDesk(t)
	hold := r.must(resourceCommand("a", "acquireResource", map[string]string{"reason": "Review"}))["hold"].(string)
	b, c := r.job("b"), r.job("c")
	if r.must(b)["status"] != "waiting" || r.must(c)["status"] != "waiting" {
		t.Fatal("queue bypass")
	}
	r.must(resourceCommand("a", "releaseResource", map[string]string{"hold": hold}))
	if r.must(c)["status"] != "waiting" {
		t.Fatal("out of order grant")
	}
	first := r.must(b)
	if first["status"] != "running" || r.must(b)["status"] != "running" {
		t.Fatal("non-idempotent admission")
	}
	r.must(r.userEdit("setResourceLimit"))
	if r.must(c)["status"] != "running" {
		t.Fatal("increase did not open queue")
	}
}

func (r resourceFixture) userEdit(op string) contract.Command {
	r.Helper()
	rows := r.must(contract.Command{Op: "resources", Actor: "user"})["resources"].([]map[string]any)
	return resourceCommand("user", op, map[string]string{"limit": "2", "expectedRevision": fmt.Sprint(rows[0]["revision"])})
}

func TestClosedOwnerCompletion(t *testing.T) {
	t.Parallel()
	r := resourceDesk(t)
	run := r.job("a")
	r.must(run)
	r.event("a", "SessionEnd", "test")
	done := contract.Command{Op: "resourceDone", Actor: "b", Key: "done-" + run.Key, Fields: map[string]string{"job": run.Key, "outcome": "success"}}
	expectError(t, r.Desk, done, "forbidden")
	done.Actor = "a"
	r.must(done)
	r.must(done)
	r.event("a", "SessionStart", "test")
	msgs := r.must(contract.Command{Op: "pending", Actor: "a"})["messages"].([]map[string]any)
	if len(msgs) != 1 || msgs[0]["objectId"] != run.Key+":success" {
		t.Fatal(msgs)
	}
}

func TestResourceUpgradeV2(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db, err := database(filepath.Join(dir, "desk.sqlite3"), "rwc")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	ctx := t.Context()
	if _, err = db.ExecContext(ctx, schema+`INSERT INTO requests VALUES('actor','prior',x'00','{}'); PRAGMA user_version=2;`); err != nil {
		t.Fatal(err)
	}
	if err = migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(ctx, "INSERT INTO resources(name,description,capacity) VALUES('tests','Local',2)"); err != nil {
		t.Fatal(err)
	}
	if err = migrate(ctx, db); err != nil {
		t.Fatal(err)
	}
	var capacity int
	err = db.QueryRowContext(ctx, "SELECT capacity FROM resources,requests WHERE name='tests' AND key='prior'").Scan(&capacity)
	if err != nil || capacity != 2 {
		t.Fatal(capacity, err)
	}
}

func TestResourceCatalogPages(t *testing.T) {
	t.Parallel()
	r := resourceDesk(t)
	for i := range 50 {
		r.must(contract.Command{Actor: "a", Op: "createResource", Key: rand.Text(), Fields: map[string]string{"name": fmt.Sprintf("a%02d", i), "description": "Synthetic"}})
	}
	c := contract.Command{Actor: "a", Op: "resources"}
	page := r.must(c)
	if len(page["resources"].([]map[string]any)) != 50 || page["cursor"] != "a49" {
		t.Fatal("missing cursor")
	}
	c.Fields = map[string]string{"cursor": "a49"}
	last := r.must(c)["resources"].([]map[string]any)
	if len(last) != 1 || last[0]["name"] != "tests" {
		t.Fatal(last)
	}
}

func TestResourceIdleWarning(t *testing.T) {
	t.Parallel()
	r := resourceDesk(t)
	r.must(resourceCommand("a", "acquireResource", map[string]string{"reason": "Review"}))
	r.event("a", "Stop", "test")
	for _, age := range []int{0, 300} {
		if _, err := r.DB.ExecContext(t.Context(), "UPDATE desk_connections SET seen=datetime(unixepoch()-?,'unixepoch') WHERE thread='a'", age); err != nil {
			t.Fatal(err)
		}
		page := r.must(contract.Command{Actor: "user", Op: "resources"})
		claims := page["resources"].([]map[string]any)[0]["claims"].([]map[string]any)
		if len(claims) != 1 || claims[0]["idle"] != (age >= 300) {
			t.Fatal(age, claims)
		}
	}
}

func TestResourceOwnerReplacedBeforeProbe(t *testing.T) {
	t.Parallel()
	r := resourceDesk(t)
	r.Runtime.Agent = codex.Adapter{}
	conn := fmt.Sprintf("::%d", os.Getpid())
	r.event("a", "SessionStart", conn)
	hold := resourceCommand("a", "acquireResource", map[string]string{"reason": "Review", "connectionId": conn})
	r.must(hold)
	if _, err := r.DB.ExecContext(t.Context(), "UPDATE desk_connections SET seen='2001-01-01T00:00:00Z' WHERE thread='a'"); err != nil {
		t.Fatal(err)
	}
	r.event("a", "UserPromptSubmit", conn)
	if r.must(r.job("b"))["status"] != "running" {
		t.Fatal("old process retained a place")
	}
}
