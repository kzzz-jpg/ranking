package scoreboard

import (
	"database/sql"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/gin-gonic/gin"

	"cmsrank/internal/store"
)

// Service serves CMS scoreboard static trees and exposes the on-disk layout
// helpers shared by the dump/upload/serve paths.
type Service struct {
	db      *sql.DB
	dataDir string
}

// New creates a scoreboard Service. dataDir is the filesystem root containing
// the per-scoreboard directories (StoragePath is relative to it).
func New(db *sql.DB, dataDir string) *Service {
	return &Service{db: db, dataDir: dataDir}
}

// Dir returns the absolute on-disk directory for a scoreboard storage path.
func (s *Service) Dir(storagePath string) string {
	return filepath.Join(s.dataDir, storagePath)
}

// SlugDir returns the absolute directory for a given slug, using the standard
// "scoreboards/<slug>" layout.
func (s *Service) SlugDir(slug string) string {
	return filepath.Join(s.dataDir, "scoreboards", slug)
}

// RegisterRaw mounts the CMS static-file handler at the given group. The route
// pattern must capture :slug and /*filepath.
func (s *Service) RegisterRaw(rg *gin.RouterGroup) {
	rg.GET("/:slug/*filepath", s.serveRaw)
}

func (s *Service) serveRaw(c *gin.Context) {
	slug := c.Param("slug")
	fp := c.Param("filepath")

	sb, err := store.GetScoreboardBySlug(c.Request.Context(), s.db, slug)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if sb.Type != "cms" {
		c.Status(http.StatusNotFound)
		return
	}

	root := s.Dir(sb.StoragePath)
	// Resolve the requested path, refusing anything that escapes the root.
	rel := strings.TrimPrefix(fp, "/")
	abs := filepath.Join(root, filepath.Clean("/"+rel))
	if !strings.HasPrefix(abs, root) {
		c.Status(http.StatusNotFound)
		return
	}

	serveFileSystemPath(c, abs)
}

// serveFileSystemPath responds with the file at abs. If abs is a directory, it
// serves <abs>/index.json (the directory-index rewrite that fixes the dump bug
// on servers without .htaccess support).
func serveFileSystemPath(c *gin.Context, abs string) {
	info, err := os.Stat(abs)
	if err != nil {
		c.Status(http.StatusNotFound)
		return
	}
	if info.IsDir() {
		// Directory index: prefer index.json (CMS data dirs), fall back to
		// index.html (the dump root entry point).
		for _, name := range []string{"index.json", "index.html"} {
			idx := filepath.Join(abs, name)
			if _, err := os.Stat(idx); err == nil {
				serveFile(c, idx)
				return
			}
		}
		c.Status(http.StatusNotFound)
		return
	}
	serveFile(c, abs)
}

func serveFile(c *gin.Context, path string) {
	// Ensure .json is served as application/json (some static servers default
	// to text/plain or octet-stream). http.ServeContent otherwise handles
	// types from extension.
	if strings.HasSuffix(path, ".json") {
		c.Header("Content-Type", "application/json; charset=utf-8")
	}
	http.ServeFile(c.Writer, c.Request, path)
}

// CleanupDir removes a scoreboard directory if it exists.
func (s *Service) CleanupDir(storagePath string) error {
	dir := s.Dir(storagePath)
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil
	}
	return os.RemoveAll(dir)
}