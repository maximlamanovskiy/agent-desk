package sessions

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type launch struct {
	id, proof, cwd, name, window string
	dispatcher                   bool
}

func LaunchNext(ctx context.Context, db *sql.DB) error {
	mode := os.Getenv("AGENT_DESK_LAUNCH")
	if mode != "dry" && mode != "agterm" {
		return nil
	}
	return launchNext(ctx, db, mode)
}

func launchNext(ctx context.Context, db *sql.DB, mode string) error {
	var l launch
	err := db.QueryRowContext(ctx, `UPDATE desk_launches SET detail='starting',proof=CASE WHEN ?1='dry' THEN id ELSE ?2 END
 WHERE rowid=(SELECT min(rowid) FROM desk_launches WHERE detail='reserved' AND mode=?1)
 RETURNING id,proof,cwd,name,assignment IS NULL,coalesce((SELECT window_id FROM desk_windows WHERE kind='launch' AND id=desk_launches.id),'')`, mode, rand.Text()).Scan(&l.id, &l.proof, &l.cwd, &l.name, &l.dispatcher, &l.window)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	terminal, detail := "", "awaiting"
	if mode == "agterm" {
		terminal, err = l.open(ctx)
		if err != nil {
			detail = "uncertain"
			if errors.Is(err, errNoLaunch) {
				detail = "failed"
			}
		}
	}
	_, writeErr := db.ExecContext(ctx, "UPDATE desk_launches SET detail=?,terminal_session=? WHERE id=? AND detail='starting'", detail, terminal, l.id)
	return errors.Join(err, writeErr)
}

var errNoLaunch = errors.New("launch blocked: verify profile, terminal and executable paths")

func (l launch) open(ctx context.Context) (string, error) {
	window := l.window
	cmd, err := l.command()
	if err != nil || !terminalSession.MatchString(window) {
		return "", errNoLaunch
	}
	if err = saveProof(l); err != nil {
		return "", errNoLaunch
	}
	return l.openIn(ctx, window, cmd)
}
func (l launch) openIn(ctx context.Context, window, cmd string) (string, error) {
	args := []string{"session", "new", "--cwd", l.cwd, "--name", l.name, "--no-select", "--command", cmd, "--window", window, "--json"}
	if socket := os.Getenv("AGTERM_SOCKET"); socket != "" {
		args = append(args, "--socket", socket)
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	cli := exec.CommandContext(ctx, "agtermctl", args...)
	if cli.Err != nil || !available(ctx, window) {
		return "", errNoLaunch
	}
	raw, err := cli.Output()
	if err != nil {
		return "", errors.New("agterm launch unconfirmed: inspect the target window")
	}
	return terminalID(raw)
}

func terminalID(raw []byte) (string, error) {
	var resp struct {
		OK     bool
		Result struct{ ID string }
	}
	if json.Unmarshal(raw, &resp) != nil || !resp.OK || resp.Result.ID == "" {
		return "", errors.New("agterm launch unconfirmed: inspect the target window")
	}
	return resp.Result.ID, nil
}

func (l launch) command() (string, error) {
	profile, err := filepath.EvalSymlinks(os.Getenv("AGENT_DESK_PROFILE"))
	if err != nil || !filepath.IsAbs(profile) || profile == "/" {
		return "", errNoLaunch
	}
	home, code := os.Getenv("HOME"), os.Getenv("CODEX_HOME")
	if !validProfile(profile, home, code) || !permitted(l.cwd) {
		return "", errNoLaunch
	}
	env := []string{"HOME=" + home, "CODEX_HOME=" + code, "AGENT_DESK_PROFILE=" + profile, "AGENT_DESK_OPERATION_ID=" + l.id}
	return l.shell(env)
}

func (l launch) shell(env []string) (string, error) {
	executable, err := exec.LookPath("codex")
	if err != nil {
		return "", errNoLaunch
	}
	prompt := "Ожидай поручения диспетчера. Ответь только «Готов»."
	if l.dispatcher {
		prompt = "Используй навык $agent-desk:dispatcher. Ожидай задачи пользователя."
	}
	args := append(env, executable, "--no-daemon")
	if os.Getenv("AGENT_DESK_PERSONAL") != "1" {
		args = append(args, "-c", `cli_auth_credentials_store="file"`, "-c", `mcp_oauth_credentials_store="file"`)
	}
	args = append(args, prompt)
	for i, arg := range args {
		args[i] = "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
	}
	return "/usr/bin/env " + strings.Join(args, " "), nil
}

func inside(profile, path string) bool {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil || !filepath.IsAbs(resolved) {
		return false
	}
	relative, err := filepath.Rel(profile, resolved)
	if err != nil || !filepath.IsLocal(relative) || relative == "." {
		return false
	}
	info, err := os.Stat(resolved)
	return err == nil && info.IsDir()
}

func approvedDirectory(cwd string) bool {
	root, err := filepath.EvalSymlinks(os.Getenv("AGENT_DESK_CWD_ROOT"))
	if err != nil || !filepath.IsAbs(root) || root == "/" {
		return false
	}
	return root == cwd || inside(root, cwd)
}
