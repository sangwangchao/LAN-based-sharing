package handler

import (
	"errors"
	"fmt"
	"mime"
	"net/http"
	"os"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

func (s *Server) handleAppReleaseLatest(w http.ResponseWriter, r *http.Request) {
	rel, err := s.Store.GetLatestEnabledAppRelease(r.Context(), "android")
	if errors.Is(err, store.ErrNotFound) {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"available":       true,
		"id":              rel.ID,
		"version_code":    rel.VersionCode,
		"version_name":    rel.VersionName,
		"release_notes":   rel.ReleaseNotes,
		"apk_file_name":   rel.APKFileName,
		"file_size_bytes": rel.FileSizeBytes,
		"sha256":          rel.SHA256,
		"force_update":    rel.ForceUpdate,
		"download_url":    fmt.Sprintf("/api/ext/app/android/download/%d", rel.ID),
		"created_at":      rel.CreatedAt,
	})
}

func (s *Server) handleAppReleaseDownload(w http.ResponseWriter, r *http.Request) {
	id, err := parsePathID(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "无效的版本 ID")
		return
	}
	rel, err := s.Store.GetAppRelease(r.Context(), id)
	if err != nil {
		writeError(w, http.StatusNotFound, "安装包版本不存在")
		return
	}
	full := s.AppRelease.ResolveAPKPath(rel)
	f, err := os.Open(full)
	if err != nil {
		writeError(w, http.StatusNotFound, "APK 文件丢失")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取安装包失败")
		return
	}

	w.Header().Set("Content-Type", "application/vnd.android.package-archive")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": rel.APKFileName}))
	w.Header().Set("X-APK-SHA256", rel.SHA256)
	http.ServeContent(w, r, rel.APKFileName, info.ModTime(), f)
}
