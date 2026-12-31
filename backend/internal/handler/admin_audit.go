package handler

import (
	"net/http"
	"strconv"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

func parseAuditFilter(r *http.Request) store.AuditFilter {
	q := r.URL.Query()
	limit, _ := strconv.Atoi(q.Get("limit"))
	offset, _ := strconv.Atoi(q.Get("offset"))
	return store.AuditFilter{
		Action:     q.Get("action"),
		ClientIP:   q.Get("ip"),
		ClientType: q.Get("client_type"),
		ActorName:  q.Get("actor"),
		PathQuery:  q.Get("path"),
		Limit:      limit,
		Offset:     offset,
	}
}

func (s *Server) handleAdminAuditLogList(w http.ResponseWriter, r *http.Request) {
	logs, err := s.Audit.Query(r.Context(), parseAuditFilter(r))
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"logs": logs})
}

func (s *Server) handleAdminAuditLogExportCSV(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="audit-logs.csv"`)
	if err := s.Audit.ExportCSV(r.Context(), parseAuditFilter(r), w); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
	}
}
