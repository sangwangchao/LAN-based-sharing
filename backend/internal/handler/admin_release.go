package handler

import (
	"net/http"
	"strconv"
)

func (s *Server) handleAdminAppReleaseList(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListAppReleases(r.Context(), "android")
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"releases": list})
}

func (s *Server) handleAdminAppReleasePublish(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(256 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "解析安装包上传表单失败")
		return
	}
	versionCode, err := strconv.Atoi(r.FormValue("version_code"))
	if err != nil || versionCode <= 0 {
		writeError(w, http.StatusBadRequest, "version_code 必须为正整数")
		return
	}
	versionName := r.FormValue("version_name")
	releaseNotes := r.FormValue("release_notes")
	forceUpdate := r.FormValue("force_update") == "true" || r.FormValue("force_update") == "1"
	enabled := r.FormValue("enabled") != "false" && r.FormValue("enabled") != "0"

	file, header, err := r.FormFile("apk")
	if err != nil {
		writeError(w, http.StatusBadRequest, "请上传 apk 文件")
		return
	}
	defer file.Close()

	id := currentIdentity(r)
	rel, err := s.AppRelease.Publish(r.Context(), versionCode, versionName, releaseNotes, header.Filename, id.Username, forceUpdate, enabled, file)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.Audit.Record(r.Context(), id, "app_release_publish", rel.APKFileName, "", rel.FileSizeBytes, "success", map[string]any{
		"version_code": rel.VersionCode,
		"version_name": rel.VersionName,
		"sha256":       rel.SHA256,
		"force_update": rel.ForceUpdate,
	})
	writeJSON(w, http.StatusOK, rel)
}

func (s *Server) handleAdminAppReleaseUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	existing, err := s.Store.GetAppRelease(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "版本不存在")
		return
	}
	var req struct {
		ReleaseNotes string `json:"release_notes"`
		ForceUpdate  bool   `json:"force_update"`
		Enabled      bool   `json:"enabled"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}
	existing.ReleaseNotes = req.ReleaseNotes
	existing.ForceUpdate = req.ForceUpdate
	existing.Enabled = req.Enabled
	if err := s.Store.UpdateAppRelease(r.Context(), *existing); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, existing)
}

func (s *Server) handleAdminAppReleaseDelete(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效 ID")
		return
	}
	if err := s.AppRelease.Delete(r.Context(), id); err != nil {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	s.Audit.Record(r.Context(), currentIdentity(r), "app_release_delete", "", "", 0, "success", map[string]int64{"release_id": id})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
