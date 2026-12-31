package handler

import (
	"net/http"
	"strings"
)

func (s *Server) handleTagsList(w http.ResponseWriter, r *http.Request) {
	tags, err := s.Store.ListTags(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags})
}

func (s *Server) handleTagCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name  string `json:"name"`
		Color string `json:"color"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "标签名不能为空")
		return
	}
	tag, err := s.Store.CreateTag(r.Context(), req.Name, req.Color)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, tag)
}

func (s *Server) handleFileMetadataSave(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	var req struct {
		Path   string  `json:"path"`
		Note   string  `json:"note"`
		TagIDs []int64 `json:"tag_ids"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	_, norm, ok := s.repoFullPath(req.Path)
	if !ok {
		writeError(w, http.StatusForbidden, "路径非法")
		return
	}
	perms, err := s.ACL.Evaluate(r.Context(), id, norm)
	if err != nil || (id.Role != "admin" && !perms.CanUpload && !perms.CanCreate && !perms.CanRename) {
		writeError(w, http.StatusForbidden, "无权编辑该文件的备注与标签")
		return
	}

	actor := id.Username
	if actor == "" {
		actor = id.Role
	}
	if err := s.Store.UpsertFileMetadata(r.Context(), norm, req.Note, req.TagIDs, actor); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.Audit.Record(r.Context(), id, "meta_update", norm, "", 0, "success", map[string]any{"tag_ids": req.TagIDs})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
