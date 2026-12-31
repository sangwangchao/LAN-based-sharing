package api

import (
	"net/http"
	"os"
	"path"
	"path/filepath"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/dupcheck"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/uploadpolicy"
)

type uploadPreflightFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
}

type uploadPreflightResult struct {
	Name             string                `json:"name"`
	Rejected         bool                  `json:"rejected"`
	RejectReason     string                `json:"reject_reason,omitempty"`
	SameDirConflict  bool                  `json:"same_dir_conflict"`
	GlobalDuplicates *dupcheck.CheckResult `json:"global_duplicates,omitempty"`
}

func (s *Server) handleUploadPreflight(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	var req struct {
		DirPath string                `json:"dir_path"`
		Files   []uploadPreflightFile `json:"files"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "参数错误")
		return
	}

	dirFull, dirNorm, ok := s.repoFullPath(req.DirPath)
	if !ok {
		writeError(w, http.StatusForbidden, "目标目录非法")
		return
	}

	perms, err := s.ACL.Evaluate(r.Context(), id, dirNorm)
	if err != nil || !perms.CanUpload {
		writeJSON(w, http.StatusOK, map[string]any{
			"allowed": false,
			"reason":  "当前目录无上传权限",
		})
		return
	}

	pol, _ := s.UploadPolicy.EffectivePolicy(r.Context(), dirNorm)
	cfg, _ := s.Settings.Get(r.Context())

	var totalIncoming int64
	results := make([]uploadPreflightResult, 0, len(req.Files))
	for _, f := range req.Files {
		res := uploadPreflightResult{Name: f.Name}
		if err := uploadpolicy.ValidateFile(pol, f.Name, f.Size); err != nil {
			res.Rejected = true
			res.RejectReason = err.Error()
			results = append(results, res)
			continue
		}
		totalIncoming += f.Size

		targetFull := filepath.Join(dirFull, filepath.Base(f.Name))
		if _, err := os.Stat(targetFull); err == nil {
			res.SameDirConflict = true
		}

		if cfg.GlobalDupFilenameCheckEnabled {
			excludeSelf := path.Join(dirNorm, filepath.Base(f.Name))
			if dup, err := s.DupCheck.Check(r.Context(), id, f.Name, excludeSelf); err == nil && dup.HasDuplicate {
				res.GlobalDuplicates = &dup
			}
		}
		results = append(results, res)
	}

	if err := s.Quota.CheckAdmission(r.Context(), dirNorm, totalIncoming); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"allowed": false,
			"reason":  err.Error(),
		})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"allowed":        true,
		"can_overwrite":  perms.CanOverwrite,
		"global_enabled": cfg.GlobalDupFilenameCheckEnabled,
		"results":        results,
	})
}
