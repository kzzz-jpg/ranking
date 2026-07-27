package scoreboard

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestPatchConfigJS_RewritesListURLs(t *testing.T) {
	in := []byte(`function contests_url() { return "contests/"; }
function tasks_url() { return "tasks/"; }
function teams_url() { return "teams/"; }
function users_url() { return "users/"; }
`)
	out := PatchConfigJS(in)
	for _, s := range []string{
		`return "contests/index.json";`,
		`return "tasks/index.json";`,
		`return "teams/index.json";`,
		`return "users/index.json";`,
	} {
		if !bytes.Contains(out, []byte(s)) {
			t.Errorf("patched output missing %q\n%s", s, out)
		}
	}
	for _, old := range []string{`return "contests/";`, `return "tasks/";`, `return "teams/";`, `return "users/";`} {
		if bytes.Contains(out, []byte(old)) {
			t.Errorf("patched output still contains old form %q", old)
		}
	}
}

func TestPatchConfigJS_Idempotent(t *testing.T) {
	once := PatchConfigJS([]byte(`return "contests/";`))
	twice := PatchConfigJS(once)
	if !bytes.Equal(once, twice) {
		t.Errorf("PatchConfigJS is not idempotent\nonce:  %s\ntwice: %s", once, twice)
	}
}

func TestPatchConfigJS_OnlyMatchesExactReturnStatements(t *testing.T) {
	// A bare URL string outside a return must not be rewritten.
	in := []byte(`var base = "contests/"; // comment`)
	out := PatchConfigJS(in)
	if !bytes.Equal(out, in) {
		t.Errorf("PatchConfigJS rewrote a non-return occurrence\n%s", out)
	}
}

func TestPatchConfigJS_NoMatchLeavesUnchanged(t *testing.T) {
	in := []byte(`alert("hello");`)
	out := PatchConfigJS(in)
	if !bytes.Equal(out, in) {
		t.Errorf("PatchConfigJS modified input with no list URLs\n%s", out)
	}
}

func TestPatchConfigJSFile_AppliesAndReportsChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Config.js")
	if err := os.WriteFile(path, []byte(`return "contests/";`), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := PatchConfigJSFile(path)
	if err != nil {
		t.Fatalf("PatchConfigJSFile: %v", err)
	}
	if !changed {
		t.Fatal("reported no change for unpatched file")
	}
	got, _ := os.ReadFile(path)
	if !bytes.Contains(got, []byte(`return "contests/index.json";`)) {
		t.Errorf("file not patched on disk\n%s", got)
	}
}

func TestPatchConfigJSFile_AlreadyPatchedReportsNoChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Config.js")
	if err := os.WriteFile(path, []byte(`return "contests/index.json";`), 0o644); err != nil {
		t.Fatal(err)
	}
	changed, err := PatchConfigJSFile(path)
	if err != nil {
		t.Fatalf("PatchConfigJSFile: %v", err)
	}
	if changed {
		t.Fatal("reported change for already-patched file")
	}
}

func TestPatchConfigJSFile_MissingFileErrors(t *testing.T) {
	changed, err := PatchConfigJSFile(filepath.Join(t.TempDir(), "nope", "Config.js"))
	if err == nil {
		t.Fatal("expected error for missing file, got nil")
	}
	if changed {
		t.Fatal("reported change for missing file")
	}
}
