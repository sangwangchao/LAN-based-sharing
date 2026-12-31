package release

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

type Service struct {
	releasesDir string
	store       store.Store
}

func New(releasesDir string, store store.Store) *Service {
	return &Service{releasesDir: releasesDir, store: store}
}

// Publish stores an uploaded Android APK, computes streaming SHA-256, and records the release in DB.
func (s *Service) Publish(ctx context.Context, versionCode int, versionName, releaseNotes, origFileName, uploadedBy string, forceUpdate, enabled bool, r io.Reader) (*store.AppRelease, error) {
	if versionCode <= 0 {
		return nil, fmt.Errorf("version_code 必须为正整数")
	}
	versionName = strings.TrimSpace(versionName)
	if versionName == "" {
		return nil, fmt.Errorf("version_name 不能为空")
	}
	if !strings.HasSuffix(strings.ToLower(origFileName), ".apk") {
		return nil, fmt.Errorf("仅支持上传 .apk 安装包文件")
	}

	if err := os.MkdirAll(s.releasesDir, 0o775); err != nil {
		return nil, err
	}

	safeName := fmt.Sprintf("lan-file-manager-v%s-%d.apk", sanitizeFilePart(versionName), versionCode)
	fullPath := filepath.Join(s.releasesDir, safeName)

	tmpPath := fullPath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return nil, err
	}
	h := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(f, h), r)
	closeErr := f.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(tmpPath)
		if copyErr != nil {
			return nil, copyErr
		}
		return nil, closeErr
	}
	if err := os.Rename(tmpPath, fullPath); err != nil {
		_ = os.Remove(tmpPath)
		return nil, err
	}

	rel := store.AppRelease{
		Platform:      "android",
		VersionCode:   versionCode,
		VersionName:   versionName,
		ReleaseNotes:  releaseNotes,
		APKFileName:   safeName,
		APKRelPath:    safeName,
		FileSizeBytes: written,
		SHA256:        hex.EncodeToString(h.Sum(nil)),
		ForceUpdate:   forceUpdate,
		Enabled:       enabled,
		UploadedBy:    uploadedBy,
	}
	id, err := s.store.CreateAppRelease(ctx, rel)
	if err != nil {
		_ = os.Remove(fullPath)
		return nil, err
	}
	rel.ID = id
	return &rel, nil
}

func (s *Service) ResolveAPKPath(rel *store.AppRelease) string {
	return filepath.Join(s.releasesDir, filepath.Base(rel.APKRelPath))
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	rel, err := s.store.GetAppRelease(ctx, id)
	if err != nil {
		return err
	}
	_ = os.Remove(s.ResolveAPKPath(rel))
	return s.store.DeleteAppRelease(ctx, id)
}

func sanitizeFilePart(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == '.' || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "release"
	}
	return b.String()
}
