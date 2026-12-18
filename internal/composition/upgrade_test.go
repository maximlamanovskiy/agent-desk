package composition

import (
	"path/filepath"
	"testing"
)

const priorSessionSchema = `
CREATE TABLE IF NOT EXISTS desk_connections(
 agent TEXT,thread TEXT,connection TEXT,generation INTEGER NOT NULL,
 cwd TEXT,terminal TEXT,terminal_session TEXT,pane TEXT,
 state TEXT,seen TEXT,turn TEXT,new_work INTEGER NOT NULL DEFAULT 0,
 PRIMARY KEY(agent,thread,connection),UNIQUE(agent,thread,generation));
CREATE TABLE IF NOT EXISTS desk_windows(
 kind TEXT NOT NULL, id TEXT NOT NULL, window_id TEXT NOT NULL, PRIMARY KEY(kind,id));
CREATE TABLE IF NOT EXISTS launch_evidence(operation TEXT PRIMARY KEY,thread TEXT UNIQUE,terminal TEXT,pane TEXT);
CREATE TABLE IF NOT EXISTS desk_launches(
 id TEXT PRIMARY KEY,proof TEXT UNIQUE,mode TEXT NOT NULL,owner TEXT NOT NULL,assignment TEXT UNIQUE,
 cwd TEXT NOT NULL,name TEXT NOT NULL,detail TEXT NOT NULL,reconciled INTEGER NOT NULL DEFAULT 0,terminal_session TEXT,thread TEXT UNIQUE);

INSERT INTO desk_connections(agent,thread,connection,generation,cwd,terminal,terminal_session,pane,state,seen,turn)
VALUES('codex','a','link',1,'/','agterm','session','pane','idle','2026-12-18T12:00:00Z','');
INSERT INTO desk_windows VALUES('dispatcher','a','window');
INSERT INTO desk_launches(id,mode,owner,cwd,name,detail,terminal_session,thread) VALUES('op','agterm','user','/','test','connected','session','a');
INSERT INTO launch_evidence VALUES('op','a','session','pane');
PRAGMA user_version=1;`

func TestUpgradePreservesAgterm(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	db, e := database(filepath.Join(dir, "desk.sqlite3"), "rwc")
	if e != nil {
		t.Fatal(e)
	}
	defer db.Close()
	ctx := t.Context()
	if _, e = db.ExecContext(ctx, priorSessionSchema); e != nil {
		t.Fatal(e)
	}
	for range 2 {
		if e = migrate(ctx, db); e != nil {
			t.Fatal(e)
		}
	}
	var ok bool
	e = db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM desk_routes d
 JOIN desk_connections c ON c.thread=d.id AND c.host_type=d.host
 JOIN desk_launches l ON l.thread=c.thread AND l.host_ref=c.host_ref
 JOIN launch_evidence v ON v.thread=c.thread AND v.surface=c.surface AND v.host_ref=l.host_ref
 WHERE d.target='window' AND d.host='agterm' AND c.host_ref='session' AND c.surface='pane')`).Scan(&ok)
	if e != nil || !ok {
		t.Fatalf("route lost: %v", e)
	}
}
