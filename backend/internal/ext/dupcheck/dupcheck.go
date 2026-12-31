package dupcheck

import (
	"context"
	"io/fs"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/acl"
)

type CheckResult struct {
	HasDuplicate         bool     `json:"has_duplicate"`
	VisiblePaths         []string `json:"visible_paths"`
	RestrictedMatchCount int      `json:"restricted_match_count"`
}

// Service maintains a fast case-insensitive filename index across the repository (excluding .filegator_trash).
type Service struct {
	repoRoot string
	aclSvc   *acl.Service

	mu      sync.RWMutex
	byLower map[string]map[string]struct{} // lower(filename) -> set of relPaths
	count   int
}

func NewService(repoRoot string, aclSvc *acl.Service) *Service {
	return &Service{
		repoRoot: repoRoot,
		aclSvc:   aclSvc,
		byLower:  make(map[string]map[string]struct{}),
	}
}

func (s *Service) Rebuild() (int, error) {
	next := make(map[string]map[string]struct{})
	total := 0

	err := filepath.WalkDir(s.repoRoot, func(full string, d fs.DirEntry, err error) error {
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
		if d.IsDir() {
			return nil
		}
		key := strings.ToLower(path.Base(relSlash))
		if next[key] == nil {
			next[key] = make(map[string]struct{})
		}
		next[key][relSlash] = struct{}{}
		total++
		return nil
	})
	if err != nil {
		return 0, err
	}

	s.mu.Lock()
	s.byLower = next
	s.count = total
	s.mu.Unlock()
	return total, nil
}

func (s *Service) Add(relPath string) {
	norm := acl.NormalizePath(relPath)
	if acl.IsProtectedSystemPath(norm) || norm == "/" {
		return
	}
	key := strings.ToLower(path.Base(norm))
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byLower[key] == nil {
		s.byLower[key] = make(map[string]struct{})
	}
	if _, exists := s.byLower[key][norm]; !exists {
		s.byLower[key][norm] = struct{}{}
		s.count++
	}
}

func (s *Service) Remove(relPath string) {
	norm := acl.NormalizePath(relPath)
	key := strings.ToLower(path.Base(norm))
	s.mu.Lock()
	defer s.mu.Unlock()
	if set, ok := s.byLower[key]; ok {
		if _, exists := set[norm]; exists {
			delete(set, norm)
			s.count--
			if len(set) == 0 {
				delete(s.byLower, key)
			}
		}
	}
}

func (s *Service) RemovePrefix(dirPath string) {
	norm := acl.NormalizePath(dirPath)
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, set := range s.byLower {
		for p := range set {
			if p == norm || strings.HasPrefix(p, norm+"/") {
				delete(set, p)
				s.count--
			}
		}
		if len(set) == 0 {
			delete(s.byLower, key)
		}
	}
}

func (s *Service) Rename(oldPath, newPath string) {
	s.Remove(oldPath)
	s.Add(newPath)
}

// Check searches for any file with the same filename across the repository,
// excluding excludePath (e.g. current dir same path or file being renamed).
// Matches in directories where id lacks CanRead are redacted into RestrictedMatchCount.
func (s *Service) Check(ctx context.Context, id acl.Identity, filename, excludePath string) (CheckResult, error) {
	key := strings.ToLower(strings.TrimSpace(path.Base(filename)))
	excl := ""
	if excludePath != "" {
		excl = acl.NormalizePath(excludePath)
	}

	s.mu.RLock()
	set := s.byLower[key]
	candidates := make([]string, 0, len(set))
	for p := range set {
		if excl != "" && p == excl {
			continue
		}
		candidates = append(candidates, p)
	}
	s.mu.RUnlock()

	sort.Strings(candidates)
	res := CheckResult{VisiblePaths: []string{}}
	for _, p := range candidates {
		perms, err := s.aclSvc.Evaluate(ctx, id, p)
		if err != nil {
			return res, err
		}
		res.HasDuplicate = true
		if perms.CanRead {
			res.VisiblePaths = append(res.VisiblePaths, p)
		} else {
			res.RestrictedMatchCount++
		}
	}
	return res, nil
}
