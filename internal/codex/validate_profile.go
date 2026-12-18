package codex

import (
	"errors"
	"os"
	"path/filepath"

	"agent-desk/internal/host"
	"agent-desk/internal/platform"
)

var errProfile = errors.New("launch blocked: verify Codex profile paths")

func (Adapter) ValidateProfile() error {
	_, err := profileEnvironment()
	return err
}

func profileEnvironment() ([]string, error) {
	profile, err := filepath.EvalSymlinks(os.Getenv("AGENT_DESK_PROFILE"))
	if err != nil || !filepath.IsAbs(profile) || profile == "/" {
		return nil, errProfile
	}
	home, code := os.Getenv("HOME"), os.Getenv("CODEX_HOME")
	if !validProfile(profile, home, code) {
		return nil, errProfile
	}
	return []string{"HOME=" + home, "CODEX_HOME=" + code, "AGENT_DESK_PROFILE=" + profile}, nil
}

func validProfile(profile, home, code string) bool {
	if os.Getenv("AGENT_DESK_PERSONAL") != "1" {
		return host.Inside(profile, home) && host.Inside(profile, code)
	}
	return filepath.IsAbs(home) && home != "/" && code == filepath.Join(home, ".codex") && profile == platform.DataDir(home)
}
