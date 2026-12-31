package handler

import "net/http"

func (s *Server) handleGlobalDuplicateCheck(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	cfg, _ := s.Settings.Get(r.Context())
	if !cfg.GlobalDupFilenameCheckEnabled {
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":                false,
			"has_duplicate":          false,
			"visible_paths":          []string{},
			"restricted_match_count": 0,
		})
		return
	}

	var req struct {
		Filename    string `json:"filename"`
		ExcludePath string `json:"exclude_path"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}

	res, err := s.DupCheck.Check(r.Context(), id, req.Filename, req.ExcludePath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"enabled":                true,
		"has_duplicate":          res.HasDuplicate,
		"visible_paths":          res.VisiblePaths,
		"restricted_match_count": res.RestrictedMatchCount,
	})
}
