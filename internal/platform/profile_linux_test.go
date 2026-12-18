package platform

import "testing"

func TestDataDir(t *testing.T) {
	for _, tc := range []struct{ name, env, want string }{
		{"xdg", "/var/lib/test", "/var/lib/test/agent-desk"},
		{"default", "", "/home/u/.local/share/agent-desk"},
		{"relative", "dir", "/home/u/.local/share/agent-desk"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("XDG_DATA_HOME", tc.env)
			if got := DataDir("/home/u"); got != tc.want {
				t.Fatal(got)
			}
		})
	}
}
