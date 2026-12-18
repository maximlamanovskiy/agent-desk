package platform

import "path/filepath"

func DataDir(home string) string {
	return filepath.Join(home, "Library/Application Support/agent-desk")
}
