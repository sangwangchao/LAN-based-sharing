package handler

import (
	"net/http"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

func (s *Server) handleAdminPolicyList(w http.ResponseWriter, r *http.Request) {
	policies, err := s.Store.ListDirPolicies(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"policies": policies})
}

func (s *Server) handleAdminPolicySave(w http.ResponseWriter, r *http.Request) {
	var pol store.DirPolicy
	if err := decodeJSON(r, &pol); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	pol.PathPrefix = acl.NormalizePath(pol.PathPrefix)
	if pol.ExtMode == "" {
		pol.ExtMode = "none"
	}
	id, err := s.Store.UpsertDirPolicy(r.Context(), pol)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Quota.InvalidateAll()
	s.Audit.Record(r.Context(), currentIdentity(r), "policy_update", pol.PathPrefix, "", 0, "success", pol)
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (s *Server) handleAdminPolicyDelete(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	if err := s.Store.DeleteDirPolicy(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Quota.InvalidateAll()
	s.Audit.Record(r.Context(), currentIdentity(r), "policy_update", "", "", 0, "success", map[string]int64{"deleted_id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
