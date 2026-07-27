package handler

import (
	"encoding/json"
	"os"
	"path/filepath"

	"cmsrank/internal/store"
)

// loadDOMjudgeBundle reads the stored DOMjudge snapshot JSON files and returns
// them as one aggregated object for the frontend standings renderer.
func (s *Server) loadDOMjudgeBundle(sb *store.Scoreboard) (any, error) {
	dir := s.sb.Dir(sb.StoragePath)
	bundle := map[string]json.RawMessage{}

	files := []string{
		"contest.json",
		"problems.json",
		"teams.json",
		"groups.json",
		"organizations.json",
		"scoreboard.json",
	}
	for _, name := range files {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		bundle[name[:len(name)-len(".json")]] = json.RawMessage(data)
	}
	return bundle, nil
}