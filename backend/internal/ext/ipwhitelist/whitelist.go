package ipwhitelist

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"strings"
	"sync"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/db"
)

type MatchResult struct {
	Matched              bool
	AllowPermanentDelete bool
	Label                string
}

type parsedRule struct {
	prefix               netip.Prefix
	allowPermanentDelete bool
	label                string
}

type Service struct {
	store db.Store
	mu    sync.RWMutex
	rules []parsedRule
}

func NewService(store db.Store) *Service {
	return &Service{store: store}
}

// ValidateCIDROrIP validates and normalizes a single IP or CIDR string.
func ValidateCIDROrIP(raw string) (string, netip.Prefix, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", netip.Prefix{}, fmt.Errorf("IP 或 CIDR 不能为空")
	}
	if strings.Contains(s, "/") {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			return "", netip.Prefix{}, fmt.Errorf("无效的 CIDR 网段 %q: %w", s, err)
		}
		return p.Masked().String(), p.Masked(), nil
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return "", netip.Prefix{}, fmt.Errorf("无效的 IP 地址 %q: %w", s, err)
	}
	addr = addr.Unmap()
	bits := 32
	if addr.Is6() {
		bits = 128
	}
	return addr.String(), netip.PrefixFrom(addr, bits), nil
}

// Reload refreshes the in-memory whitelist cache from storage.
func (s *Service) Reload(ctx context.Context) error {
	items, err := s.store.ListIPWhitelist(ctx)
	if err != nil {
		return err
	}
	var parsed []parsedRule
	for _, it := range items {
		if !it.Enabled {
			continue
		}
		_, pref, err := ValidateCIDROrIP(it.CIDROrIP)
		if err != nil {
			continue
		}
		parsed = append(parsed, parsedRule{
			prefix:               pref,
			allowPermanentDelete: it.AllowPermanentDelete,
			label:                it.Label,
		})
	}
	s.mu.Lock()
	s.rules = parsed
	s.mu.Unlock()
	return nil
}

// Match checks whether direct clientIP matches any enabled whitelist entry.
// If multiple entries match, AllowPermanentDelete is true if ANY matching entry permits it.
func (s *Service) Match(clientIP string) MatchResult {
	addr, err := netip.ParseAddr(strings.TrimSpace(clientIP))
	if err != nil {
		return MatchResult{}
	}
	addr = addr.Unmap()

	s.mu.RLock()
	defer s.mu.RUnlock()

	var res MatchResult
	for _, r := range s.rules {
		if r.prefix.Contains(addr) {
			res.Matched = true
			if res.Label == "" && r.label != "" {
				res.Label = r.label
			}
			if r.allowPermanentDelete {
				res.AllowPermanentDelete = true
			}
		}
	}
	return res
}

// SeedFromEnv parses IP_WHITELIST_INIT (e.g. "192.168.1.50,192.168.1.88:permanent,192.168.2.0/24").
func (s *Service) SeedFromEnv(ctx context.Context, raw string) error {
	for _, part := range strings.Split(raw, ",") {
		entry := strings.TrimSpace(part)
		if entry == "" {
			continue
		}
		perm := false
		if strings.HasSuffix(strings.ToLower(entry), ":permanent") {
			perm = true
			entry = entry[:len(entry)-len(":permanent")]
		}
		norm, _, err := ValidateCIDROrIP(entry)
		if err != nil {
			continue
		}
		_, _ = s.store.CreateIPWhitelist(ctx, db.IPWhitelistItem{
			CIDROrIP:             norm,
			Label:                "环境变量预置",
			AllowPermanentDelete: perm,
			Enabled:              true,
		})
	}
	return s.Reload(ctx)
}

// ExtractDirectIP extracts the real LAN IP directly from http.Request.RemoteAddr (never trusts X-Forwarded-For).
func ExtractDirectIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(remoteAddr))
	if err != nil {
		host = strings.TrimSpace(remoteAddr)
	}
	host = strings.Trim(host, "[]")
	if addr, err := netip.ParseAddr(host); err == nil {
		return addr.Unmap().String()
	}
	return host
}
