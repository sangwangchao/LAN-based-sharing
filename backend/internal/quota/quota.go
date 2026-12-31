package quota

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

type Status struct {
	Path                string `json:"path"`
	EffectivePrefix     string `json:"effective_prefix"`
	EffectiveUsedBytes  int64  `json:"effective_used_bytes"`
	EffectiveLimitBytes int64  `json:"effective_limit_bytes"`
	GlobalUsedBytes     int64  `json:"global_used_bytes"`
	GlobalLimitBytes    int64  `json:"global_limit_bytes"`
}

type cacheEntry struct {
	bytes     int64
	expiresAt time.Time
}

type Service struct {
	repoRoot string
	store    store.Store
	ttl      time.Duration

	mu    sync.RWMutex
	cache map[string]cacheEntry
}

func New(repoRoot string, store store.Store) *Service {
	return &Service{
		repoRoot: repoRoot,
		store:    store,
		ttl:      60 * time.Second,
		cache:    make(map[string]cacheEntry),
	}
}

func (s *Service) InvalidateAll() {
	s.mu.Lock()
	s.cache = make(map[string]cacheEntry)
	s.mu.Unlock()
}

func (s *Service) InvalidatePath(relPath string) {
	norm := acl.NormalizePath(relPath)
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, "/")
	for k := range s.cache {
		if norm == k || strings.HasPrefix(norm, k+"/") || strings.HasPrefix(k, norm+"/") {
			delete(s.cache, k)
		}
	}
}

func (s *Service) dirUsedBytes(prefix string) int64 {
	norm := acl.NormalizePath(prefix)
	now := time.Now()

	s.mu.RLock()
	if ce, ok := s.cache[norm]; ok && now.Before(ce.expiresAt) {
		s.mu.RUnlock()
		return ce.bytes
	}
	s.mu.RUnlock()

	full := filepath.Join(s.repoRoot, filepath.FromSlash(strings.TrimPrefix(norm, "/")))
	var total int64
	_ = filepath.WalkDir(full, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if d.Name() == acl.TrashDirName {
				return filepath.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err == nil {
			total += info.Size()
		}
		return nil
	})

	s.mu.Lock()
	s.cache[norm] = cacheEntry{bytes: total, expiresAt: now.Add(s.ttl)}
	s.mu.Unlock()
	return total
}

func (s *Service) GetStatus(ctx context.Context, targetPath string) (Status, error) {
	norm := acl.NormalizePath(targetPath)
	policies, err := s.store.ListDirPolicies(ctx)
	if err != nil {
		return Status{}, err
	}

	var globalLimit int64
	bestLen := -1
	bestPrefix := "/"
	var bestLimit int64

	for _, p := range policies {
		pref := acl.NormalizePath(p.PathPrefix)
		if pref == "/" && p.QuotaBytes > 0 {
			globalLimit = p.QuotaBytes
		}
		if p.QuotaBytes > 0 && (pref == "/" || norm == pref || strings.HasPrefix(norm, pref+"/")) {
			if len(pref) > bestLen {
				bestLen = len(pref)
				bestPrefix = pref
				bestLimit = p.QuotaBytes
			}
		}
	}

	globalUsed := s.dirUsedBytes("/")
	effUsed := globalUsed
	if bestPrefix != "/" {
		effUsed = s.dirUsedBytes(bestPrefix)
	}

	return Status{
		Path:                norm,
		EffectivePrefix:     bestPrefix,
		EffectiveUsedBytes:  effUsed,
		EffectiveLimitBytes: bestLimit,
		GlobalUsedBytes:     globalUsed,
		GlobalLimitBytes:    globalLimit,
	}, nil
}

// CheckAdmission checks all applicable quota limits (global + matching directory policies) before writing incomingBytes.
func (s *Service) CheckAdmission(ctx context.Context, targetDir string, incomingBytes int64) error {
	norm := acl.NormalizePath(targetDir)
	policies, err := s.store.ListDirPolicies(ctx)
	if err != nil {
		return err
	}
	for _, p := range policies {
		if p.QuotaBytes <= 0 {
			continue
		}
		pref := acl.NormalizePath(p.PathPrefix)
		if pref == "/" || norm == pref || strings.HasPrefix(norm, pref+"/") {
			used := s.dirUsedBytes(pref)
			if used+incomingBytes > p.QuotaBytes {
				return fmt.Errorf("超出目录 %s 容量配额（已用 %d MB / 上限 %d MB）", pref, used/(1024*1024), p.QuotaBytes/(1024*1024))
			}
		}
	}
	return nil
}
