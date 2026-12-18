package agterm

import "testing"

func TestOnlyExactOpenWindowIsEligible(t *testing.T) {
	t.Parallel()
	reply := []byte(`{"ok":true,"result":{"windows":[{"id":"on-screen","open":true},{"id":"closed","open":false}]}}`)
	for _, tc := range []struct {
		id      string
		allowed bool
	}{{"on-screen", true}, {"closed", false}, {"on", false}, {"active", false}} {
		t.Run(tc.id, func(t *testing.T) {
			t.Parallel()
			if openWindow(reply, tc.id) != tc.allowed {
				t.Fatal("incorrect launch target")
			}
		})
	}
}
