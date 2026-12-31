package trash

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

type Service struct {
	repoRoot string
	store    store.Store
}

func New(repoRoot string, store store.Store) *Service {
	return &Service{repoRoot: repoRoot, store: store}
}

func (s *Service) fullPath(relPath string) string {
	norm := strings.TrimPrefix(acl.NormalizePath(relPath), "/")
	return filepath.Join(s.repoRoot, filepath.FromSlash(norm))
}

// MoveToTrash performs a same-volume atomic os.Rename into .filegator_trash/<YYYY-MM-DD>/<uuid>__<name>.
func (s *Service) MoveToTrash(ctx context.Context, relPath string, id acl.Identity) (*store.TrashItem, error) {
	norm := acl.NormalizePath(relPath)
	if norm == "/" || acl.IsProtectedSystemPath(norm) {
		return nil, fmt.Errorf("禁止删除系统受保护路径")
	}
	src := s.fullPath(norm)
	info, err := os.Stat(src)
	if err != nil {
		return nil, err
	}

	sizeBytes := info.Size()
	if info.IsDir() {
		sizeBytes = dirSize(src)
	}

	now := time.Now()
	cfg, _ := s.store.GetSettings(ctx)
	days := cfg.TrashRetentionDays
	if days <= 0 {
		days = 30
	}

	dateDir := now.Format("2006-01-02")
	baseName := path.Base(norm)
	trashRel := path.Join("/"+acl.TrashDirName, dateDir, uuid.NewString()+"__"+baseName)
	dst := s.fullPath(trashRel)

	if err := os.MkdirAll(filepath.Dir(dst), 0o775); err != nil {
		return nil, err
	}
	if err := os.Rename(src, dst); err != nil {
		return nil, fmt.Errorf("移入回收站失败: %w", err)
	}

	// Snapshot metadata for future restore
	metaMap, _ := s.store.GetFileMetadataByPaths(ctx, []string{norm})
	metaJSON := ""
	if fm, ok := metaMap[norm]; ok {
		if raw, err := json.Marshal(fm); err == nil {
			metaJSON = string(raw)
		}
		_ = s.store.DeleteFileMetadataByPath(ctx, norm)
	}

	item := store.TrashItem{
		OriginalPath:     norm,
		TrashRelPath:     trashRel,
		FileName:         baseName,
		IsDir:            info.IsDir(),
		SizeBytes:        sizeBytes,
		DeletedBy:        id.Username,
		DeletedRole:      id.Role,
		ClientIP:         id.ClientIP,
		DeletedAt:        now,
		ExpireAt:         now.Add(time.Duration(days) * 24 * time.Hour),
		MetaSnapshotJSON: metaJSON,
	}
	newID, err := s.store.CreateTrashItem(ctx, item)
	if err != nil {
		_ = os.Rename(dst, src)
		return nil, err
	}
	item.ID = newID
	return &item, nil
}

// PermanentDelete directly removes the file or directory from disk without moving to trash.
func (s *Service) PermanentDelete(ctx context.Context, relPath string) (int64, bool, error) {
	norm := acl.NormalizePath(relPath)
	if norm == "/" || acl.IsProtectedSystemPath(norm) {
		return 0, false, fmt.Errorf("禁止删除系统受保护路径")
	}
	src := s.fullPath(norm)
	info, err := os.Stat(src)
	if err != nil {
		return 0, false, err
	}
	sizeBytes := info.Size()
	if info.IsDir() {
		sizeBytes = dirSize(src)
	}
	if err := os.RemoveAll(src); err != nil {
		return 0, info.IsDir(), err
	}
	_ = s.store.DeleteFileMetadataByPath(ctx, norm)
	return sizeBytes, info.IsDir(), nil
}

// Restore restores a trashed file back to its original path (auto-renaming if occupied) and restores metadata.
func (s *Service) Restore(ctx context.Context, id int64) (string, error) {
	item, err := s.store.GetTrashItem(ctx, id)
	if err != nil {
		return "", err
	}
	src := s.fullPath(item.TrashRelPath)
	if _, err := os.Stat(src); err != nil {
		_ = s.store.DeleteTrashItem(ctx, id)
		return "", fmt.Errorf("回收站物理文件已不存在")
	}

	targetRel := acl.NormalizePath(item.OriginalPath)
	dst := s.fullPath(targetRel)
	if err := os.MkdirAll(filepath.Dir(dst), 0o775); err != nil {
		return "", err
	}

	if _, err := os.Stat(dst); err == nil {
		ext := path.Ext(targetRel)
		stem := strings.TrimSuffix(targetRel, ext)
		targetRel = fmt.Sprintf("%s (restored-%s)%s", stem, time.Now().Format("20060102150405"), ext)
		dst = s.fullPath(targetRel)
	}

	if err := os.Rename(src, dst); err != nil {
		return "", fmt.Errorf("还原文件失败: %w", err)
	}

	if item.MetaSnapshotJSON != "" {
		var fm store.FileMetadata
		if err := json.Unmarshal([]byte(item.MetaSnapshotJSON), &fm); err == nil {
			tagIDs := make([]int64, 0, len(fm.Tags))
			for _, t := range fm.Tags {
				tagIDs = append(tagIDs, t.ID)
			}
			_ = s.store.UpsertFileMetadata(ctx, targetRel, fm.Note, tagIDs, fm.UpdatedBy)
		}
	}

	_ = s.store.DeleteTrashItem(ctx, id)
	return targetRel, nil
}

func (s *Service) PurgeOne(ctx context.Context, id int64) (*store.TrashItem, error) {
	item, err := s.store.GetTrashItem(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = os.RemoveAll(s.fullPath(item.TrashRelPath))
	if err := s.store.DeleteTrashItem(ctx, id); err != nil {
		return nil, err
	}
	return item, nil
}

func (s *Service) EmptyAll(ctx context.Context) (int, error) {
	items, err := s.store.ListTrashItems(ctx)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, it := range items {
		_ = os.RemoveAll(s.fullPath(it.TrashRelPath))
		if err := s.store.DeleteTrashItem(ctx, it.ID); err == nil {
			count++
		}
	}
	return count, nil
}

func (s *Service) PurgeExpired(ctx context.Context) ([]store.TrashItem, error) {
	expired, err := s.store.ListExpiredTrashItems(ctx, time.Now())
	if err != nil {
		return nil, err
	}
	var purged []store.TrashItem
	for _, it := range expired {
		_ = os.RemoveAll(s.fullPath(it.TrashRelPath))
		if err := s.store.DeleteTrashItem(ctx, it.ID); err == nil {
			purged = append(purged, it)
		}
	}
	return purged, nil
}

func dirSize(root string) int64 {
	var total int64
	_ = filepath.WalkDir(root, func(_ string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})
	return total
}
