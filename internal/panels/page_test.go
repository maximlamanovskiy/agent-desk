package panels

import (
	"net/url"
	"testing"
)

func TestPanelDeepLink(t *testing.T) {
	t.Parallel()
	page := Page{Origin: "http://127.0.0.1:8080", Section: "questions", Code: "test"}
	u, err := url.Parse(page.address("agterm", "a&b#c"))
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if q.Get("section") != page.Section || q.Get("host") != "agterm" || q.Get("target") != "a&b#c" || len(q) != 3 || u.Fragment != page.Code {
		t.Fatal("panel context or fragment lost")
	}
}
