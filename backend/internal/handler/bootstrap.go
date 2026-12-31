package handler

import (
	"fmt"
	"net/http"
)

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	cfg, _ := s.Settings.Get(r.Context())

	var latestAndroid any
	if rel, err := s.Store.GetLatestEnabledAppRelease(r.Context(), "android"); err == nil && rel != nil {
		latestAndroid = map[string]any{
			"id":           rel.ID,
			"version_code": rel.VersionCode,
			"version_name": rel.VersionName,
			"force_update": rel.ForceUpdate,
			"download_url": fmt.Sprintf("/api/ext/app/android/download/%d", rel.ID),
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"identity":               id,
		"settings":               cfg,
		"latest_android_release": latestAndroid,
	})
}
