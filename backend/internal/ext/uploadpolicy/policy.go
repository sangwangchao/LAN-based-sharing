package uploadpolicy

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/db"
)

type Service struct {
	store db.Store
}

func NewService(store db.Store) *Service {
	return &Service{store: store}
}

// EffectivePolicy resolves the most specific policy for dirPath (falling back to "/").
func (s *Service) EffectivePolicy(ctx context.Context, dirPath string) (db.DirPolicy, error) {
	norm := acl.NormalizePath(dirPath)
	policies, err := s.store.ListDirPolicies(ctx)
	if err != nil {
		return db.DirPolicy{PathPrefix: "/", ExtMode: "none"}, err
	}
	bestLen := -1
	best := db.DirPolicy{PathPrefix: "/", ExtMode: "none"}
	for _, p := range policies {
		pref := acl.NormalizePath(p.PathPrefix)
		if pref == "/" || norm == pref || strings.HasPrefix(norm, pref+"/") {
			if len(pref) > bestLen {
				bestLen = len(pref)
				best = p
			}
		}
	}
	return best, nil
}

// ValidateFile checks filename extension and size against the directory policy.
func ValidateFile(p db.DirPolicy, filename string, sizeBytes int64) error {
	cleanName := strings.TrimSpace(filename)
	if cleanName == "" || strings.ContainsAny(cleanName, `/\`) || cleanName == "." || cleanName == ".." {
		return fmt.Errorf("文件名不合法")
	}
	if p.MaxFileSizeBytes > 0 && sizeBytes > p.MaxFileSizeBytes {
		return fmt.Errorf("文件大小超过上限 (%d MB)", p.MaxFileSizeBytes/(1024*1024))
	}
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(cleanName)), ".")
	mode := strings.ToLower(strings.TrimSpace(p.ExtMode))
	if mode == "blacklist" && len(p.ExtList) > 0 {
		for _, b := range p.ExtList {
			if strings.TrimPrefix(strings.ToLower(strings.TrimSpace(b)), ".") == ext {
				return fmt.Errorf("禁止上传 .%s 类型文件", ext)
			}
		}
	}
	if mode == "whitelist" && len(p.ExtList) > 0 {
		allowed := false
		for _, w := range p.ExtList {
			if strings.TrimPrefix(strings.ToLower(strings.TrimSpace(w)), ".") == ext {
				allowed = true
				break
			}
		}
		if !allowed {
			return fmt.Errorf("仅允许上传白名单类型文件，当前 .%s 不在允许列表", ext)
		}
	}
	return nil
}

// ResolveAutoRename finds the next non-colliding filename in dirFullPath: "report.pdf" -> "report (1).pdf".
func ResolveAutoRename(dirFullPath, filename string) string {
	ext := path.Ext(filename)
	stem := strings.TrimSuffix(filename, ext)
	candidate := filename
	for i := 1; i <= 9999; i++ {
		if _, err := os.Stat(filepath.Join(dirFullPath, candidate)); os.IsNotExist(err) {
			return candidate
		}
		candidate = fmt.Sprintf("%s (%d)%s", stem, i, ext)
	}
	return candidate
}
