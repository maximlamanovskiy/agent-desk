package panels

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

type Agterm struct {
	socketPath, window, id string
}

func NewAgterm() Agterm {
	return Agterm{socketPath: os.Getenv("AGT_SOCKET"), window: os.Getenv("AGT_WINDOW_ID"), id: os.Getenv("AGT_SESSION_ID")}
}

func (a Agterm) Open(ctx context.Context, page Page) error {
	if err := a.validateAction(); err != nil {
		return err
	}
	if err := a.checkWindow(ctx); err != nil {
		return err
	}
	return a.openPage(page.address("agterm", a.window))
}

func (a Agterm) validateAction() error {
	info, e := os.Lstat(a.socketPath)
	if e != nil || info.Mode()&os.ModeSocket == 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return errors.New("agterm action socket required")
	}
	if a.window == "" || a.id == "" {
		return errors.New("agterm action target required")
	}
	return nil
}
func (a Agterm) checkWindow(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	data, e := exec.CommandContext(ctx, "agtermctl", "tree", "--socket", a.socketPath, "--window", a.window, "--json").Output()
	if e != nil {
		return e
	}
	var tree any
	if json.Unmarshal(data, &tree) != nil || !available(tree, a.id) {
		return errors.New("target busy, remote or missing")
	}
	return nil
}
func (a Agterm) openPage(address string) error {
	conn, e := net.DialTimeout("unix", a.socketPath, 2*time.Second)
	if e != nil {
		return e
	}
	defer conn.Close()
	if e = conn.SetDeadline(time.Now().Add(5 * time.Second)); e != nil {
		return e
	}
	args := map[string]any{"window": a.window, "sizePercent": 95, "javascript": true, "url": address}
	if e = json.NewEncoder(conn).Encode(map[string]any{"cmd": "session.overlay.open", "target": a.id, "args": args}); e != nil {
		return e
	}
	var response struct {
		OK     bool
		Result struct{ PageID string }
	}
	if json.NewDecoder(io.LimitReader(conn, 1<<20)).Decode(&response) != nil || !response.OK || response.Result.PageID == "" {
		return errors.New("agterm did not confirm opening")
	}
	return nil
}
func available(node any, id string) bool {
	switch v := node.(type) {
	case []any:
		for _, n := range v {
			if available(n, id) {
				return true
			}
		}
	case map[string]any:
		if v["id"] == id {
			return clearSession(v)
		}
		for _, n := range v {
			if available(n, id) {
				return true
			}
		}
	}
	return false
}
func clearSession(row map[string]any) bool {
	for _, key := range strings.Fields("remoteHost presentation presenters remoteOverlays hud scratch ask overlay paneOverlays htmlOverlays") {
		switch fmt.Sprint(row[key]) {
		case "<nil>", "false", "", "[]", "map[]":
		default:
			return false
		}
	}
	return true
}
