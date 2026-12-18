package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const serviceCommand = "systemd"

func serviceDefinition(root string) error {
	binary, err := os.Executable()
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	unit, err := userUnit(binary, home, root)
	if err != nil {
		return err
	}
	_, err = fmt.Print(unit)
	return err
}
func userUnit(binary, home, root string) (string, error) {
	if !filepath.IsAbs(binary) || !filepath.IsAbs(home) || !filepath.IsAbs(root) {
		return "", errors.New("absolute paths required")
	}
	vars := []string{"AGENT_DESK_PROFILE=" + root, "CODEX_HOME=" + filepath.Join(home, ".codex"), "PATH=" + filepath.Dir(binary) + ":" + os.Getenv("PATH")}
	for _, key := range []string{"XDG_DATA_HOME", "AGENT_DESK_PERSONAL", "AGENT_DESK_LAUNCH", "AGENT_DESK_QUEUE", "AGENT_DESK_CWD_ROOT", "AGENT_DESK_DESKTOP_SOCKET", "AGENT_DESK_VIEW_ONLY", "AGTERM_SOCKET"} {
		if value := os.Getenv(key); value != "" {
			vars = append(vars, key+"="+value)
		}
	}
	if strings.ContainsAny(binary+strings.Join(vars, ""), "\r\n") {
		return "", errors.New("line breaks in service configuration")
	}
	var b strings.Builder
	b.WriteString("[Unit]\nDescription=Agent Desk\n\n[Service]\nType=simple\nUMask=0077\n")
	for _, v := range vars {
		fmt.Fprintf(&b, "Environment=%s\n", quoteUnit(v))
	}
	fmt.Fprintf(&b, "ExecStart=%s serve\n", quoteUnit(strings.ReplaceAll(binary, "$", "$$")))
	b.WriteString("Restart=on-failure\nRestartSec=3\n\n[Install]\nWantedBy=default.target\n")
	return b.String(), nil
}
func quoteUnit(s string) string {
	return `"` + strings.NewReplacer("%", "%%", `\`, `\\`, `"`, `\"`).Replace(s) + `"`
}
