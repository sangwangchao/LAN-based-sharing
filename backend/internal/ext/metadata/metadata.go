package metadata

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/db"
)

type SearchItem struct {
	Name        string          `json:"name"`
	Path        string          `json:"path"`
	IsDir       bool            `json:"is_dir"`
	Size        int64           `json:"size"`
	ModTime     time.Time       `json:"mod_time"`
	Note        string          `json:"note,omitempty"`
	Tags        []db.Tag        `json:"tags,omitempty"`
	Permissions acl.Permissions `json:"permissions"`
}

type Service struct {
	repoRoot string
	store    db.Store
	aclSvc   *acl.Service
}

func NewService(repoRoot string, store db.Store, aclSvc *acl.Service) *Service {
	return &Service{repoRoot: repoRoot, store: store, aclSvc: aclSvc}
}

func (s *Service) Search(ctx context.Context, id acl.Identity, keyword string, tagID int64) ([]SearchItem, error) {
	kw := strings.ToLower(strings.TrimSpace(keyword))
	allMeta, err := s.store.ListAllFileMetadata(ctx)
	if err != nil {
		return nil, err
	}
	metaByPath := make(map[string]db.FileMetadata, len(allMeta))
	for _, fm := range allMeta {
		metaByPath[acl.NormalizePath(fm.RelPath)] = fm
	}

	var results []SearchItem
	_ = filepath.WalkDir(s.repoRoot, func(full string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		rel, err := filepath.Rel(s.repoRoot, full)
		if err != nil || rel == "." {
			return nil
		}
		relSlash := acl.NormalizePath(filepath.ToSlash(rel))
		if acl.IsProtectedSystemPath(relSlash) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		perms, err := s.aclSvc.Evaluate(ctx, id, relSlash)
		if err != nil || !perms.CanRead {
			if d.IsDir() {
				hasChild, _ := s.aclSvc.HasReadableDescendant(ctx, id, relSlash)
				if !hasChild {
					return filepath.SkipDir
				}
			}
			return nil
		}

		fm := metaByPath[relSlash]
		if tagID > 0 {
			hasTag := false
			for _, t := range fm.Tags {
				if t.ID == tagID {
					hasTag = true
					break
				}
			}
			if !hasTag {
				return nil
			}
		}

		if kw != "" {
			matched := strings.Contains(strings.ToLower(d.Name()), kw) ||
				strings.Contains(strings.ToLower(fm.Note), kw)
			if !matched {
				for _, t := range fm.Tags {
					if strings.Contains(strings.ToLower(t.Name), kw) {
						matched = true
						break
					}
				}
			}
			if !matched {
				return nil
			}
		}

		info, err := d.Info()
		if err != nil {
			return nil
		}
		results = append(results, SearchItem{
			Name:        d.Name(),
			Path:        relSlash,
			IsDir:       d.IsDir(),
			Size:        info.Size(),
			ModTime:     info.ModTime(),
			Note:        fm.Note,
			Tags:        fm.Tags,
			Permissions: perms,
		})
		return nil
	})

	sort.Slice(results, func(i, j int) bool { return results[i].Path < results[j].Path })
	return results, nil
}

// CleanupOrphans removes metadata rows whose underlying files were removed externally (e.g. via Synology SMB).
func (s *Service) CleanupOrphans(ctx context.Context) (int, error) {
	allMeta, err := s.store.ListAllFileMetadata(ctx)
	if err != nil {
		return 0, err
	}
	removed := 0
	for _, fm := range allMeta {
		norm := acl.NormalizePath(fm.RelPath)
		full := filepath.Join(s.repoRoot, filepath.FromSlash(strings.TrimPrefix(norm, "/")))
		if _, err := os.Stat(full); os.IsNotExist(err) {
			if err := s.store.DeleteFileMetadataByPath(ctx, norm); err == nil {
				removed++
			}
		}
	}
	return removed, nil
}
