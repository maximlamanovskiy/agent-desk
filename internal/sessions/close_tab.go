package sessions

import (
	"context"
	"database/sql"
	"time"

	"agent-desk/internal/host"
)

const TabSchema = `
CREATE TRIGGER IF NOT EXISTS keep_pinned_tab AFTER INSERT ON assignment_pins BEGIN
 DELETE FROM worker_tabs WHERE operation IN (SELECT id FROM desk_launches WHERE thread=NEW.worker);
END;
CREATE TRIGGER IF NOT EXISTS keep_granted_tab AFTER INSERT ON assignment_grants BEGIN
 DELETE FROM worker_tabs WHERE operation IN (SELECT id FROM desk_launches WHERE thread=NEW.worker);
END;`

const eligibleTab = `
 SELECT t.operation,r.target,t.reference,c.surface,c.connection,t.selection,c.seen,a.revision,r.host,l.thread,l.owner,l.assignment,c.turn
 FROM worker_tabs t JOIN desk_launches l ON l.id=t.operation AND l.host_ref=t.reference
 JOIN desk_routes r ON r.kind='launch' AND r.id=l.id AND r.host=l.mode
 JOIN launch_evidence e ON e.operation=l.id AND e.thread=l.thread AND e.host_ref=t.reference
 JOIN desk_connections c ON c.thread=l.thread AND c.host_ref=t.reference AND c.surface=e.surface
 JOIN assignment_latest a ON a.id=l.assignment AND a.worker=l.thread AND a.dispatcher=l.owner
 WHERE l.detail='connected' AND l.reconciled=0
 AND t.window=r.target AND t.surface=c.surface
 AND c.agent=?1 AND c.host_type=r.host AND c.generation=1 AND c.new_work=0
 AND substr(c.connection,1,length(l.id||':'||c.surface||':'))=l.id||':'||c.surface||':'
 AND unixepoch(a.snapshot->>'Created') BETWEEN unixepoch()-300 AND unixepoch()
 AND c.state='idle' AND c.turn<>'' AND unixepoch(c.seen) BETWEEN unixepoch()-300 AND unixepoch()-4
 AND a.successor='' AND a.snapshot->>'CreatedWorker'=1
 AND ((a.snapshot->>'Stage'='accepted' AND a.snapshot->>'Actor'=l.owner)
 OR (a.snapshot->>'Stage'='cancelled' AND a.snapshot->>'Actor'=l.thread))
 AND NOT EXISTS(SELECT 1 FROM desk_connections x WHERE x.rowid<>c.rowid
 AND (x.thread=c.thread OR x.host_ref=c.host_ref COLLATE NOCASE OR x.surface=c.surface COLLATE NOCASE))
 AND NOT EXISTS(SELECT 1 FROM assignment_pins WHERE worker=l.thread)
 AND NOT EXISTS(SELECT 1 FROM assignment_grants WHERE worker=l.thread)
 AND NOT EXISTS(SELECT 1 FROM dispatchers WHERE id=l.thread)
 AND NOT EXISTS(SELECT 1 FROM assignment_latest b WHERE b.id<>a.id AND l.thread IN (b.worker,b.successor,b.dispatcher))
 AND NOT EXISTS(SELECT 1 FROM notices WHERE target=l.thread AND state<>'received')
 AND NOT EXISTS(SELECT 1 FROM q_questions WHERE owner=l.thread AND status='open')
`

type candidateTab struct {
	host.WorkerTab
	operation, seen                        string
	revision                               int
	route, thread, owner, assignment, turn string
}

func (rt Runtime) CloseNext(ctx context.Context, db *sql.DB) error {
	if rt.Agent == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	for _, entry := range rt.Entries {
		closer, ok := entry.SessionHost.(host.TabCloser)
		if !ok || entry.Direct {
			continue
		}
		tab, err := nextTab(ctx, db, rt.Agent.ID(), entry.ID)
		if err != nil {
			return err
		}
		if tab.operation != "" {
			return tab.attempt(ctx, db, closer, rt.Agent.ID())
		}
	}
	return nil
}

func nextTab(ctx context.Context, db *sql.DB, agent, route string) (candidateTab, error) {
	var t candidateTab
	err := db.QueryRowContext(ctx, eligibleTab+" AND r.host=?2 ORDER BY t.rowid LIMIT 1", agent, route).Scan(
		&t.operation, &t.Window, &t.Reference, &t.Surface, &t.Connection, &t.Selection, &t.seen, &t.revision, &t.route, &t.thread, &t.owner, &t.assignment, &t.turn)
	if err == sql.ErrNoRows {
		return candidateTab{}, nil
	}
	return t, err
}

func (t candidateTab) attempt(ctx context.Context, db *sql.DB, closer host.TabCloser, agent string) error {
	safe := closer.CanClose(ctx, t.WorkerTab)
	result, err := db.ExecContext(ctx, `DELETE FROM worker_tabs WHERE operation=?2 AND EXISTS (`+eligibleTab+`
 AND t.operation=?2 AND r.target=?3 AND t.reference=?4 AND c.surface=?5 AND c.connection=?6 AND t.selection=?7
 AND c.seen=?8 AND a.revision=?9 AND r.host=?10 AND l.thread=?11 AND l.owner=?12 AND l.assignment=?13 AND c.turn=?14)`,
		agent, t.operation, t.Window, t.Reference, t.Surface, t.Connection, t.Selection, t.seen, t.revision, t.route, t.thread, t.owner, t.assignment, t.turn)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil || n != 1 || !safe {
		return err
	}
	return closer.Close(ctx, t.WorkerTab)
}
