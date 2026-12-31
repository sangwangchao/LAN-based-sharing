package acl

import (
	"context"
	"path"
	"strings"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

const TrashDirName = ".filegator_trash"

type Permissions struct {
	CanRead      bool `json:"can_read"`
	CanDownload  bool `json:"can_download"`
	CanUpload    bool `json:"can_upload"`
	CanCreate    bool `json:"can_create"`
	CanOverwrite bool `json:"can_overwrite"`
	CanRename    bool `json:"can_rename"`
	CanDelete    bool `json:"can_delete"`
}

func FullPermissions() Permissions {
	return Permissions{
		CanRead: true, CanDownload: true, CanUpload: true,
		CanCreate: true, CanOverwrite: true, CanRename: true, CanDelete: true,
	}
}

type Identity struct {
	UserID               int64  `json:"user_id,omitempty"`
	Username             string `json:"username,omitempty"`
	Role                 string `json:"role"` // admin | user | ip_whitelist | guest
	ClientIP             string `json:"client_ip"`
	ClientType           string `json:"client_type"` // web | android
	AllowPermanentDelete bool   `json:"allow_permanent_delete"`
	WhitelistLabel       string `json:"whitelist_label,omitempty"`
}

// NormalizePath canonicalizes any user-supplied relative path to a clean leading-slash path.
func NormalizePath(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if p == "" {
		return "/"
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	clean := path.Clean(p)
	if clean == "." || clean == "" {
		return "/"
	}
	return clean
}

// IsProtectedSystemPath returns true if the path touches the hidden recycle bin directory.
func IsProtectedSystemPath(p string) bool {
	norm := NormalizePath(p)
	return norm == "/"+TrashDirName || strings.HasPrefix(norm, "/"+TrashDirName+"/")
}

type Service struct {
	store store.Store
}

func New(store store.Store) *Service {
	return &Service{store: store}
}

// Evaluate computes effective permissions for an identity on targetPath.
// Longest-prefix matching is applied; ip_whitelist overlays CanDelete globally on any guest-readable path.
func (s *Service) Evaluate(ctx context.Context, id Identity, targetPath string) (Permissions, error) {
	norm := NormalizePath(targetPath)
	if IsProtectedSystemPath(norm) {
		return Permissions{}, nil
	}
	if id.Role == "admin" {
		return FullPermissions(), nil
	}

	rules, err := s.store.ListACLRules(ctx)
	if err != nil {
		return Permissions{}, err
	}

	base := matchBest(rules, "guest", "*", norm)
	if id.Role == "user" && id.Username != "" {
		if userPerms, ok := matchBestFound(rules, "user", id.Username, norm); ok {
			base = userPerms
		} else if anyUser, ok := matchBestFound(rules, "user", "*", norm); ok {
			base = anyUser
		}
	}

	// IP Whitelist globally grants delete on any guest-readable directory (never reveals private dirs).
	if id.Role == "ip_whitelist" && base.CanRead {
		base.CanDelete = true
	}

	return base, nil
}

// HasReadableDescendant checks whether any ACL rule grants CanRead to a child of dirPath
// so guests can navigate from "/" into "/public" or "/dropzone" even if "/" itself is restricted.
func (s *Service) HasReadableDescendant(ctx context.Context, id Identity, dirPath string) (bool, error) {
	if id.Role == "admin" {
		return true, nil
	}
	norm := NormalizePath(dirPath)
	rules, err := s.store.ListACLRules(ctx)
	if err != nil {
		return false, err
	}
	for _, r := range rules {
		if !r.CanRead {
			continue
		}
		if r.SubjectType == "guest" || (id.Role == "user" && r.SubjectType == "user" && (r.SubjectID == "*" || r.SubjectID == id.Username)) {
			rp := NormalizePath(r.PathPrefix)
			if norm == "/" || strings.HasPrefix(rp, norm+"/") || rp == norm {
				return true, nil
			}
		}
	}
	return false, nil
}

func matchBest(rules []store.ACLRule, subjectType, subjectID, target string) Permissions {
	p, _ := matchBestFound(rules, subjectType, subjectID, target)
	return p
}

func matchBestFound(rules []store.ACLRule, subjectType, subjectID, target string) (Permissions, bool) {
	bestLen := -1
	bestPrio := -1
	var best Permissions
	found := false

	for _, r := range rules {
		if r.SubjectType != subjectType {
			continue
		}
		if r.SubjectID != subjectID && r.SubjectID != "*" {
			continue
		}
		prefix := NormalizePath(r.PathPrefix)
		if !pathMatchesPrefix(target, prefix) {
			continue
		}
		l := len(prefix)
		if prefix == "/" {
			l = 1
		}
		if !found || l > bestLen || (l == bestLen && r.Priority > bestPrio) {
			found = true
			bestLen = l
			bestPrio = r.Priority
			best = Permissions{
				CanRead:      r.CanRead,
				CanDownload:  r.CanDownload,
				CanUpload:    r.CanUpload,
				CanCreate:    r.CanCreate,
				CanOverwrite: r.CanOverwrite,
				CanRename:    r.CanRename,
				CanDelete:    r.CanDelete,
			}
		}
	}
	return best, found
}

func pathMatchesPrefix(target, prefix string) bool {
	if prefix == "/" {
		return true
	}
	return target == prefix || strings.HasPrefix(target, prefix+"/")
}
