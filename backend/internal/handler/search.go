package handler

import (
	"net/http"
	"strconv"
)

func (s *Server) handleFileSearch(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	keyword := r.URL.Query().Get("q")
	tagID, _ := strconv.ParseInt(r.URL.Query().Get("tag_id"), 10, 64)

	items, err := s.Metadata.Search(r.Context(), id, keyword, tagID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}
