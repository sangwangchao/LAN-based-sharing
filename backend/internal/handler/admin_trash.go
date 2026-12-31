package handler

import (
	"net/http"
	"path"
)

func (s *Server) handleAdminTrashList(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListTrashItems(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminTrashRestore(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	restoredPath, err := s.Trash.Restore(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.DupCheck.Add(restoredPath)
	s.Quota.InvalidatePath(path.Dir(restoredPath))
	s.Audit.Record(r.Context(), currentIdentity(r), "trash_restore", restoredPath, "", 0, "success", map[string]int64{"trash_id": id})
	writeJSON(w, http.StatusOK, map[string]any{"restored_path": restoredPath})
}

func (s *Server) handleAdminTrashPurge(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	item, err := s.Trash.PurgeOne(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	s.Audit.Record(r.Context(), currentIdentity(r), "trash_purge", item.OriginalPath, "", item.SizeBytes, "success", map[string]int64{"trash_id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminTrashEmpty(w http.ResponseWriter, r *http.Request) {
	count, err := s.Trash.EmptyAll(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Audit.Record(r.Context(), currentIdentity(r), "trash_purge", "/", "", 0, "success", map[string]int{"emptied_count": count})
	writeJSON(w, http.StatusOK, map[string]any{"emptied_count": count})
}
