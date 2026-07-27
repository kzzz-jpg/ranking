package handler

import (
	"testing"

	"cmsrank/internal/store"
)

func TestToDTO_PopulatesAllFields(t *testing.T) {
	sb := &store.Scoreboard{
		ID:          5,
		Slug:        "icpc-2024",
		Title:       "ICPC 2024",
		Category:    "Regional",
		Year:        2024,
		Type:        "domjudge",
		ExternalURL: "https://example.org/live",
		Status:      "published",
	}
	dto := toDTO(sb)
	if dto.ID != 5 || dto.Slug != "icpc-2024" || dto.Title != "ICPC 2024" ||
		dto.Category != "Regional" || dto.Year != 2024 || dto.Type != "domjudge" ||
		dto.ExternalURL != "https://example.org/live" || dto.Status != "published" {
		t.Errorf("toDTO mapping wrong: %+v", dto)
	}
}

func TestToDTO_EmptyExternalURL(t *testing.T) {
	dto := toDTO(&store.Scoreboard{Slug: "x", Title: "x", Type: "cms", Status: "published"})
	if dto.ExternalURL != "" {
		t.Errorf("ExternalURL = %q, want empty", dto.ExternalURL)
	}
}
