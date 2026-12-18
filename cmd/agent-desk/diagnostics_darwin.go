package main

import (
	"agent-desk/internal/contract"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func desktopLocation() bool { return os.Getenv("__CFBundleIdentifier") == "com.openai.codex" }
func diagnostics() contract.Result {
	home, _ := os.UserHomeDir()
	path := filepath.Join(home, ".config", "rex")
	content, err := os.ReadFile(filepath.Join(path, "init.lua"))
	return contract.Result{"agterm": version("agterm"), "rex": version("Rex"), "desktop": version("ChatGPT"), "rexRouteConfigured": err == nil && strings.Contains(string(content), `name = "questions"`) && strings.Contains(string(content), `inbox(ctx, "questions")`)}
}
func version(bundle string) string {
	data, e := exec.Command("/usr/bin/plutil", "-extract", "CFBundleShortVersionString", "raw", "-o", "-", "/Applications/"+bundle+".app/Contents/Info.plist").Output()
	if e != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
