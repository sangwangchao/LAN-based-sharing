package handler

import (
	"net/http"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

func (s *Server) handleAdminACLList(w http.ResponseWriter, r *http.Request) {
	rules, err := s.Store.ListACLRules(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"rules": rules})
}

func (s *Server) handleAdminACLSave(w http.ResponseWriter, r *http.Request) {
	var rule store.ACLRule
	if err := decodeJSON(r, &rule); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	if rule.SubjectType == "" {
		rule.SubjectType = "guest"
	}
	if rule.SubjectID == "" {
		rule.SubjectID = "*"
	}
	rule.PathPrefix = acl.NormalizePath(rule.PathPrefix)
	if acl.IsProtectedSystemPath(rule.PathPrefix) {
		writeError(w, http.StatusBadRequest, "禁止为系统回收站配置 ACL")
		return
	}

	id, err := s.Store.UpsertACLRule(r.Context(), rule)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Audit.Record(r.Context(), currentIdentity(r), "acl_update", rule.PathPrefix, "", 0, "success", rule)
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (s *Server) handleAdminACLDelete(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	if err := s.Store.DeleteACLRule(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Audit.Record(r.Context(), currentIdentity(r), "acl_update", "", "", 0, "success", map[string]int64{"deleted_id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminACLSimulate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path     string `json:"path"`
		ClientIP string `json:"client_ip"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	sim := acl.Identity{Role: "guest", ClientIP: req.ClientIP}
	if req.ClientIP != "" && s.Whitelist != nil {
		if m := s.Whitelist.Match(req.ClientIP); m.Matched {
			sim.Role = "ip_whitelist"
			sim.AllowPermanentDelete = m.AllowPermanentDelete
		}
	}
	perms, err := s.ACL.Evaluate(r.Context(), sim, req.Path)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"effective_role":         sim.Role,
		"allow_permanent_delete": sim.AllowPermanentDelete,
		"permissions":            perms,
	})
}
