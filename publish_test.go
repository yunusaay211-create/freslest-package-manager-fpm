package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestOriginRules(t *testing.T) {
	for _, origin := range []string{"http://store.invalid", "https://a:b@example.org", "https://host/path", "file:///tmp", "https://example.org?q=1", "//host"} {
		if _, err := newStore(origin, "reader"); err == nil {
			t.Errorf("unsafe origin %s", origin)
		}
	}
	for _, origin := range []string{"https://example.org/", "http://127.0.0.1:8787", "http://localhost:8787"} {
		_, err := newStore(origin, "reader")
		must(t, err)
	}
}
func TestPublishStopsOnFailedPreview(t *testing.T) {
	var submits atomic.Int32
	const marker = "private-response-content"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/preview" {
			http.Error(w, marker, 403)
			return
		}
		submits.Add(1)
	}))
	defer server.Close()
	c, err := newStore(server.URL, "reader")
	must(t, err)
	err = c.submit(project{}, bundle{"sample.zip", []byte("sample")}, false)
	fails(t, err, "403")
	if submits.Load() != 0 || strings.Contains(err.Error(), marker) {
		t.Fatal("unexpected upload or unfiltered error")
	}
}
func TestNoRedirectOrMismatchedResult(t *testing.T) {
	var other atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/login":
			http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
		case "/api/preview":
			fmt.Fprintln(w, `{"id":"another-app","version":2}`)
		default:
			other.Add(1)
		}
	}))
	defer server.Close()
	c, err := newStore(server.URL, "reader")
	must(t, err)
	fails(t, c.login([]byte("temporary"), "standalone"), "307")
	fails(t, c.submit(project{}, bundle{"sample.zip", nil}, false), "unexpected app")
	if other.Load() != 0 {
		t.Fatal("unexpected request")
	}
}
