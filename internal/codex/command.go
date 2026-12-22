package codex

import (
	"os"
	"os/exec"
	"strings"

	"agent-desk/internal/host"
)

func (a Adapter) Command(request host.Launch) (string, error) {
	env, err := profileEnvironment()
	if err != nil {
		return "", err
	}
	executable, err := exec.LookPath("codex")
	if err != nil {
		return "", err
	}
	if request.Prompt == "" {
		request.Prompt = a.Prompt(request.Dispatcher)
	}
	args := append(env, "PATH="+os.Getenv("PATH"), "AGENT_DESK_OPERATION_ID="+request.ID, executable)
	args = append(args, a.Arguments(request.Prompt)...)
	for i, arg := range args {
		args[i] = "'" + strings.ReplaceAll(arg, "'", "'\\''") + "'"
	}
	return "/usr/bin/env " + strings.Join(args, " "), nil
}
