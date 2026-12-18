package codexprobe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

type probe struct {
	t            *testing.T
	base, socket string
	model        *fixture
}

func TestTerminal(t *testing.T) {
	t.Parallel()
	if os.Getenv("AGENT_DESK_TEST_TERMINAL") != "1" {
		t.Skip("set AGENT_DESK_TEST_TERMINAL=1 to run the installed Codex CLI")
	}
	p := setup(t)
	stop := p.start(p.command(t.Context(), "app-server", "--listen", p.socket))
	p.wait("app-server socket", func() bool { _, err := os.Stat(filepath.Join(p.base, "sock")); return err == nil })
	p.prepareProfile()
	stop()
	p.socket = "unix://" + filepath.Join(p.base, "second")
	stop = p.start(p.command(t.Context(), "app-server", "--listen", p.socket))
	p.wait("restart", func() bool { _, err := os.Stat(filepath.Join(p.base, "second")); return err == nil })
	id := p.busyThread()
	other := p.resume(id)
	stop()
	p.verifyHooks(id)
	if got := p.messages(other); !slices.Equal(got, []string{"alpha", "delta", "delta"}) {
		t.Fatalf("resumed user messages %v", got)
	}
	t.Log("Resumed twice with two inputs. Unknown thread rejected.")
}
func (p *probe) verifyHooks(id string) {
	t := p.t
	prompts := p.prompts(id)
	if len(prompts) != 2 || prompts[0].Prompt != "beta" || prompts[1].Prompt != "gamma" {
		t.Fatalf("unexpected prompt hooks %v", prompts)
	}
	if prompts[0].Turn == "" || prompts[1].Turn == "" || prompts[0].Turn == prompts[1].Turn {
		t.Fatal("expected distinct prompt turn IDs")
	}
	t.Logf("Direct beta fields %v, queued gamma fields %v", prompts[0].Fields, prompts[1].Fields)
}

func (p *probe) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "codex", args...)
	cmd.Dir = p.base
	cmd.Env = []string{"HOME=" + p.base, "CODEX_HOME=" + p.base, "TMPDIR=" + p.base, "PATH=" + os.Getenv("PATH"), "USER=" + os.Getenv("USER"), "LANG=en_US.UTF-8", "TERM=xterm-256color"}
	cmd.WaitDelay = 4 * time.Second
	return cmd
}

func (p *probe) start(cmd *exec.Cmd) func() {
	check(p.t, cmd.Start())
	stop := sync.OnceFunc(func() {
		_ = cmd.Process.Signal(unix.SIGTERM)
		timer := time.AfterFunc(4*time.Second, func() { _ = cmd.Process.Kill() })
		defer timer.Stop()
		_ = cmd.Wait()
	})
	p.t.Cleanup(stop)
	return stop
}

func (p *probe) run(unknown bool, args ...string) []byte {
	ctx, cancel := context.WithTimeout(p.t.Context(), 12*time.Second)
	defer cancel()
	cmd := p.command(ctx, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	check(p.t, ctx.Err())
	if unknown {
		if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() <= 0 {
			p.t.Fatalf("expected unknown thread rejection, got %v", err)
		}
	} else {
		check(p.t, err)
	}
	p.t.Logf("%s exit %d, failed to resume warning %t", args[0], cmd.ProcessState.ExitCode(), strings.Contains(strings.ToLower(stderr.String()), "failed to resume"))
	return out
}

func (p *probe) wait(label string, ready func() bool) {
	p.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ready() {
		if time.Now().After(deadline) {
			p.t.Fatalf("timeout waiting for %s", label)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func (p *probe) prepareProfile()    { p.session(true) }
func (p *probe) busyThread() string { return p.session(false) }
func (p *probe) session(prepare bool) string {
	t := p.t
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	check(t, err)
	defer master.Close()
	slave, err := os.OpenFile(slavePath(t, int(master.Fd())), os.O_RDWR|unix.O_NOCTTY, 0)
	check(t, err)
	defer slave.Close()
	check(t, unix.IoctlSetWinsize(int(slave.Fd()), unix.TIOCSWINSZ, &unix.Winsize{Row: 45, Col: 150}))
	cmd := p.command(t.Context(), "--remote", p.socket, "--no-alt-screen")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	stop := p.start(cmd)
	defer stop()
	p.submit(master, prepare)
	if prepare {
		return ""
	}
	p.wait("busy beta", p.model.busy.Load)
	prompts := p.prompts("")
	if len(prompts) != 1 || prompts[0].Prompt != "beta" {
		t.Fatalf("expected beta hook, got %v", prompts)
	}
	id := prompts[0].Thread
	p.run(false, "queue", "--remote", p.socket, "--thread", id, "--message", "gamma")
	close(p.model.release)
	p.wait("MCP receipt for busy thread", func() bool { b, _ := os.ReadFile(filepath.Join(p.base, "receipt")); return string(b) == id })
	t.Log("MCP receipt matched the busy thread")
	return id
}

func (p *probe) submit(master *os.File, prepare bool) {
	var screen bytes.Buffer
	var mu sync.Mutex
	go func() {
		buf := make([]byte, 65536)
		for {
			n, err := master.Read(buf)
			if err != nil {
				return
			}
			mu.Lock()
			screen.Write(buf[:n])
			mu.Unlock()
			if bytes.Contains(buf[:n], []byte("\x1b[6n")) {
				_, _ = master.WriteString("\x1b[1;1R")
			}
		}
	}()
	expect := func(text string) {
		p.wait(text, func() bool {
			mu.Lock()
			defer mu.Unlock()
			return strings.Contains(strings.ToLower(screen.String()), text)
		})
	}
	send := func(s string) { _, err := master.WriteString(s); check(p.t, err) }
	if prepare {
		expect("review hooks")
		send("\r")
		expect("trust all")
		time.Sleep(350 * time.Millisecond)
		send("t")
		p.wait("isolated hook setup", func() bool {
			b, _ := os.ReadFile(filepath.Join(p.base, "config.toml"))
			return bytes.Count(b, []byte("trusted_hash")) >= 4
		})
		return
	}
	expect("gpt-5")
	time.Sleep(300 * time.Millisecond)
	send("beta")
	time.Sleep(200 * time.Millisecond)
	send("\r")
}

func (p *probe) resume(active string) string {
	data := p.run(false, "exec", "--skip-git-repo-check", "--json", "alpha")
	var started struct {
		ID string `json:"thread_id"`
	}
	check(p.t, json.NewDecoder(bytes.NewReader(data)).Decode(&started))
	if started.ID == "" || started.ID == active {
		p.t.Fatal("expected a separate exec thread")
	}
	queue := func(id string, unknown bool) {
		p.run(unknown, "queue", "--remote", p.socket, "--thread", id, "--message", "delta", "--resume")
	}
	for i := range 2 {
		queue(started.ID, false)
		p.wait("resumed user message", func() bool { return len(p.messages(started.ID)) >= i+2 })
	}
	queue("11111111-1111-4111-8111-111111111111", true)
	return started.ID
}

func (p *probe) prompts(id string) []event {
	f, err := os.Open(filepath.Join(p.base, "events"))
	check(p.t, err)
	defer f.Close()
	dec := json.NewDecoder(f)
	var prompts []event
	for dec.More() {
		var e event
		check(p.t, dec.Decode(&e))
		if e.Name == "UserPromptSubmit" && (id == "" || e.Thread == id) {
			prompts = append(prompts, e)
		}
	}
	return prompts
}

func (p *probe) messages(id string) []string {
	paths, err := filepath.Glob(filepath.Join(p.base, "sessions", "*", "*", "*", "*"+id+".jsonl"))
	check(p.t, err)
	if len(paths) != 1 {
		p.t.Fatalf("expected one rollout, got %d", len(paths))
	}
	f, err := os.Open(paths[0])
	check(p.t, err)
	defer f.Close()
	var messages []string
	dec := json.NewDecoder(f)
	for dec.More() {
		var row struct {
			Payload struct {
				Role    string
				Content json.RawMessage
			}
		}
		err = dec.Decode(&row)
		if errors.Is(err, io.ErrUnexpectedEOF) {
			break
		}
		check(p.t, err)
		if row.Payload.Role != "user" {
			continue
		}
		var parts []struct{ Text string }
		check(p.t, json.Unmarshal(row.Payload.Content, &parts))
		for _, part := range parts {
			if part.Text == "alpha" || part.Text == "delta" {
				messages = append(messages, part.Text)
			}
		}
	}
	return messages
}
