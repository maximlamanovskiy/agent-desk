package main

import (
	"fmt"
	"html"
	"os"
)

const serviceCommand = "launchd"

func serviceDefinition(root string) error {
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
