package web

import (
	"agent-desk/internal/composition"
	"agent-desk/internal/storage"
	"context"
	"net/url"
	"strings"
	"testing"
)

func TestPanelLanguage(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	first, closeFirst := openPanel(t, dir)
	checkLanguage(t, first, "en")
	changeLanguage(t, first, "ru", requestID, 200)
	closeFirst()

	fresh, closeFresh := openPanel(t, dir)
	defer closeFresh()
	checkLanguage(t, fresh, "ru")
	changeLanguage(t, fresh, "other", "6dfe3b09-c152-417b-9310-82039b1f1f10", 422)
	checkLanguage(t, fresh, "ru")
	changeLanguage(t, fresh, "en", "a072df15-b991-4d18-83b3-ec31eac7497e", 200)
	checkLanguage(t, loginBrowser(t, fresh.server), "en")
}

func openPanel(t *testing.T, dir string) (browser, func()) {
	t.Helper()
	db, err := composition.Open(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	desk := &composition.Desk{DB: db}
	s := New(desk.Call)
	s.Language = func(ctx context.Context) (string, error) { return storage.Language(ctx, db) }
	return loginBrowser(t, s), func() {
		if err := db.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func changeLanguage(t *testing.T, b browser, lang, id string, status int) {
	t.Helper()
	r := b.send("/v1/actions/setLanguage", url.Values{"requestId": {id}, "language": {lang}})
	if r.Code != status {
		t.Fatalf("set %s: %d %s", lang, r.Code, r.Body.String())
	}
}

func checkLanguage(t *testing.T, b browser, lang string) {
	t.Helper()
	expected := map[string]string{"/": "Refresh", "/v1/view/sessions": "Sessions", "/v1/view/missing": "Record not found."}
	if lang == "ru" {
		expected = map[string]string{"/": "Обновить", "/v1/view/sessions": "Сессии", "/v1/view/missing": "Запись отсутствует."}
	}
	for path, want := range expected {
		r := b.send(path, nil)
		if r.Header().Get("Content-Language") != lang || !strings.Contains(r.Body.String(), want) {
			t.Fatalf("%s expected %q, got %s", path, want, r.Body.String())
		}
	}
}
