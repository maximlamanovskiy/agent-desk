package desktop

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"time"

	"agent-desk/internal/host"
)

type Host struct{}

var uuid = regexp.MustCompile("^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$")

func (Host) ValidateTarget(target string) error {
	if target != "" {
		return errors.New("desktop does not accept a target")
	}
	return nil
}

func (Host) ValidateReference(ref string) error {
	if !uuid.MatchString(ref) {
		return errors.New("invalid desktop thread ID")
	}
	return nil
}

func (h Host) Focus(ctx context.Context, ref string) error {
	if err := h.ValidateReference(ref); err != nil {
		return err
	}
	return openThread(ctx, "codex://threads/"+ref)
}

func (h Host) Launch(ctx context.Context, request host.Launch) (host.Receipt, error) {
	if err := h.ValidateTarget(request.Target); err != nil {
		return host.Receipt{}, fmt.Errorf("%w: %w", host.ErrNotStarted, err)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	return h.start(ctx, request)
}
func (h Host) start(ctx context.Context, request host.Launch) (host.Receipt, error) {
	client, err := connect(ctx)
	if err != nil {
		return host.Receipt{}, fmt.Errorf("%w: connect to Codex daemon (check AGENT_DESK_DESKTOP_SOCKET): %w", host.ErrNotStarted, err)
	}
	defer client.close()
	var started struct{ Thread struct{ ID string } }
	if err := client.call(2, "thread/start", params{"cwd": request.CWD}, &started); err != nil {
		return host.Receipt{}, err
	}
	id := started.Thread.ID
	if err := h.ValidateReference(id); err != nil {
		return host.Receipt{}, err
	}
	receipt := host.Receipt{ThreadID: id, Reference: id}
	if request.OnThread != nil {
		if err := request.OnThread(ctx, id); err != nil {
			return receipt, fmt.Errorf("bind desktop thread: %w", err)
		}
	}
	if err = client.startTurn(id, request.Prompt); err != nil {
		return receipt, err
	}
	h.showDispatcher(ctx, request, id)
	return receipt, nil
}

func (client *client) startTurn(id, prompt string) error {
	var turn struct{ Turn struct{ ID string } }
	input := []params{{"type": "text", "text": prompt}}
	if err := client.call(3, "turn/start", params{"threadId": id, "input": input}, &turn); err != nil {
		return err
	}
	if turn.Turn.ID == "" {
		return errors.New("missing Codex turn ID")
	}
	return nil
}

type params map[string]any

func connect(ctx context.Context) (*client, error) {
	args := []string{"app-server", "proxy"}
	if socket := os.Getenv("AGENT_DESK_DESKTOP_SOCKET"); socket != "" {
		if !filepath.IsAbs(socket) {
			return nil, errors.New("desktop socket must be an absolute path")
		}
		args = append(args, "--sock", socket)
	}
	if len(args) == 2 {
		if err := ensureDaemon(ctx); err != nil {
			return nil, err
		}
	}
	c, err := startProxy(exec.CommandContext(ctx, "codex", args...))
	if err != nil {
		return nil, err
	}
	if err = c.initialize(); err != nil {
		c.close()
		return nil, err
	}
	return c, nil
}

func (c *client) initialize() error {
	if err := c.upgrade(); err != nil {
		return err
	}
	info := params{"name": "agent_desk", "version": "1"}
	if err := c.call(1, "initialize", params{"clientInfo": info}, new(params)); err != nil {
		return err
	}
	return c.writeFrame(1, []byte(`{"method":"initialized"}`))
}

func (c *client) call(id int, method string, body params, result any) error {
	data, err := json.Marshal(params{"method": method, "id": id, "params": body})
	if err != nil {
		return err
	}
	if err := c.writeFrame(1, data); err != nil {
		return fmt.Errorf("send %s: %w", method, err)
	}
	return c.receive(id, method, result)
}

func (c *client) receive(id int, method string, result any) error {
	for {
		data, err := c.message()
		if err != nil {
			return fmt.Errorf("receive %s: %w", method, err)
		}
		var response struct {
			ID     json.RawMessage
			Method string
			Result json.RawMessage
			Error  *struct{ Code int }
		}
		if err := json.Unmarshal(data, &response); err != nil {
			return err
		}
		if response.Method != "" || string(response.ID) != fmt.Sprint(id) {
			continue
		}
		if response.Error != nil {
			return fmt.Errorf("request %s rejected by Codex (code %d)", method, response.Error.Code)
		}
		return json.Unmarshal(response.Result, result)
	}
}

func ensureDaemon(ctx context.Context) error {
	path := filepath.Join(os.Getenv("CODEX_HOME"), "app-server-control", "app-server-control.sock")
	if _, e := os.Stat(path); os.IsNotExist(e) {
		return exec.CommandContext(ctx, "codex", "app-server", "daemon", "start").Run()
	}
	return nil
}

func (h Host) showDispatcher(ctx context.Context, request host.Launch, id string) {
	if request.Dispatcher && os.Getenv("AGENT_DESK_PERSONAL") == "1" && os.Getenv("AGENT_DESK_DESKTOP_SOCKET") == "" {
		_ = h.Focus(ctx, id)
	}
}
