package codex

import "os"

func (Adapter) Arguments(prompt string) []string {
	args := []string{"--no-daemon"}
	if os.Getenv("AGENT_DESK_PERSONAL") != "1" {
		args = append(args, "-c", `cli_auth_credentials_store="file"`, "-c", `mcp_oauth_credentials_store="file"`)
	}
	return append(args, prompt)
}
