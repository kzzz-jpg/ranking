package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"cmsrank/internal/store"
)

type fetchReq struct {
	Title       string `json:"title"`
	Category    string `json:"category"`
	Year        int    `json:"year"`
	Slug        string `json:"slug"`
	RefreshID   int64  `json:"scoreboard_id"` // refresh an existing scoreboard
}

// POST /api/admin/sources/:id/fetch
func (s *Server) adminFetchSource(c *gin.Context) {
	srcID := pathInt64(c, "id")
	src, err := store.GetSource(c.Request.Context(), s.db, srcID)
	if err != nil {
		jsonErr(c, http.StatusNotFound, "source not found")
		return
	}
	var req fetchReq
	// Body is optional; ignore bind errors when empty.
	_ = c.ShouldBindJSON(&req)

	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = strings.TrimSpace(src.DefaultTitle)
	}
	category := strings.TrimSpace(req.Category)
	if category == "" {
		category = strings.TrimSpace(src.DefaultCategory)
	}
	if title == "" {
		jsonErr(c, http.StatusBadRequest, "title required (provide one or set a default on the source)")
		return
	}

	// Resolve the target scoreboard: refresh existing, or create a new draft.
	var sbID int64
	if req.RefreshID != 0 {
		sb, err := store.GetScoreboard(c.Request.Context(), s.db, req.RefreshID)
		if err != nil {
			jsonErr(c, http.StatusNotFound, "scoreboard not found")
			return
		}
		if sb.Type != src.Type {
			jsonErr(c, http.StatusBadRequest, "source type does not match scoreboard type")
			return
		}
		sbID = sb.ID
	} else {
		slug := strings.TrimSpace(req.Slug)
		if slug == "" {
			slug = slugify(title)
		}
		if slug == "" {
			jsonErr(c, http.StatusBadRequest, "could not derive slug")
			return
		}
		slug, err = s.uniqueSlug(c, slug, 0)
		if err != nil {
			jsonErr(c, http.StatusInternalServerError, err.Error())
			return
		}
		sourceURL := src.URL
		if src.Type == "domjudge" {
			sourceURL = src.DJAPIBase
		}
		sbID, err = store.InsertScoreboard(c.Request.Context(), s.db, store.ScoreboardInput{
			Slug:        slug,
			Title:       title,
			Category:    category,
			Year:        req.Year,
			Type:        src.Type,
			SourceURL:   sourceURL,
			StoragePath: "scoreboards/" + slug,
			Status:      "draft",
		})
		if err != nil {
			jsonErr(c, http.StatusInternalServerError, err.Error())
			return
		}
	}

	sourceURL := src.URL
	if src.Type == "domjudge" {
		sourceURL = src.DJAPIBase
	}
	jobID, err := store.CreateJob(c.Request.Context(), s.db, srcID, src.Type, sourceURL)
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	// Link the job to its scoreboard so the worker can find it.
	_, _ = s.db.ExecContext(c.Request.Context(),
		`UPDATE fetch_jobs SET scoreboard_id=$1 WHERE id=$2`, sbID, jobID)

	go s.worker.Run(jobID)

	c.JSON(http.StatusAccepted, gin.H{"job_id": jobID, "scoreboard_id": sbID})
}

// uniqueSlug appends -2, -3, ... until the slug is free.
func (s *Server) uniqueSlug(c *gin.Context, slug string, ignoreID int64) (string, error) {
	base := slug
	for i := 1; ; i++ {
		taken, err := store.SlugExists(c.Request.Context(), s.db, slug, ignoreID)
		if err != nil {
			return "", err
		}
		if !taken {
			return slug, nil
		}
		if i > 999 {
			return "", errors.New("could not find free slug")
		}
		slug = base + "-" + strconv.Itoa(i+1)
	}
}