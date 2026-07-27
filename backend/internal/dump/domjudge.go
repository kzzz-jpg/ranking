package dump

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"cmsrank/internal/netutil"
)

// contestIDRe constrains the admin-supplied contest identifier to a safe set of
// path-segment characters, preventing path traversal (e.g. "..", "/", "%2f")
// from redirecting API requests to arbitrary endpoints.
var contestIDRe = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// DOMjudgeDumper fetches a DOMjudge contest scoreboard snapshot via the v4 API.
type DOMjudgeDumper struct {
	client *http.Client
}

// NewDOMjudgeDumper builds a DOMjudge dumper. TLS verification is on by
// default; set insecureTLS for self-signed installs. The dialer blocks
// loopback, link-local (cloud metadata) and private IP ranges unless
// allowPrivate is set.
func NewDOMjudgeDumper(insecureTLS, allowPrivate bool) *DOMjudgeDumper {
	return &DOMjudgeDumper{client: netutil.NewClient(netutil.Options{
		Timeout:      60 * time.Second,
		InsecureTLS:  insecureTLS,
		AllowPrivate: allowPrivate,
	})}
}

// DOMjudgeConfig describes a DOMjudge source endpoint.
type DOMjudgeConfig struct {
	APIBase   string // e.g. https://domjudge.example
	ContestID string // cid
	APIUser   string
	APISecret string
}

// Run fetches the contest snapshot into destDir as a set of JSON files.
func (d *DOMjudgeDumper) Run(cfg DOMjudgeConfig, destDir string, log func(string, ...any)) error {
	if !contestIDRe.MatchString(cfg.ContestID) {
		return fmt.Errorf("invalid contest id %q (allowed: letters, digits, _ and -)", cfg.ContestID)
	}
	base := strings.TrimRight(cfg.APIBase, "/") + "/api/v4"
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	// Resolve the contest identifier. DOMjudge v4 uses the external string
	// id (shortname) in URL paths on recent installs; older ones accept the
	// numeric cid. Accept whatever the admin typed and normalize to a value
	// the API actually serves.
	cid, err := d.resolveContestID(base, cfg.ContestID, cfg.APIUser, cfg.APISecret)
	if err != nil {
		return err
	}
	if cid != cfg.ContestID {
		log("note: contest id %q resolved to %q", cfg.ContestID, cid)
	}

	endpoints := []struct {
		name string
		path string
		// path is a format string with %s = cid
	}{
		{"contest.json", "contests/%s"},
		{"problems.json", "contests/%s/problems"},
		{"teams.json", "contests/%s/teams"},
		{"groups.json", "contests/%s/groups"},
		{"organizations.json", "contests/%s/organizations"},
		{"scoreboard.json", "contests/%s/scoreboard"},
	}

	for _, ep := range endpoints {
		u := fmt.Sprintf("%s/%s", base, fmt.Sprintf(ep.path, cid))
		body, err := d.fetch(u, cfg.APIUser, cfg.APISecret)
		if err != nil {
			// organizations/groups can be empty on some installs; tolerate.
			if ep.name == "groups.json" || ep.name == "organizations.json" {
				log("warning: %s: %v", ep.name, err)
				if err := os.WriteFile(filepath.Join(destDir, ep.name), []byte("[]"), 0o644); err != nil {
					return err
				}
				continue
			}
			return fmt.Errorf("%s: %w", ep.name, err)
		}
		// Pretty-print for readability of the stored archive.
		var pretty any
		if err := json.Unmarshal(body, &pretty); err == nil {
			if buf, err := json.MarshalIndent(pretty, "", "  "); err == nil {
				body = buf
			}
		}
		if err := os.WriteFile(filepath.Join(destDir, ep.name), body, 0o644); err != nil {
			return err
		}
		log("finished %s", ep.name)
	}
	log("finished")
	return nil
}

// resolveContestID normalizes the admin-supplied contest identifier to a
// value the v4 API accepts in path segments. It first tries the value as-is
// via GET contests/{id}; if that 404s it lists all contests and matches by
// id, cid, or shortname.
func (d *DOMjudgeDumper) resolveContestID(base, want, user, secret string) (string, error) {
	if want == "" {
		return "", fmt.Errorf("empty contest id")
	}
	// Fast path: the value works directly.
	if _, err := d.fetch(base+"/contests/"+want, user, secret); err == nil {
		return want, nil
	}
	// List and match.
	body, err := d.fetch(base+"/contests", user, secret)
	if err != nil {
		return "", fmt.Errorf("resolving contest id: %w", err)
	}
	var contests []struct {
		ID        string `json:"id"`
		Cid       int    `json:"cid"`
		Shortname string `json:"shortname"`
		Name      string `json:"name"`
	}
	if err := json.Unmarshal(body, &contests); err != nil {
		return "", fmt.Errorf("parsing contests list: %w", err)
	}
	for _, c := range contests {
		if c.ID == want || c.Shortname == want || fmt.Sprintf("%d", c.Cid) == want {
			if c.ID != "" {
				return c.ID, nil
			}
		}
	}
	// Last resort: if there's exactly one contest, use it.
	if len(contests) == 1 && contests[0].ID != "" {
		return contests[0].ID, nil
	}
	return "", fmt.Errorf("contest %q not found (have %d contests)", want, len(contests))
}

func (d *DOMjudgeDumper) fetch(u, user, secret string) ([]byte, error) {
	parsed, err := url.Parse(u)
	if err != nil {
		return nil, err
	}
	if err := netutil.CheckURL(parsed); err != nil {
		return nil, err
	}
	req, err := http.NewRequest(http.MethodGet, parsed.String(), nil)
	if err != nil {
		return nil, err
	}
	if user != "" || secret != "" {
		req.SetBasicAuth(user, secret)
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		msg := strings.TrimSpace(string(body))
		// DOMjudge returns a full HTML page for unknown routes; keep the
		// error readable by trimming to the first line / a short prefix.
		if i := strings.IndexByte(msg, '\n'); i > 0 {
			msg = msg[:i]
		}
		if len(msg) > 200 {
			msg = msg[:200] + "…"
		}
		return nil, fmt.Errorf("status %d: %s", resp.StatusCode, msg)
	}
	return io.ReadAll(resp.Body)
}
