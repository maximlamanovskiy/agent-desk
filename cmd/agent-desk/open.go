package main

import (
	"agent-desk/internal/contract"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"time"
)

func show(ctx context.Context, s socket, args []string) error {
	section := "sessions"
	if len(args) > 1 {
		section = args[1]
	}
	switch section {
	case "questions", "assignments", "history", "sessions", "settings":
	default:
		return errors.New("unknown section")
	}
	r, e := s.call(ctx, contract.Command{Op: "ticket"})
	if e != nil {
		return e
	}
	address := fmt.Sprintf("%s/?section=%s#%s", r["origin"], section, r["code"])
	if args[0] == "overlay" {
		window := os.Getenv("AGT_WINDOW_ID")
		address = fmt.Sprintf("%s/?section=%s&windowId=%s#%s", r["origin"], section, url.QueryEscape(window), r["code"])
		return overlay(ctx, address)
	}
	cmd := exec.CommandContext(ctx, "osascript", "-e", "open location (read (POSIX file \"/dev/stdin\") as «class utf8»)")
	cmd.Stdin = strings.NewReader(address)
	return cmd.Run()
}
func overlay(ctx context.Context, address string) error {
	socketPath, window, id := os.Getenv("AGT_SOCKET"), os.Getenv("AGT_WINDOW_ID"), os.Getenv("AGT_SESSION_ID")
	if e := validateAction(socketPath, window, id); e != nil {
		return e
	}
	if e := checkWindow(ctx, socketPath, window, id); e != nil {
		return e
	}
	return openPage(socketPath, window, id, address)
}
func validateAction(socketPath, window, id string) error {
	info, e := os.Lstat(socketPath)
	if e != nil || info.Mode()&os.ModeSocket == 0 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Getuid()) {
		return errors.New("agterm action socket required")
	}
	if window == "" || id == "" {
		return errors.New("agterm action target required")
	}
	return nil
}
func checkWindow(ctx context.Context, socketPath, window, id string) error {
	ctx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()
	data, e := exec.CommandContext(ctx, "agtermctl", "tree", "--socket", socketPath, "--window", window, "--json").Output()
	if e != nil {
		return e
	}
	var tree any
	if json.Unmarshal(data, &tree) != nil || !available(tree, id) {
		return errors.New("target busy, remote or missing")
	}
	return nil
}
func openPage(socketPath, window, id, address string) error {
	conn, e := net.DialTimeout("unix", socketPath, 2*time.Second)
	if e != nil {
		return e
	}
	defer conn.Close()
	if e = conn.SetDeadline(time.Now().Add(5 * time.Second)); e != nil {
		return e
	}
	args := map[string]any{"window": window, "sizePercent": 95, "javascript": true, "url": address}
	if e = json.NewEncoder(conn).Encode(map[string]any{"cmd": "session.overlay.open", "target": id, "args": args}); e != nil {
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
func plist(root string) error {
	binary, e := os.Executable()
	if e != nil {
		return e
	}
	_, e = fmt.Printf(`<?xml version="1.0" encoding="UTF-8"?>
<plist version="1.0"><dict>
<key>Label</key><string>local.agent-desk</string>
<key>ProgramArguments</key><array><string>%s</string><string>serve</string></array>
<key>EnvironmentVariables</key><dict>
<key>AGENT_DESK_PROFILE</key><string>%s</string>
<key>PATH</key><string>%s</string>
</dict>
<key>RunAtLoad</key><true/><key>KeepAlive</key><true/>
</dict></plist>
`, html.EscapeString(binary), html.EscapeString(root), html.EscapeString(os.Getenv("PATH")))
	return e
}
