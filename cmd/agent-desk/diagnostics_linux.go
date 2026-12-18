package main

import (
	"agent-desk/internal/contract"
	"agent-desk/internal/platform"
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

func desktopLocation() bool {
	file := os.Getenv("GIO_LAUNCHED_DESKTOP_FILE")
	return strings.HasSuffix(file, "/chatgpt.desktop") || strings.HasSuffix(file, "/com.openai.codex.desktop")
}
func diagnostics() contract.Result {
	return contract.Result{"platform": runtime.GOOS, "arch": runtime.GOARCH, "desktop": platform.DesktopHandler(context.Background()), "agterm": installed("agtermctl"), "browserOpener": installed("xdg-open"), "systemctl": installed("systemctl"), "graphicalSession": os.Getenv("DISPLAY") != "" || os.Getenv("WAYLAND_DISPLAY") != ""}
}
func installed(name string) bool { _, err := exec.LookPath(name); return err == nil }
