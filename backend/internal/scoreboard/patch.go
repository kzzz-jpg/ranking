package scoreboard

import (
	"bytes"
	"os"
	"regexp"
)

// CMS list endpoints that the Ranking webview fetches as bare directory URLs.
// The dump stores each as <dir>/index.json; on servers that do not resolve a
// directory index to index.json these requests 404 and the board stays empty.
// Rewriting the list URLs to explicit index.json files makes the dump portable
// to any static server.
var cmsListURLPatterns = []struct {
	from, to *regexp.Regexp
}{
	{regexp.MustCompile(`return "contests/";`), regexp.MustCompile(`return "contests/index.json";`)},
	{regexp.MustCompile(`return "tasks/";`), regexp.MustCompile(`return "tasks/index.json";`)},
	{regexp.MustCompile(`return "teams/";`), regexp.MustCompile(`return "teams/index.json";`)},
	{regexp.MustCompile(`return "users/";`), regexp.MustCompile(`return "users/index.json";`)},
}

// PatchConfigJS rewrites a dumped Config.js so its list fetches target explicit
// index.json files. It is idempotent: already-patched input is returned as-is.
func PatchConfigJS(data []byte) []byte {
	out := data
	for _, p := range cmsListURLPatterns {
		if !p.to.Match(out) {
			out = p.from.ReplaceAll(out, []byte(p.to.String()))
		}
	}
	return out
}

// PatchConfigJSFile reads Config.js at path, patches it in place if needed.
// Returns whether the file was modified.
func PatchConfigJSFile(path string) (bool, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return false, err
	}
	patched := PatchConfigJS(data)
	if bytes.Equal(data, patched) {
		return false, nil
	}
	return true, os.WriteFile(path, patched, 0o644)
}