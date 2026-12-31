package handler

import "net/http"

func (s *Server) handleQuotaQuery(w http.ResponseWriter, r *http.Request) {
	targetPath := r.URL.Query().Get("path")
	st, err := s.Quota.GetStatus(r.Context(), targetPath)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}
