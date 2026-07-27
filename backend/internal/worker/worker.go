package worker

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"cmsrank/internal/crypto"
	"cmsrank/internal/dump"
	"cmsrank/internal/scoreboard"
	"cmsrank/internal/store"
)

// Worker executes fetch jobs asynchronously.
type Worker struct {
	db      *sql.DB
	box     *crypto.Box
	sb      *scoreboard.Service
	cmsDump *dump.CMSDumper
	djDump  *dump.DOMjudgeDumper
	dataDir string
}

// New creates a Worker. insecureTLS disables TLS verification for dump
// fetches (self-signed judges); allowPrivate permits RFC1918/ULA destinations.
func New(db *sql.DB, box *crypto.Box, sb *scoreboard.Service, dataDir string, insecureTLS, allowPrivate bool) *Worker {
	return &Worker{
		db:      db,
		box:     box,
		sb:      sb,
		cmsDump: dump.NewCMSDumper(insecureTLS, allowPrivate),
		djDump:  dump.NewDOMjudgeDumper(insecureTLS, allowPrivate),
		dataDir: dataDir,
	}
}

// Run executes one job. Intended to be called in its own goroutine.
func (w *Worker) Run(jobID int64) {
	ctx := context.Background()
	job, err := store.GetJob(ctx, w.db, jobID)
	if err != nil {
		return
	}
	_ = store.SetJobRunning(ctx, w.db, jobID)

	logbuf := &strings.Builder{}
	logf := func(format string, args ...any) {
		line := strings.TrimRight(strings.NewReplacer("\n", " ").Replace(
			fmt.Sprintf(format, args...)), " ")
		logbuf.WriteString(line + "\n")
		_ = store.AppendJobLog(ctx, w.db, jobID, line)
	}

	sb, err := store.GetScoreboard(ctx, w.db, job.ScoreboardID)
	if err != nil {
		w.fail(ctx, jobID, logbuf, "load scoreboard: "+err.Error())
		return
	}

	// Dump into a temp directory next to the final one, then swap on success.
	finalDir := w.sb.Dir(sb.StoragePath)
	tempDir := finalDir + ".tmp." + strconv.FormatInt(jobID, 10)
	_ = os.RemoveAll(tempDir)
	defer os.RemoveAll(tempDir)

	var dumpErr error
	switch job.Type {
	case "cms":
		dumpErr = w.cmsDump.Run(job.SourceURL, tempDir, logf)
	case "domjudge":
		cfg, err := w.resolveDOMjudgeConfig(ctx, job.SourceID, job.SourceURL)
		if err != nil {
			w.fail(ctx, jobID, logbuf, "resolve domjudge config: "+err.Error())
			return
		}
		dumpErr = w.djDump.Run(cfg, tempDir, logf)
	default:
		w.fail(ctx, jobID, logbuf, "unknown job type: "+job.Type)
		return
	}
	if dumpErr != nil {
		w.fail(ctx, jobID, logbuf, "dump: "+dumpErr.Error())
		return
	}

	// Swap temp into place.
	if err := os.RemoveAll(finalDir); err != nil {
		w.fail(ctx, jobID, logbuf, "clear final dir: "+err.Error())
		return
	}
	if err := os.Rename(tempDir, finalDir); err != nil {
		w.fail(ctx, jobID, logbuf, "move into place: "+err.Error())
		return
	}

	// Auto-fill year from the dumped data if the admin did not set one.
	if sb.Year == 0 {
		if y, ok := deriveYear(job.Type, finalDir); ok {
			_ = store.UpdateScoreboardMeta(ctx, w.db, sb.ID, sb.Title, sb.Category, y, sb.Status, sb.ExternalURL)
		}
	}

	// Publish the scoreboard once its files are in place.
	if sb.Status == "draft" {
		_ = store.SetScoreboardStatus(ctx, w.db, sb.ID, "published")
	}

	if job.SourceID != 0 {
		_ = store.TouchSourceFetched(ctx, w.db, job.SourceID)
	}
	_ = store.FinishJob(ctx, w.db, jobID, "succeeded", sb.ID, logbuf.String())
}

func (w *Worker) fail(ctx context.Context, jobID int64, logbuf *strings.Builder, msg string) {
	logbuf.WriteString(msg + "\n")
	_ = store.FinishJob(ctx, w.db, jobID, "failed", 0, logbuf.String())
}

func (w *Worker) resolveDOMjudgeConfig(ctx context.Context, sourceID int64, fallbackURL string) (dump.DOMjudgeConfig, error) {
	if sourceID != 0 {
		src, err := store.GetSource(ctx, w.db, sourceID)
		if err != nil {
			return dump.DOMjudgeConfig{}, err
		}
		secret := ""
		if strings.TrimSpace(src.DJAPISecret) != "" {
			s, err := w.box.Decrypt(src.DJAPISecret)
			if err != nil {
				return dump.DOMjudgeConfig{}, err
			}
			secret = s
			// Lazy key migration: re-encrypt legacy (pre-v2) ciphertexts in
			// place so the store converges on the new KDF over time.
			if w.box.IsLegacy(src.DJAPISecret) {
				if re, rerr := w.box.Reencrypt(src.DJAPISecret); rerr == nil {
					_ = store.UpdateSourceSecret(ctx, w.db, src.ID, re)
				}
			}
		}
		return dump.DOMjudgeConfig{
			APIBase:   src.DJAPIBase,
			ContestID: src.DJContestID,
			APIUser:   src.DJAPIUser,
			APISecret: secret,
		}, nil
	}
	// Fallback: a one-off fetch carries the API base in source_url and the
	// contest id/user/secret via the scoreboard's external_url field — not used
	// in the normal flow, sources are the expected path.
	return dump.DOMjudgeConfig{APIBase: fallbackURL}, nil
}

// deriveYear attempts to read a year from the dumped archive.
func deriveYear(typ string, dir string) (int, bool) {
	switch typ {
	case "cms":
		data, err := os.ReadFile(filepath.Join(dir, "contests", "index.json"))
		if err != nil {
			return 0, false
		}
		var contests map[string]struct {
			Begin int64 `json:"begin"`
		}
		if err := json.Unmarshal(data, &contests); err != nil {
			return 0, false
		}
		for _, c := range contests {
			if c.Begin > 0 {
				return time.Unix(c.Begin, 0).Year(), true
			}
		}
	case "domjudge":
		data, err := os.ReadFile(filepath.Join(dir, "contest.json"))
		if err != nil {
			return 0, false
		}
		var c struct {
			StartTime string `json:"start_time"`
		}
		if err := json.Unmarshal(data, &c); err != nil {
			return 0, false
		}
		if t, err := time.Parse(time.RFC3339, c.StartTime); err == nil {
			return t.Year(), true
		}
	}
	return 0, false
}

// (log helpers inlined above)
