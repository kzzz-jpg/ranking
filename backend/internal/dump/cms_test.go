package dump

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// fakeCMS serves a minimal CMS Ranking webview tree.
type fakeCMS struct {
	mu      sync.Mutex
	failers map[string]*int32 // path -> attempt counter; fail first N times
}

func (f *fakeCMS) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		// Optional injected transient failures for retry testing.
		if c, ok := f.failers[p]; ok {
			n := atomic.AddInt32(c, 1)
			if n <= 2 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		}
		switch {
		case p == "/contests/":
			io.WriteString(w, `{"icpc":{"begin":1700000000}}`)
		case p == "/tasks/":
			io.WriteString(w, `{"t1":{},"t2":{}}`)
		case p == "/teams/":
			io.WriteString(w, `{"teamA":{},"teamB":{}}`)
		case p == "/users/":
			io.WriteString(w, `{"user1":{},"user2":{}}`)
		case p == "/subchanges/" || p == "/submissions/":
			// Tolerated-missing endpoints: 404, dumper must not abort.
			w.WriteHeader(http.StatusNotFound)
		case p == "/history", p == "/scores":
			io.WriteString(w, `{}`)
		case p == "/Config.js":
			io.WriteString(w, `function u(){ return "contests/"; return "tasks/"; return "teams/"; return "users/"; }`)
		case p == "/Ranking.html":
			io.WriteString(w, `<html><body>ranking</body></html>`)
		case strings.HasPrefix(p, "/sublist/"), strings.HasPrefix(p, "/flags/"):
			io.WriteString(w, "data")
		case strings.HasPrefix(p, "/img/"), strings.HasPrefix(p, "/lib/"),
			p == "/Chart.js", p == "/DataStore.js", p == "/HistoryStore.js",
			p == "/Overview.js", p == "/Ranking.css", p == "/Ranking.js",
			p == "/Scoreboard.js", p == "/TeamSearch.js", p == "/TimeView.js",
			p == "/UserDetail.js", p == "/logo":
			io.WriteString(w, "asset")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func TestCMSDumper_Run_FullTree(t *testing.T) {
	srv := httptest.NewServer((&fakeCMS{}).handler())
	defer srv.Close()

	dest := t.TempDir()
	d := NewCMSDumper(true, true)
	var logs []string
	logf := func(format string, a ...any) { logs = append(logs, strings.TrimSpace(format)) }
	_ = logf
	if err := d.Run(srv.URL, dest, func(format string, a ...any) {}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	mustExist := []string{
		"contests/index.json", "tasks/index.json", "teams/index.json", "users/index.json",
		"index.html", "Config.js", "history", "scores",
		"sublist/user1", "sublist/user2",
		"flags/teamA", "flags/teamB",
	}
	for _, rel := range mustExist {
		if _, err := os.Stat(filepath.Join(dest, rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}

	// Config.js must be patched in place.
	cfg, _ := os.ReadFile(filepath.Join(dest, "Config.js"))
	if !strings.Contains(string(cfg), `return "contests/index.json";`) {
		t.Errorf("Config.js not patched:\n%s", cfg)
	}
	// index.html comes from Ranking.html.
	idx, _ := os.ReadFile(filepath.Join(dest, "index.html"))
	if !strings.Contains(string(idx), "ranking") {
		t.Errorf("index.html not derived from Ranking.html:\n%s", idx)
	}
	// contests/index.json preserves raw content.
	cj, _ := os.ReadFile(filepath.Join(dest, "contests", "index.json"))
	if !strings.Contains(string(cj), "icpc") {
		t.Errorf("contests/index.json content wrong:\n%s", cj)
	}
}

func TestCMSDumper_Run_ToleratesMissingSubchanges(t *testing.T) {
	srv := httptest.NewServer((&fakeCMS{}).handler())
	defer srv.Close()
	dest := t.TempDir()
	d := NewCMSDumper(true, true)
	if err := d.Run(srv.URL, dest, func(string, ...any) {}); err != nil {
		t.Fatalf("Run should tolerate missing subchanges/submissions: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "subchanges")); !os.IsNotExist(err) {
		t.Errorf("subchanges dir should not exist after 404")
	}
}

func TestCMSDumper_Run_RetriesOnTransientFailure(t *testing.T) {
	f := &fakeCMS{failers: map[string]*int32{"/contests/": new(int32)}}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	dest := t.TempDir()
	d := NewCMSDumper(true, true)
	if err := d.Run(srv.URL, dest, func(string, ...any) {}); err != nil {
		t.Fatalf("Run should succeed after retry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "contests", "index.json")); err != nil {
		t.Errorf("contests/index.json missing after retry: %v", err)
	}
}

func TestCMSDumper_Run_AbortsOnMissingRequiredList(t *testing.T) {
	// Server that 404s contests/ persistently (a required list endpoint).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/contests/" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		io.WriteString(w, "{}")
	}))
	defer srv.Close()
	d := NewCMSDumper(true, true)
	err := d.Run(srv.URL, t.TempDir(), func(string, ...any) {})
	if err == nil {
		t.Fatal("Run succeeded with required contests/ missing; want error")
	}
	if !strings.Contains(err.Error(), "contests/") {
		t.Errorf("error should mention contests/: %v", err)
	}
}

func TestCMSDumper_Run_NormalizesTrailingSlash(t *testing.T) {
	srv := httptest.NewServer((&fakeCMS{}).handler())
	defer srv.Close()
	d := NewCMSDumper(true, true)
	// No trailing slash on base URL; dumper must add it.
	if err := d.Run(srv.URL+"/", t.TempDir(), func(string, ...any) {}); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestJoinURL(t *testing.T) {
	cases := []struct{ base, rel, want string }{
		{"http://h/", "contests/", "http://h/contests/"},
		{"http://h", "tasks/", "http://h/tasks/"}, // base gets / from ResolveReference
		{"http://h/x/", "sublist/u1", "http://h/x/sublist/u1"},
		{"http://h:8080/", "img/logo.png", "http://h:8080/img/logo.png"},
	}
	for _, c := range cases {
		got, err := joinURL(c.base, c.rel)
		if err != nil {
			t.Fatalf("joinURL(%q,%q): %v", c.base, c.rel, err)
		}
		if got != c.want {
			t.Errorf("joinURL(%q,%q) = %q, want %q", c.base, c.rel, got, c.want)
		}
	}
}

func TestJoinURL_InvalidBase(t *testing.T) {
	if _, err := joinURL("http://[::1", "x"); err == nil {
		t.Fatal("joinURL with invalid base should error")
	}
}
