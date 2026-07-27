package handler

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"cmsrank/internal/auth"
	"cmsrank/internal/store"
)

type loginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func (s *Server) adminLogin(c *gin.Context) {
	var req loginReq
	if !bindJSON(c, &req) {
		return
	}
	if err := s.auth.Login(c, strings.TrimSpace(req.Username), req.Password); err != nil {
		jsonErr(c, http.StatusUnauthorized, "invalid credentials")
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) adminLogout(c *gin.Context) {
	s.auth.Logout(c)
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) adminMe(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"id": auth.AdminID(c), "ok": true})
}

// ---- scoreboards (admin) ----

func (s *Server) adminListScoreboards(c *gin.Context) {
	f := store.ScoreboardFilter{
		Category: c.Query("category"),
		Type:     c.Query("type"),
	}
	if y := c.Query("year"); y != "" {
		f.Year = atoiSafe(y)
	}
	if st := c.Query("status"); st != "" {
		f.Status = st
	}
	list, err := store.ListScoreboards(c.Request.Context(), s.db, f)
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]scoreboardDTO, 0, len(list))
	for _, sb := range list {
		out = append(out, toDTO(sb))
	}
	jsonOK(c, gin.H{"items": out})
}

type updateScoreboardReq struct {
	Title       *string `json:"title"`
	Category    *string `json:"category"`
	Year        *int    `json:"year"`
	Status      *string `json:"status"`
	ExternalURL *string `json:"external_url"`
}

func (s *Server) adminUpdateScoreboard(c *gin.Context) {
	id := pathInt64(c, "id")
	sb, err := store.GetScoreboard(c.Request.Context(), s.db, id)
	if err != nil {
		jsonErr(c, http.StatusNotFound, "not found")
		return
	}
	var req updateScoreboardReq
	if !bindJSON(c, &req) {
		return
	}
	title, category, year, status, ext := sb.Title, sb.Category, sb.Year, sb.Status, sb.ExternalURL
	if req.Title != nil {
		title = strings.TrimSpace(*req.Title)
		if title == "" {
			jsonErr(c, http.StatusBadRequest, "title required")
			return
		}
	}
	if req.Category != nil {
		category = strings.TrimSpace(*req.Category)
	}
	if req.Year != nil {
		year = *req.Year
	}
	if req.Status != nil {
		switch *req.Status {
		case "draft", "published":
			status = *req.Status
		default:
			jsonErr(c, http.StatusBadRequest, "invalid status")
			return
		}
	}
	if req.ExternalURL != nil {
		ext = strings.TrimSpace(*req.ExternalURL)
	}
	if err := store.UpdateScoreboardMeta(c.Request.Context(), s.db, id, title, category, year, status, ext); err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(c, gin.H{"ok": true})
}

func (s *Server) adminDeleteScoreboard(c *gin.Context) {
	id := pathInt64(c, "id")
	sb, err := store.GetScoreboard(c.Request.Context(), s.db, id)
	if err != nil {
		jsonErr(c, http.StatusNotFound, "not found")
		return
	}
	if err := s.sb.CleanupDir(sb.StoragePath); err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	if err := store.DeleteScoreboard(c.Request.Context(), s.db, id); err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(c, gin.H{"ok": true})
}

// ---- sources (admin) ----

type sourceDTO struct {
	ID              int64  `json:"id"`
	Type            string `json:"type"`
	URL             string `json:"url,omitempty"`
	DJAPIBase       string `json:"dj_api_base,omitempty"`
	DJContestID     string `json:"dj_contest_id,omitempty"`
	DJAPIUser       string `json:"dj_api_user,omitempty"`
	HasAPISecret    bool   `json:"has_api_secret"`
	DefaultTitle    string `json:"default_title,omitempty"`
	DefaultCategory string `json:"default_category,omitempty"`
	LastFetchedAt   string `json:"last_fetched_at,omitempty"`
}

func toSourceDTO(src *store.Source) sourceDTO {
	dto := sourceDTO{
		ID: src.ID, Type: src.Type, URL: src.URL,
		DJAPIBase: src.DJAPIBase, DJContestID: src.DJContestID, DJAPIUser: src.DJAPIUser,
		HasAPISecret: src.DJAPISecret != "",
		DefaultTitle: src.DefaultTitle, DefaultCategory: src.DefaultCategory,
	}
	if src.HasLastFetched() {
		dto.LastFetchedAt = src.LastFetchedAt.UTC().Format("2006-01-02T15:04:05Z")
	}
	return dto
}

func (s *Server) adminListSources(c *gin.Context) {
	list, err := store.ListSources(c.Request.Context(), s.db)
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]sourceDTO, 0, len(list))
	for _, src := range list {
		out = append(out, toSourceDTO(src))
	}
	jsonOK(c, gin.H{"items": out})
}

type sourceReq struct {
	Type            string `json:"type"`
	URL             string `json:"url"`
	DJAPIBase       string `json:"dj_api_base"`
	DJContestID     string `json:"dj_contest_id"`
	DJAPIUser       string `json:"dj_api_user"`
	DJAPISecret     string `json:"dj_api_secret"`
	DefaultTitle    string `json:"default_title"`
	DefaultCategory string `json:"default_category"`
}

func (req *sourceReq) validate() error {
	switch req.Type {
	case "cms":
		if strings.TrimSpace(req.URL) == "" {
			return errors.New("url required for cms source")
		}
	case "domjudge":
		if strings.TrimSpace(req.DJAPIBase) == "" || strings.TrimSpace(req.DJContestID) == "" {
			return errors.New("dj_api_base and dj_contest_id required for domjudge source")
		}
	default:
		return errors.New("type must be cms or domjudge")
	}
	return nil
}

func (s *Server) adminCreateSource(c *gin.Context) {
	var req sourceReq
	if !bindJSON(c, &req) {
		return
	}
	if err := req.validate(); err != nil {
		jsonErr(c, http.StatusBadRequest, err.Error())
		return
	}
	in, err := s.toSourceInput(c, &req, "")
	if err != nil {
		jsonErr(c, http.StatusBadRequest, err.Error())
		return
	}
	id, err := store.InsertSource(c.Request.Context(), s.db, in)
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(c, gin.H{"id": id})
}

func (s *Server) adminUpdateSource(c *gin.Context) {
	id := pathInt64(c, "id")
	existing, err := store.GetSource(c.Request.Context(), s.db, id)
	if err != nil {
		jsonErr(c, http.StatusNotFound, "not found")
		return
	}
	var req sourceReq
	if !bindJSON(c, &req) {
		return
	}
	if err := req.validate(); err != nil {
		jsonErr(c, http.StatusBadRequest, err.Error())
		return
	}
	// Keep the existing secret when the caller omits it.
	prevSecret := existing.DJAPISecret
	in, err := s.toSourceInput(c, &req, prevSecret)
	if err != nil {
		jsonErr(c, http.StatusBadRequest, err.Error())
		return
	}
	if err := store.UpdateSource(c.Request.Context(), s.db, id, in); err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(c, gin.H{"ok": true})
}

func (s *Server) adminDeleteSource(c *gin.Context) {
	id := pathInt64(c, "id")
	if err := store.DeleteSource(c.Request.Context(), s.db, id); err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	jsonOK(c, gin.H{"ok": true})
}

// toSourceInput builds a store.SourceInput, encrypting a newly supplied secret.
// If secret is empty and prevSecret is set, the previous ciphertext is reused.
func (s *Server) toSourceInput(c *gin.Context, req *sourceReq, prevSecret string) (store.SourceInput, error) {
	secret := strings.TrimSpace(req.DJAPISecret)
	var enc string
	switch {
	case secret != "":
		e, err := s.box.Encrypt(secret)
		if err != nil {
			return store.SourceInput{}, err
		}
		enc = e
	case prevSecret != "":
		enc = prevSecret
	}
	return store.SourceInput{
		Type:            req.Type,
		URL:             strings.TrimSpace(req.URL),
		DJAPIBase:       strings.TrimSpace(req.DJAPIBase),
		DJContestID:     strings.TrimSpace(req.DJContestID),
		DJAPIUser:       strings.TrimSpace(req.DJAPIUser),
		DJAPISecret:     enc,
		DefaultTitle:    strings.TrimSpace(req.DefaultTitle),
		DefaultCategory: strings.TrimSpace(req.DefaultCategory),
	}, nil
}

// ---- jobs (admin) ----

func (s *Server) adminListJobs(c *gin.Context) {
	list, err := store.ListRecentJobs(c.Request.Context(), s.db, 50)
	if err != nil {
		jsonErr(c, http.StatusInternalServerError, err.Error())
		return
	}
	out := make([]gin.H, 0, len(list))
	for _, j := range list {
		out = append(out, gin.H{
			"id":           j.ID,
			"source_id":    j.SourceID,
			"type":         j.Type,
			"source_url":   j.SourceURL,
			"scoreboard_id": j.ScoreboardID,
			"status":       j.Status,
			"created_at":   j.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
			"finished_at":  nullableTime(j.FinishedAt),
		})
	}
	jsonOK(c, gin.H{"items": out})
}

func (s *Server) adminGetJob(c *gin.Context) {
	j, err := store.GetJob(c.Request.Context(), s.db, pathInt64(c, "id"))
	if err != nil {
		jsonErr(c, http.StatusNotFound, "not found")
		return
	}
	jsonOK(c, gin.H{
		"id":           j.ID,
		"source_id":    j.SourceID,
		"type":         j.Type,
		"source_url":   j.SourceURL,
		"scoreboard_id": j.ScoreboardID,
		"status":       j.Status,
		"log":          j.Log,
		"created_at":   j.CreatedAt.UTC().Format("2006-01-02T15:04:05Z"),
		"finished_at":  nullableTime(j.FinishedAt),
	})
}