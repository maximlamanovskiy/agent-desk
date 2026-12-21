package web

import (
	"strings"
	"testing"
)

func TestPanelLanguage(t *testing.T) {
	t.Parallel()
	s := New(data)
	for _, tc := range []struct{ cookie, lang, refresh, state, problem string }{
		{"", "en", "Refresh", "Connected", "Record not found."},
		{"ru", "ru", "Обновить", "На связи", "Запись отсутствует."},
		{"other", "en", "Refresh", "Connected", "Record not found."},
	} {
		t.Run(tc.lang+tc.cookie, func(t *testing.T) {
			t.Parallel()
			b := loginBrowser(t, s)
			b.language = tc.cookie
			for path, want := range map[string]string{"/": tc.refresh, "/v1/view/sessions": tc.state, "/v1/view/missing": tc.problem} {
				r := b.send(path, nil)
				if r.Header().Get("Content-Language") != tc.lang || !strings.Contains(r.Body.String(), want) {
					t.Fatalf("%s expected %q, got %s", path, want, r.Body.String())
				}
			}
		})
	}
}
