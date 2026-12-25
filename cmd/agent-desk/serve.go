package main

import (
	"agent-desk/internal/codex"
	"agent-desk/internal/composition"
	"agent-desk/internal/hosts/desktop"
	"agent-desk/internal/messaging"
	"agent-desk/internal/sessions"
	"agent-desk/internal/storage"
	"agent-desk/internal/web"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"

	"golang.org/x/sys/unix"
	"sync"
	"time"
)

func serve(ctx context.Context, dir string, s socket) error {
	guard, err := lock(dir)
	if err != nil {
		return err
	}
	defer guard.Close()
	db, err := composition.Open(ctx, dir)
	if err != nil {
		return err
	}
	defer db.Close()
	if err = stale(string(s)); err != nil {
		return err
	}
	rpc, err := net.Listen("unix", string(s))
	if err != nil {
		return err
	}
	defer rpc.Close()
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer listener.Close()
	jobs, err := resourceRoot(dir)
	if err != nil {
		return err
	}
	desk := &composition.Desk{Profile: jobs, Runtime: runtimeHosts(), RequireConnection: true, DB: db, ReadOnly: os.Getenv("AGENT_DESK_VIEW_ONLY") == "1"}
	ui := panelServer(desk)
	desk.Refresh = ui.Refresh
	h := handler{desk: desk, ui: ui, address: "http://" + listener.Addr().String()}
	return h.start(ctx, rpc, listener)
}

func panelServer(desk *composition.Desk) *web.Server {
	ui := web.New(desk.Call)
	ui.Language = func(ctx context.Context) (string, error) { return storage.Language(ctx, desk.DB) }
	ui.LocalNames = func(ctx context.Context, ids []string) (map[string]string, error) {
		return sessions.ThreadNames(ctx, desk.DB, ids)
	}
	ui.SyncNames = desk.Runtime.Agent.ValidateProfile() == nil && os.Getenv("AGENT_DESK_LAUNCH") != "dry"
	ui.CanRename = ui.SyncNames && !desk.ReadOnly
	if ui.CanRename {
		desk.RenameThread = desktop.Host{}.RenameThread
	}
	return ui
}

func (h handler) start(ctx context.Context, rpc, listener net.Listener) error {
	var err error
	db := h.desk.DB
	if !h.desk.ReadOnly {
		if err = sessions.Recover(ctx, db); err != nil {
			return err
		}
		if err = messaging.Recover(ctx, db); err != nil {
			return err
		}
		if _, err = sessions.Disconnect(ctx, db, codex.Adapter{}); err != nil {
			return err
		}
		if err = h.desk.ReapResources(ctx); err != nil {
			return err
		}
	}
	return h.listen(ctx, rpc, listener)
}
func stale(path string) error {
	info, e := os.Lstat(path)
	if os.IsNotExist(e) {
		return nil
	}
	if e != nil {
		return e
	}
	if info.Mode()&os.ModeSocket == 0 {
		return errors.New("unexpected file at socket path")
	}
	return os.Remove(path)
}
func (h handler) listen(ctx context.Context, rpc, listener net.Listener) error {
	pipe, err := listenResources(h.desk.Profile)
	if err != nil {
		return err
	}
	defer unix.Close(pipe)
	ctx, cancel := context.WithCancel(ctx)
	server := http.Server{Handler: h.ui, ReadHeaderTimeout: 4 * time.Second, ReadTimeout: 12 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	finished := make(chan error, 3)
	var wg sync.WaitGroup
	defer func() { cancel(); _ = rpc.Close(); _ = server.Close(); wg.Wait() }()
	wg.Go(func() { finished <- server.Serve(listener) })
	wg.Go(func() { finished <- h.accept(ctx, rpc) })
	wg.Go(func() { finished <- h.serveResources(ctx, pipe) })
	if h.ui.SyncNames {
		wg.Go(func() { h.ui.WatchNames(ctx, desktop.Host{}.ThreadNames) })
	}
	if !h.desk.ReadOnly {
		wg.Go(func() { h.jobs(ctx, h.desk.DB) })
	}
	select {
	case <-ctx.Done():
		return nil
	case err := <-finished:
		return err
	}
}
func (h handler) accept(ctx context.Context, l net.Listener) error {
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		conn, e := l.Accept()
		if e != nil {
			return e
		}
		wg.Go(func() { h.handle(ctx, conn) })
	}
}
func (h handler) jobs(ctx context.Context, db *sql.DB) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	next := time.Now()
	nextProbe := next
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			if now.After(next) {
				if err := storage.Maintain(ctx, db); err != nil {
					fmt.Fprintln(os.Stderr, "maintenance failed")
				}
				next = now.Add(24 * time.Hour)
			}
			if now.After(nextProbe) {
				h.checkConnections(ctx, db)
				nextProbe = now.Add(30 * time.Second)
			}
			h.launch(ctx, db)
			h.deliver(ctx, db)
			h.closeWorker(ctx)
		}
	}
}
func (h handler) closeWorker(ctx context.Context) {
	if err := h.desk.CloseNext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "worker tab close unconfirmed")
	}
}

func (h handler) deliver(ctx context.Context, db *sql.DB) {
	agent := h.desk.Runtime.Agent
	if !agent.Enabled() {
		return
	}
	sent, err := messaging.SendNext(ctx, db, agent)
	if err != nil {
		fmt.Fprintln(os.Stderr, "cannot update delivery")
	}
	if sent {
		h.ui.Refresh()
	}
}

func (h handler) launch(ctx context.Context, db *sql.DB) {
	if err := h.desk.LaunchNext(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "launch needs attention")
	}
	if changed, e := h.desk.Reconcile(ctx, db); e != nil {
		fmt.Fprintln(os.Stderr, "launch reconciliation failed")
	} else if changed {
		h.ui.Refresh()
	}
}

func (h handler) checkConnections(ctx context.Context, db *sql.DB) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if changed, err := sessions.Disconnect(ctx, db, codex.Adapter{}); err != nil {
		fmt.Fprintln(os.Stderr, "cannot check session processes")
	} else if changed {
		h.ui.Refresh()
	}
	if err := h.desk.ReapResources(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "cannot reconcile resources")
	}
}
