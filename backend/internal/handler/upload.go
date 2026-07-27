package handler

import (
	"archive/zip"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"cmsrank/internal/scoreboard"
	"cmsrank/internal/store"
)

// POST /api/admin/scoreboards/upload  (multipart: file, title, category, year, slug)
func (s *Server) adminUploadZip(c *gin.Context) {
	title := strings.TrimSpace(c.PostForm("title"))
	if title == "" {
		jsonErr(c, http.StatusBadRequest, "title required")
		return
	}
	category := strings.TrimSpace(c.PostForm("category"))
	year := atoiSafe(c.PostForm("year"))
	slug := strings.TrimSpace(c.PostForm("slug"))
	if slug == "" {
		slug = slugify(title)
	}
	if slug == "" {
		jsonErr(c, http.StatusBadRequest, "could not derive slug")
		return
	}
	slug, err := s.uniqueSlug(c, slug, 0)
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}

	// Bound the upload size to protect against disk exhaustion.
	maxBytes := s.cfg.UploadMaxBytes
	if maxBytes <= 0 {
		maxBytes = 512 * 1024 * 1024
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBytes)

	file, _, err := c.Request.FormFile("file")
	if err != nil {
		jsonErr(c, http.StatusBadRequest, "file required or too large")
		return
	}
	defer file.Close()

	// Stream the upload to a temp file, then extract.
	tmp, err := os.CreateTemp("", "cmsrank-upload-*.zip")
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := io.Copy(tmp, io.LimitReader(file, maxBytes+1)); err != nil {
		tmp.Close()
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	tmp.Close()

	extractDir, err := os.MkdirTemp("", "cmsrank-extract-*")
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	defer os.RemoveAll(extractDir)

	if err := extractZip(tmpPath, extractDir); err != nil {
		jsonErr(c, http.StatusBadRequest, "invalid zip: "+err.Error())
		return
	}

	root, err := findDumpRoot(extractDir)
	if err != nil {
		jsonErr(c, http.StatusBadRequest, err.Error())
		return
	}

	// Patch Config.js if present.
	if _, err := scoreboard.PatchConfigJSFile(filepath.Join(root, "Config.js")); err != nil {
		// non-fatal
	}

	// Move into final place.
	finalDir := s.sb.SlugDir(slug)
	if err := os.RemoveAll(finalDir); err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	if err := os.Rename(root, finalDir); err != nil {
		// Rename across devices can fail; fall back to a copy.
		if err2 := copyDir(root, finalDir); err2 != nil {
			jsonErr(c, http.StatusInternalServerError, "move dump: "+err2.Error())
			return
		}
	}

	id, err := store.InsertScoreboard(c.Request.Context(), s.db, store.ScoreboardInput{
		Slug:        slug,
		Title:       title,
		Category:    category,
		Year:        year,
		Type:        "cms",
		StoragePath: "scoreboards/" + slug,
		Status:      "published",
	})
	if err != nil {
		_ = os.RemoveAll(finalDir)
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	c.JSON(http.StatusCreated, gin.H{"id": id, "slug": slug})
}

func extractZip(zipPath, dest string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	const (
		maxTotalBytes int64 = 2 << 30 // 2 GiB total extracted content
		maxFileBytes  int64 = 1 << 30 // 1 GiB per entry
		maxEntries          = 20000
	)
	var total int64
	entries := 0
	for _, f := range r.File {
		entries++
		if entries > maxEntries {
			return errors.New("zip contains too many entries")
		}
		out := filepath.Join(dest, filepath.FromSlash(f.Name))
		// Guard against zip slip.
		if !strings.HasPrefix(filepath.Clean(out), filepath.Clean(dest)+string(os.PathSeparator)) &&
			filepath.Clean(out) != filepath.Clean(dest) {
			return errors.New("zip contains invalid path: " + f.Name)
		}
		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(out, 0o755); err != nil {
				return err
			}
			continue
		}
		// Reject oversized entries up front using the declared uncompressed
		// size; the LimitReader below is a backstop against a lying header.
		if int64(f.UncompressedSize64) > maxFileBytes {
			return errors.New("zip entry exceeds size limit: " + f.Name)
		}
		if total+int64(f.UncompressedSize64) > maxTotalBytes {
			return errors.New("zip extracted content exceeds size limit")
		}
		if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		w, err := os.Create(out)
		if err != nil {
			rc.Close()
			return err
		}
		// Cap per-entry and cumulative extracted size to defeat zip bombs.
		n, err := io.Copy(w, io.LimitReader(rc, maxFileBytes))
		rc.Close()
		w.Close()
		if err != nil {
			return err
		}
		total += n
		if total > maxTotalBytes {
			return errors.New("zip extracted content exceeds size limit")
		}
	}
	return nil
}

// findDumpRoot locates the directory holding index.html. The zip may either
// contain the dump directly or wrap it in a single top-level folder.
func findDumpRoot(extractDir string) (string, error) {
	if hasIndexHTML(extractDir) {
		return extractDir, nil
	}
	entries, err := os.ReadDir(extractDir)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		if e.IsDir() && hasIndexHTML(filepath.Join(extractDir, e.Name())) {
			return filepath.Join(extractDir, e.Name()), nil
		}
	}
	return "", errors.New("no index.html found in zip (expected a CMS Ranking dump)")
}

func hasIndexHTML(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, "index.html"))
	return err == nil
}

func copyDir(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		defer out.Close()
		_, err = io.Copy(out, in)
		return err
	})
}
