package dump

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cmsrank/internal/netutil"
	"cmsrank/internal/scoreboard"
)

// CMSDumper fetches a CMS Ranking webview tree from a base URL into a directory.
type CMSDumper struct {
	client *http.Client
}

// NewCMSDumper builds a dumper. TLS verification is on by default; set
// insecureTLS to accommodate self-signed CMS endpoints. The dialer blocks
// loopback, link-local (cloud metadata) and private IP ranges unless
// allowPrivate is set.
func NewCMSDumper(insecureTLS, allowPrivate bool) *CMSDumper {
	return &CMSDumper{client: netutil.NewClient(netutil.Options{
		Timeout:      60 * time.Second,
		InsecureTLS:  insecureTLS,
		AllowPrivate: allowPrivate,
	})}
}

// Run fetches the full ranking tree from baseURL into destDir and patches
// Config.js so the dump is portable to any static server.
func (d *CMSDumper) Run(baseURL, destDir string, log func(string, ...any)) error {
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	mustSave := func(path string, alt ...string) error {
		_, err := d.dumpSave(baseURL, path, destDir, log, alt...)
		return err
	}

	// Directory list endpoints: store as <dir>/index.json.
	lists := []string{"contests/", "tasks/", "teams/", "users/", "subchanges/", "submissions/"}
	listData := map[string]map[string]json.RawMessage{}
	for _, p := range lists {
		// Fetch without saving: a bare "contests" file would collide with the
		// "contests/" directory we are about to create.
		data, err := d.dump(baseURL, p, destDir, false, log)
		if err != nil {
			if p == "subchanges/" || p == "submissions/" {
				log("no %s found: %v", p, err)
				continue
			}
			return fmt.Errorf("%s: %w", p, err)
		}
		// Save the raw bytes as <dir>/index.json (preserve key order/content).
		dir := filepath.Join(destDir, filepath.Clean("/"+p))
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "index.json"), data, 0o644); err != nil {
			return err
		}
		log("finished %sindex.json", p)
		// Parse keys for sublist/flags loops.
		if p == "users/" || p == "teams/" {
			var m map[string]json.RawMessage
			if err := json.Unmarshal(data, &m); err == nil {
				listData[p] = m
			}
		}
	}

	// Flat JSON endpoints.
	for _, p := range []string{"history", "scores"} {
		if err := mustSave(p); err != nil {
			log("warning: %s: %v", p, err)
		} else {
			log("finished %s", p)
		}
	}

	// Static assets (JS/CSS/HTML/images).
	assets := []string{
		"img/close.png", "img/face.png", "img/favicon.ico", "img/flag.png",
		"img/logo.png", "img/tick_black.png", "img/tick_white.png",
		"lib/eventsource.js", "lib/explorercanvas.js", "lib/jquery.js", "lib/raphael.js",
		"Chart.js", "Config.js", "DataStore.js", "HistoryStore.js", "Overview.js",
		"Ranking.css", "Ranking.js", "Scoreboard.js", "TeamSearch.js", "TimeView.js",
		"UserDetail.js", "logo",
	}
	for _, a := range assets {
		alt := ""
		if a == "Ranking.html" {
			alt = "index.html"
		}
		if err := mustSave(a, alt); err != nil {
			log("warning: %s: %v", a, err)
		}
	}
	// Ranking.html becomes index.html (the entry point).
	if err := mustSave("Ranking.html", "index.html"); err != nil {
		// Some endpoints serve the page at index.html instead.
		if err2 := mustSave("index.html"); err2 != nil {
			return fmt.Errorf("Ranking.html/index.html: %w", err)
		}
	}

	// Per-user submission lists and per-team flags.
	if users := listData["users/"]; users != nil {
		if err := os.MkdirAll(filepath.Join(destDir, "sublist"), 0o755); err != nil {
			return err
		}
		for u := range users {
			if err := mustSave(filepath.Join("sublist", u)); err != nil {
				log("warning: sublist/%s: %v", u, err)
			}
		}
		log("finished sublist/*")
	}
	if teams := listData["teams/"]; teams != nil {
		if err := os.MkdirAll(filepath.Join(destDir, "flags"), 0o755); err != nil {
			return err
		}
		for t := range teams {
			if err := mustSave(filepath.Join("flags", t)); err != nil {
				log("warning: flags/%s: %v", t, err)
			}
		}
		log("finished flags/*")
	}

	// Patch Config.js so list fetches target explicit index.json files.
	if changed, err := scoreboard.PatchConfigJSFile(filepath.Join(destDir, "Config.js")); err != nil {
		log("warning: patch Config.js: %v", err)
	} else if changed {
		log("patched Config.js")
	}

	log("finished")
	return nil
}

func (d *CMSDumper) dump(baseURL, rel, destDir string, save bool, log func(string, ...any)) ([]byte, error) {
	u, err := joinURL(baseURL, rel)
	if err != nil {
		return nil, err
	}
	body, err := d.fetchWithRetry(u, log)
	if err != nil {
		return nil, err
	}
	if save {
		savePath := filepath.Join(destDir, filepath.Clean("/"+rel))
		if err := os.MkdirAll(filepath.Dir(savePath), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(savePath, body, 0o644); err != nil {
			return nil, err
		}
	}
	return body, nil
}

func (d *CMSDumper) dumpSave(baseURL, rel, destDir string, log func(string, ...any), alt ...string) ([]byte, error) {
	target := rel
	if len(alt) > 0 && alt[0] != "" {
		target = alt[0]
	}
	u, err := joinURL(baseURL, rel)
	if err != nil {
		return nil, err
	}
	body, err := d.fetchWithRetry(u, log)
	if err != nil {
		return nil, err
	}
	savePath := filepath.Join(destDir, filepath.Clean("/"+target))
	if err := os.MkdirAll(filepath.Dir(savePath), 0o755); err != nil {
		return nil, err
	}
	return body, os.WriteFile(savePath, body, 0o644)
}

func (d *CMSDumper) fetchWithRetry(u string, log func(string, ...any)) ([]byte, error) {
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		req, err := http.NewRequest(http.MethodGet, u, nil)
		if err != nil {
			return nil, err
		}
		resp, err := d.client.Do(req)
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			lastErr = fmt.Errorf("status %d for %s", resp.StatusCode, u)
			continue
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		return body, nil
	}
	return nil, lastErr
}

func joinURL(baseURL, rel string) (string, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(rel)
	if err != nil {
		return "", err
	}
	resolved := base.ResolveReference(ref)
	if err := netutil.CheckURL(resolved); err != nil {
		return "", err
	}
	return resolved.String(), nil
}
