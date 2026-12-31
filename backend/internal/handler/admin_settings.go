package handler

import (
	"net/http"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

func (s *Server) handleAdminSettingsGet(w http.ResponseWriter, r *http.Request) {
	cfg, err := s.Settings.Get(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": cfg})
}

func (s *Server) handleAdminSettingsSave(w http.ResponseWriter, r *http.Request) {
	var cfg store.SystemSettings
	if err := decodeJSON(r, &cfg); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	if err := s.Settings.Save(r.Context(), cfg); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Audit.Record(r.Context(), currentIdentity(r), "settings_update", "", "", 0, "success", cfg)
	writeJSON(w, http.StatusOK, map[string]any{"settings": cfg})
}

func (s *Server) handleAdminCleanupMeta(w http.ResponseWriter, r *http.Request) {
	removed, err := s.Metadata.CleanupOrphans(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed_count": removed})
}

func (s *Server) handleAdminRecalcQuota(w http.ResponseWriter, r *http.Request) {
	s.Quota.InvalidateAll()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminRebuildDupIndex(w http.ResponseWriter, r *http.Request) {
	count, err := s.DupCheck.Rebuild()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"indexed_files": count})
}
