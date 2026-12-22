package composition

import (
	"agent-desk/internal/codex"
	"agent-desk/internal/contract"
	"agent-desk/internal/hosts/desktop"
	"agent-desk/internal/hosts/dry"
	"context"
	"path/filepath"
	"testing"
	"time"

	"agent-desk/internal/host"
	"agent-desk/internal/hosts/agterm"
)

const tabID = "11111111-1111-4111-8111-111111111111"
const paneID = "22222222-2222-4222-8222-222222222222"
const windowID = "33333333-3333-4333-8333-333333333333"

type testTerminal struct {
	agterm.Host
	closed  []host.WorkerTab
	inspect func()
	onClose func()
}

func (*testTerminal) Launch(context.Context, host.Launch) (host.Receipt, error) {
	return host.Receipt{Reference: tabID, Worker: &host.WorkerTab{Reference: tabID, Window: windowID, Surface: paneID}}, nil
}

func (h *testTerminal) CanClose(context.Context, host.WorkerTab) bool {
	if h.inspect != nil {
		h.inspect()
	}
	return true
}

func (h *testTerminal) Close(_ context.Context, t host.WorkerTab) error {
	if h.onClose != nil {
		h.onClose()
	}
	h.closed = append(h.closed, t)
	return nil
}

type tabFixture struct {
	pinFixture
	term    *testTerminal
	op, dir string
}

func newTab(t *testing.T) tabFixture {
	t.Helper()
	p := newPinFixture(t)
	h := &testTerminal{}
	p.desk.Runtime.Agent = codex.Adapter{}
	p.desk.Runtime.Entries = []host.Entry{{ID: "agterm", Simulation: true, SessionHost: h}}
	p.call("user", "promoteDispatcher", map[string]string{"sessionId": "d", "host": "agterm", "target": windowID})
	r := p.call("d", "assign", map[string]string{"assignmentId": "job", "taskId": "group", "task": "check", "constraints": "local", "criterion": "done", "cwd": t.TempDir()})
	if err := p.desk.LaunchNext(t.Context()); err != nil {
		t.Fatal(err)
	}
	var path string
	if err := p.desk.DB.QueryRow("SELECT file FROM pragma_database_list WHERE name='main'").Scan(&path); err != nil {
		t.Fatal(err)
	}
	f := tabFixture{p, h, r["operationId"].(string), filepath.Dir(path)}
	f.observe("SessionStart", "", "")
	f.observe("UserPromptSubmit", "first", "bootstrap")
	f.observe("Stop", "first", "")
	f.notice("work")
	f.report("2", "delivered")
	f.report("3", "working")
	return f
}

func (f tabFixture) observe(event, turn, notice string) {
	f.Helper()
	fields := map[string]string{"agent": "codex", "connectionId": f.op + ":" + paneID + ":42", "host": "agterm", "hostRef": tabID, "surface": paneID, "launchId": f.op, "event": event, "turnId": turn}
	if notice == "bootstrap" {
		fields["bootstrap"] = "worker"
	} else {
		fields["notice"] = notice
	}
	f.call("w", "observe", fields)
}

func (f tabFixture) notice(turn string) string {
	f.Helper()
	var id string
	if err := f.desk.DB.QueryRow("UPDATE notices SET attempts=1,state='queued' WHERE target='w' AND state='ready' RETURNING id").Scan(&id); err != nil {
		f.Fatal(err)
	}
	f.observe("UserPromptSubmit", turn, id)
	f.call("w", "acknowledge", map[string]string{"messageId": id})
	return id
}

func (f tabFixture) report(rev, status string) {
	f.call("w", "report", map[string]string{"assignmentId": "job", "expectedRevision": rev, "status": status, "note": "done"})
}

func (f tabFixture) accept() {
	f.report("4", "review")
	f.call("d", "review", map[string]string{"assignmentId": "job", "expectedRevision": "5", "decision": "accepted"})
}

func (f tabFixture) exec(q string) {
	f.Helper()
	if _, err := f.desk.DB.Exec(q); err != nil {
		f.Fatal(err)
	}
}

func (f tabFixture) tick(want int) {
	f.Helper()
	f.exec("UPDATE desk_connections SET seen=datetime('now','-6 seconds') WHERE thread='w'")
	if err := f.desk.CloseNext(f.Context()); err != nil {
		f.Fatal(err)
	}
	if len(f.term.closed) != want {
		f.Fatalf("got %d closes, want %d", len(f.term.closed), want)
	}
}

func (f tabFixture) restart() {
	f.Helper()
	if err := f.desk.DB.Close(); err != nil {
		f.Fatal(err)
	}
	db, err := Open(f.Context(), f.dir)
	if err != nil {
		f.Fatal(err)
	}
	f.Cleanup(func() { _ = db.Close() })
	f.desk.DB = db
}

func TestAcceptedWorkerWaitsForFinalNoticeAndClosesOnce(t *testing.T) {
	t.Parallel()
	f := newTab(t)
	f.accept()
	f.tick(0)
	f.observe("Stop", "work", "")
	f.tick(0)
	id := f.notice("final")
	f.tick(0)
	f.observe("Stop", "final", "")
	f.observe("UserPromptSubmit", "repeat", id)
	f.observe("Stop", "repeat", "")
	f.call("d", "observe", map[string]string{"agent": "codex", "event": "SessionEnd", "connectionId": "same"})
	f.restart()
	f.tick(1)
	got := f.term.closed[0]
	if got.Window != windowID || got.Reference != tabID || got.Surface != paneID {
		t.Fatal("wrong close address")
	}
	f.restart()
	f.observe("Stop", "repeat", "")
	f.tick(1)
	var count int
	if err := f.desk.DB.QueryRow("SELECT count(*) FROM assignment_reports WHERE id='job'").Scan(&count); err != nil || count != 6 {
		t.Fatalf("history: %d %v", count, err)
	}
}

func TestCancelNeedsWorkerConfirmation(t *testing.T) {
	t.Parallel()
	f := newTab(t)
	f.call("d", "cancel", map[string]string{"assignmentId": "job", "expectedRevision": "4", "note": "stop"})
	f.notice("cancel")
	f.observe("Stop", "cancel", "")
	f.tick(0)
	f.report("5", "cancelled")
	f.tick(1)
}

func TestWorkerTabVeto(t *testing.T) {
	t.Parallel()
	for name, q := range map[string]string{
		"pin then detach":       "INSERT INTO assignment_pins VALUES('w','d');DELETE FROM assignment_pins",
		"generation":            "UPDATE desk_connections SET generation=2 WHERE thread='w'",
		"different owner":       "UPDATE desk_launches SET owner='other'",
		"unproven address":      "UPDATE launch_evidence SET surface='wrong'",
		"legacy":                "DELETE FROM worker_tabs",
		"user worker":           "UPDATE assignment_reports SET snapshot=json_set(snapshot,'$.CreatedWorker',json('false')) WHERE revision=6",
		"background assignment": `INSERT INTO assignment_reports VALUES('other',1,'{"Stage":"working","Dispatcher":"w","Worker":"other"}')`,
		"new assignment":        `INSERT INTO assignment_reports VALUES('other',1,'{"Stage":"working","Dispatcher":"other","Worker":"w"}')`,
		"stale connection":      "UPDATE desk_connections SET connection='other' WHERE thread='w'",
		"changed launch route":  "UPDATE desk_routes SET target='other' WHERE kind='launch'",
		"stale completion":      `UPDATE assignment_reports SET snapshot=json_set(snapshot,'$.Created',datetime('now','-1 hour')) WHERE revision=6`,
		"another thread":        "INSERT INTO desk_connections(agent,thread,connection,generation,host_ref) SELECT 'codex','other-thread','other',1,host_ref FROM desk_connections WHERE thread='w'",
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newTab(t)
			f.accept()
			f.notice("final")
			f.observe("Stop", "final", "")
			f.exec(q)
			f.tick(0)
		})
	}
}

func TestNewInputDuringInspection(t *testing.T) {
	t.Parallel()
	f := newTab(t)
	f.accept()
	f.notice("final")
	f.observe("Stop", "final", "")
	f.term.inspect = func() {
		f.term.inspect = nil
		f.observe("UserPromptSubmit", "manual", "unknown-notice")
		f.observe("Stop", "manual", "")
	}
	f.tick(0)
	f.term.inspect = nil
	f.tick(0)
}

func TestManualPromptSurvivesServiceNotice(t *testing.T) {
	t.Parallel()
	f := newTab(t)
	f.observe("UserPromptSubmit", "user", "")
	f.observe("Stop", "user", "")
	f.accept()
	f.notice("final")
	f.observe("Stop", "final", "")
	f.tick(0)
}

func TestPinDuringInspection(t *testing.T) {
	t.Parallel()
	f := newTab(t)
	f.accept()
	f.notice("final")
	f.observe("Stop", "final", "")
	f.term.inspect = func() {
		f.term.inspect = nil
		f.call("user", "pin", map[string]string{"dispatcherId": "d", "workerId": "w"})
	}
	f.tick(0)
}

func readyTab(t *testing.T) tabFixture {
	t.Helper()
	f := newTab(t)
	f.accept()
	f.notice("final")
	f.observe("Stop", "final", "")
	f.exec("UPDATE desk_connections SET seen=datetime('now','-6 seconds') WHERE thread='w'")
	return f
}

func TestSlowCloseAllowsUnrelatedSession(t *testing.T) {
	t.Parallel()
	f := readyTab(t)
	entered, release := make(chan struct{}), make(chan struct{})
	f.term.onClose = func() { close(entered); <-release }
	done := make(chan error, 1)
	go func() { done <- f.desk.CloseNext(t.Context()) }()
	select {
	case <-entered:
	case err := <-done:
		t.Fatalf("adapter skipped: %v", err)
	}
	command := make(chan error, 1)
	go func() {
		_, err := f.desk.Call(t.Context(), contract.Command{Actor: "other", Op: "observe", Key: "input", Fields: map[string]string{"agent": "codex", "event": "UserPromptSubmit", "turnId": "input", "connectionId": "same"}})
		command <- err
	}()
	select {
	case err := <-command:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Second):
		t.Error("unrelated prompt blocked by terminal I/O")
	}
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func TestUnsupportedTabRoutes(t *testing.T) {
	t.Parallel()
	for _, entry := range []host.Entry{{ID: "desktop", Direct: true, SessionHost: desktop.Host{}}, {ID: "other", SessionHost: dry.Host{}}} {
		t.Run(entry.ID, func(t *testing.T) {
			t.Parallel()
			f := readyTab(t)
			f.desk.Runtime.Entries = append(f.desk.Runtime.Entries, entry)
			f.exec("UPDATE desk_routes SET host='" + entry.ID + "' WHERE kind='launch'; UPDATE desk_launches SET mode='" + entry.ID + "'; UPDATE desk_connections SET host_type='" + entry.ID + "' WHERE thread='w'")
			f.tick(0)
		})
	}
}

func TestOwnerChangesDuringInspection(t *testing.T) {
	t.Parallel()
	f := readyTab(t)
	f.term.inspect = func() {
		f.exec("UPDATE desk_launches SET owner='other'")
	}
	f.tick(0)
}

func TestOverlappingInspectionsConsumeOneAttempt(t *testing.T) {
	t.Parallel()
	f := readyTab(t)
	f.term.inspect = func() {
		f.term.inspect = nil
		if err := f.desk.CloseNext(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	f.tick(1)
}

func TestSavedRouteSelectsCloser(t *testing.T) {
	t.Parallel()
	f := readyTab(t)
	other := &testTerminal{}
	f.desk.Runtime.Entries = append([]host.Entry{{ID: "other", SessionHost: other}}, f.desk.Runtime.Entries...)
	f.tick(1)
	if len(other.closed) != 0 {
		t.Fatal("unrelated host received close")
	}
}

func TestWaitingTabClosesOnlyAfterFinalDecision(t *testing.T) {
	t.Parallel()
	for _, decision := range []string{"accepted", "cancel"} {
		t.Run(decision, func(t *testing.T) {
			t.Parallel()
			f := newTab(t)
			f.report("4", "review")
			f.observe("Stop", "work", "")
			f.call("d", "review", map[string]string{"assignmentId": "job", "expectedRevision": "5", "decision": "awaiting_decision", "note": "Check next step"})
			f.restart()
			f.tick(0)
			if decision == "cancel" {
				f.call("user", "cancel", map[string]string{"assignmentId": "job", "expectedRevision": "6", "note": "Stop"})
				f.notice("cancel")
				f.tick(0)
				f.report("7", "cancelled")
			} else {
				f.call("d", "review", map[string]string{"assignmentId": "job", "expectedRevision": "6", "decision": "accepted", "note": "No further work"})
				f.notice(decision)
			}
			f.observe("Stop", decision, "")
			f.tick(1)
		})
	}
}
