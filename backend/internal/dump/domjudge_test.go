package dump

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// fakeDOMjudge serves a minimal DOMjudge v4 API. It records the auth header.
type fakeDOMjudge struct {
	mu       sync.Mutex
	gotAuth  string
	contest  string // the single contest id served by /contests/{id}
	listBody string
}

func (f *fakeDOMjudge) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.gotAuth = r.Header.Get("Authorization")
		f.mu.Unlock()

		p := r.URL.Path
		switch {
		case strings.HasPrefix(p, "/api/v4/contests/") && strings.HasSuffix(p, "/scoreboard"):
			io.WriteString(w, `{"scoreboard":[{"rank":1}],"rows":[]}`)
		case strings.HasPrefix(p, "/api/v4/contests/") && strings.HasSuffix(p, "/problems"):
			io.WriteString(w, `[{"id":"p1","label":"A"}]`)
		case strings.HasPrefix(p, "/api/v4/contests/") && strings.HasSuffix(p, "/teams"):
			io.WriteString(w, `[]`)
		case strings.HasPrefix(p, "/api/v4/contests/") && strings.HasSuffix(p, "/groups"):
			w.WriteHeader(http.StatusNotFound)
		case strings.HasPrefix(p, "/api/v4/contests/") && strings.HasSuffix(p, "/organizations"):
			w.WriteHeader(http.StatusNotFound)
		case p == "/api/v4/contests":
			io.WriteString(w, f.listBody)
		case strings.HasPrefix(p, "/api/v4/contests/"):
			cid := strings.TrimPrefix(p, "/api/v4/contests/")
			if cid == f.contest {
				io.WriteString(w, `{"id":"`+f.contest+`","cid":1,"shortname":"con","name":"Test Contest"}`)
			} else {
				w.WriteHeader(http.StatusNotFound)
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
}

func (f *fakeDOMjudge) lastAuth() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.gotAuth
}

func TestDOMjudgeDumper_Run_WritesAllFiles(t *testing.T) {
	f := &fakeDOMjudge{contest: "con-1", listBody: `[{"id":"con-1","cid":1,"shortname":"con","name":"Test"}]`}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()

	dest := t.TempDir()
	d := NewDOMjudgeDumper(true, true)
	if err := d.Run(DOMjudgeConfig{
		APIBase: srv.URL, ContestID: "con-1", APIUser: "u", APISecret: "s",
	}, dest, func(string, ...any) {}); err != nil {
		t.Fatalf("Run: %v", err)
	}

	for _, name := range []string{
		"contest.json", "problems.json", "teams.json",
		"groups.json", "organizations.json", "scoreboard.json",
	} {
		if _, err := os.Stat(filepath.Join(dest, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
	// groups/organizations 404-tolerated as empty arrays.
	g, _ := os.ReadFile(filepath.Join(dest, "groups.json"))
	if string(g) != "[]" {
		t.Errorf("groups.json = %q, want []", g)
	}
	// Pretty-printed (indented).
	sb, _ := os.ReadFile(filepath.Join(dest, "scoreboard.json"))
	if !strings.Contains(string(sb), "\n  ") {
		t.Errorf("scoreboard.json not pretty-printed:\n%s", sb)
	}
	// Contest JSON is valid and carries the id.
	var c map[string]any
	if err := json.Unmarshal(sb, &c); err != nil {
		t.Errorf("scoreboard.json invalid: %v", err)
	}
	// Basic auth forwarded.
	auth := f.lastAuth()
	if !strings.HasPrefix(auth, "Basic ") {
		t.Errorf("Basic auth header not sent; got %q", auth)
	}
}

func TestDOMjudgeDumper_ResolveContestID_FastPath(t *testing.T) {
	f := &fakeDOMjudge{contest: "con-1", listBody: `[]`}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	d := NewDOMjudgeDumper(true, true)
	got, err := d.resolveContestID(srv.URL+"/api/v4", "con-1", "u", "s")
	if err != nil {
		t.Fatalf("resolveContestID: %v", err)
	}
	if got != "con-1" {
		t.Errorf("resolveContestID fast path = %q, want con-1", got)
	}
}

func TestDOMjudgeDumper_ResolveContestID_ListMatchByShortname(t *testing.T) {
	f := &fakeDOMjudge{contest: "con-1", listBody: `[{"id":"con-1","cid":1,"shortname":"mycon","name":"Test"}]`}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	d := NewDOMjudgeDumper(true, true)
	// "mycon" does not resolve directly (server only serves "con-1" at
	// /contests/{id}); the dumper must list and match by shortname.
	got, err := d.resolveContestID(srv.URL+"/api/v4", "mycon", "u", "s")
	if err != nil {
		t.Fatalf("resolveContestID: %v", err)
	}
	if got != "con-1" {
		t.Errorf("resolveContestID list match = %q, want con-1", got)
	}
}

func TestDOMjudgeDumper_ResolveContestID_SingleContestFallback(t *testing.T) {
	f := &fakeDOMjudge{contest: "con-1", listBody: `[{"id":"con-1","cid":1,"shortname":"con","name":"Test"}]`}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	d := NewDOMjudgeDumper(true, true)
	// "nope" matches nothing, but exactly one contest exists -> use it.
	got, err := d.resolveContestID(srv.URL+"/api/v4", "nope", "u", "s")
	if err != nil {
		t.Fatalf("resolveContestID: %v", err)
	}
	if got != "con-1" {
		t.Errorf("single-contest fallback = %q, want con-1", got)
	}
}

func TestDOMjudgeDumper_ResolveContestID_NotFoundMultiple(t *testing.T) {
	f := &fakeDOMjudge{contest: "con-1", listBody: `[{"id":"con-1","shortname":"a"},{"id":"con-2","shortname":"b"}]`}
	srv := httptest.NewServer(f.handler())
	defer srv.Close()
	d := NewDOMjudgeDumper(true, true)
	if _, err := d.resolveContestID(srv.URL+"/api/v4", "nope", "u", "s"); err == nil {
		t.Fatal("resolveContestID succeeded for unknown id with >1 contests; want error")
	}
}

func TestDOMjudgeDumper_ResolveContestID_Empty(t *testing.T) {
	d := NewDOMjudgeDumper(true, true)
	if _, err := d.resolveContestID("http://x/api/v4", "", "", ""); err == nil {
		t.Fatal("resolveContestID('') succeeded; want error")
	}
}

func TestDOMjudgeDumper_Run_AbortsOnMissingScoreboard(t *testing.T) {
	// Server 404s the scoreboard endpoint (a required one).
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/scoreboard") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/v4/contests/") {
			io.WriteString(w, `{}`)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer srv.Close()
	d := NewDOMjudgeDumper(true, true)
	err := d.Run(DOMjudgeConfig{APIBase: srv.URL, ContestID: "c"}, t.TempDir(), func(string, ...any) {})
	if err == nil {
		t.Fatal("Run succeeded with scoreboard 404; want error")
	}
	if !strings.Contains(err.Error(), "scoreboard") {
		t.Errorf("error should mention scoreboard: %v", err)
	}
}
