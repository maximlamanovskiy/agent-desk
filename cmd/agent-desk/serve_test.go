package main

import (
	"agent-desk/internal/contract"
	"context"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalService(t *testing.T) {
	t.Parallel()
	root, e := os.MkdirTemp("", "desk-")
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { _ = os.RemoveAll(root) })
	s := socket(filepath.Join(root, "test.sock"))
	ctx, cancel := context.WithCancel(t.Context())
	exited := make(chan error, 1)
	go func() { exited <- serve(ctx, root, s) }()
	defer func() {
		cancel()
		if err := <-exited; err != nil {
			t.Error(err)
		}
	}()
	cli, origin, _ := connect(t, s)
	for _, section := range []string{"sessions", "questions", "assignments", "history", "settings"} {
		resp, err := cli.Get(origin + "/v1/view/" + section)
		if err != nil {
			t.Fatal(err)
		}
		b, e := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if e != nil || resp.StatusCode != 200 || !strings.Contains(string(b), "class=\"shell\"") {
			t.Fatalf("section %s: %d %v", section, resp.StatusCode, e)
		}
	}
}
func connect(t *testing.T, s socket) (*http.Client, string, string) {
	t.Helper()
	ticket := waitForTicket(t, s)
	jar, e := cookiejar.New(nil)
	if e != nil {
		t.Fatal(e)
	}
	client := &http.Client{Jar: jar, Timeout: 3 * time.Second, Transport: &http.Transport{DialContext: (&net.Dialer{}).DialContext}}
	origin := ticket["origin"].(string)
	return client, origin, login(t, client, ticket)
}
func waitForTicket(t *testing.T, s socket) contract.Result {
	t.Helper()
	var ticket contract.Result
	var e error
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		ticket, e = s.call(t.Context(), contract.Command{Op: "ticket"})
		if e == nil {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if e != nil {
		t.Fatal(e)
	}
	return ticket
}
func login(t *testing.T, client *http.Client, ticket contract.Result) string {
	t.Helper()
	origin := ticket["origin"].(string)
	form := url.Values{"code": {ticket["code"].(string)}}
	req, e := http.NewRequestWithContext(t.Context(), "POST", origin+"/v1/session", strings.NewReader(form.Encode()))
	if e != nil {
		t.Fatal(e)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", origin)
	resp, e := client.Do(req)
	if e != nil {
		t.Fatal(e)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 204 || resp.Header.Get("X-CSRF-Token") == "" {
		t.Fatal("local session")
	}
	return resp.Header.Get("X-CSRF-Token")
}
