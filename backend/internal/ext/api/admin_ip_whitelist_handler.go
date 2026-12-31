package api

import (
	"net/http"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/db"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/ipwhitelist"
)

func (s *Server) handleAdminIPWhitelistList(w http.ResponseWriter, r *http.Request) {
	items, err := s.Store.ListIPWhitelist(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (s *Server) handleAdminIPWhitelistCreate(w http.ResponseWriter, r *http.Request) {
	var item db.IPWhitelistItem
	if err := decodeJSON(r, &item); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	norm, _, err := ipwhitelist.ValidateCIDROrIP(item.CIDROrIP)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item.CIDROrIP = norm

	id, err := s.Store.CreateIPWhitelist(r.Context(), item)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.Whitelist.Reload(r.Context())
	s.Audit.Record(r.Context(), currentIdentity(r), "ip_whitelist_update", item.CIDROrIP, "", 0, "success", item)
	writeJSON(w, http.StatusOK, map[string]any{"id": id})
}

func (s *Server) handleAdminIPWhitelistUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	var item db.IPWhitelistItem
	if err := decodeJSON(r, &item); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	norm, _, err := ipwhitelist.ValidateCIDROrIP(item.CIDROrIP)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	item.ID = id
	item.CIDROrIP = norm

	if err := s.Store.UpdateIPWhitelist(r.Context(), item); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.Whitelist.Reload(r.Context())
	s.Audit.Record(r.Context(), currentIdentity(r), "ip_whitelist_update", item.CIDROrIP, "", 0, "success", item)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAdminIPWhitelistDelete(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	if err := s.Store.DeleteIPWhitelist(r.Context(), id); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_ = s.Whitelist.Reload(r.Context())
	s.Audit.Record(r.Context(), currentIdentity(r), "ip_whitelist_update", "", "", 0, "success", map[string]int64{"deleted_id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
