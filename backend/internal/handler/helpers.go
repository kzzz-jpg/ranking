package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/gin-gonic/gin"
)

// jsonOK writes a 200 JSON response.
func jsonOK(c *gin.Context, v any) {
	c.JSON(http.StatusOK, v)
}

// jsonErr writes an error JSON with the given status.
func jsonErr(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": msg})
}

// bindJSON binds the request body and writes a 400 on failure.
func bindJSON(c *gin.Context, v any) bool {
	if err := c.ShouldBindJSON(v); err != nil {
		jsonErr(c, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

// slugify produces a URL-safe slug from arbitrary text.
func slugify(in string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(in)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		case r == ' ' || r == '-' || r == '_':
			b.WriteRune('-')
		}
	}
	s := strings.Trim(b.String(), "-")
	// Collapse runs of consecutive dashes (three or more separators leave a
	// double dash after a single ReplaceAll pass); loop until stable.
	for strings.Contains(s, "--") {
		s = strings.ReplaceAll(s, "--", "-")
	}
	return s
}

// pathInt64 parses a path parameter as int64, returning 0 on failure.
func pathInt64(c *gin.Context, name string) int64 {
	n, _ := strconv.ParseInt(c.Param(name), 10, 64)
	return n
}

// nullableTime formats a time as RFC3339, or "" if zero.
func nullableTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}