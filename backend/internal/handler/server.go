package handler

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/audit"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/dupcheck"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/metadata"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/policy"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/quota"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/release"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/settings"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/trash"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/whitelist"
)

const sessionCookieName = "lan_fs_token"

type ctxKey string

const identityCtxKey ctxKey = "identity"

type Server struct {
	RepoRoot     string
	CustomDir    string
	Store        store.Store
	ACL          *acl.Service
	Whitelist    *whitelist.Service
	DupCheck     *dupcheck.Service
	Trash        *trash.Service
	Audit        *audit.Service
	UploadPolicy *policy.Service
	Quota        *quota.Service
	Metadata     *metadata.Service
	AppRelease   *release.Service
	Settings     *settings.Service
	WebFS        fs.FS
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// auth.go
	mux.HandleFunc("POST /api/ext/auth/login", s.handleAuthLogin)
	mux.HandleFunc("POST /api/ext/auth/logout", s.handleAuthLogout)
	mux.HandleFunc("GET /api/ext/auth/me", s.handleAuthMe)

	// bootstrap.go
	mux.HandleFunc("GET /api/ext/bootstrap", s.handleBootstrap)

	// file.go
	mux.HandleFunc("GET /api/files/list", s.handleFileList)
	mux.HandleFunc("GET /api/files/download", s.handleFileDownload)
	mux.HandleFunc("POST /api/files/batch-download", s.handleFileBatchDownload)
	mux.HandleFunc("POST /api/files/upload", s.handleFileUpload)
	mux.HandleFunc("POST /api/files/create", s.handleFileCreate)
	mux.HandleFunc("POST /api/files/rename", s.handleFileRename)
	mux.HandleFunc("POST /api/files/delete", s.handleFileDelete)

	// preflight.go / dupcheck.go / quota.go / metadata.go / search.go / release.go
	mux.HandleFunc("POST /api/ext/upload-preflight", s.handleUploadPreflight)
	mux.HandleFunc("POST /api/ext/global-duplicate-check", s.handleGlobalDuplicateCheck)
	mux.HandleFunc("GET /api/ext/quota", s.handleQuotaQuery)
	mux.HandleFunc("GET /api/ext/tags", s.handleTagsList)
	mux.HandleFunc("POST /api/ext/tags", s.handleTagCreate)
	mux.HandleFunc("PUT /api/ext/file-metadata", s.handleFileMetadataSave)
	mux.HandleFunc("GET /api/ext/search", s.handleFileSearch)
	mux.HandleFunc("GET /api/ext/app/android/latest", s.handleAppReleaseLatest)
	mux.HandleFunc("GET /api/ext/app/android/download/{id}", s.handleAppReleaseDownload)

	// admin_acl.go
	mux.HandleFunc("GET /api/ext/admin/acl", s.requireAdmin(s.handleAdminACLList))
	mux.HandleFunc("POST /api/ext/admin/acl", s.requireAdmin(s.handleAdminACLSave))
	mux.HandleFunc("PUT /api/ext/admin/acl", s.requireAdmin(s.handleAdminACLSave))
	mux.HandleFunc("DELETE /api/ext/admin/acl/{id}", s.requireAdmin(s.handleAdminACLDelete))
	mux.HandleFunc("POST /api/ext/admin/acl/simulate", s.requireAdmin(s.handleAdminACLSimulate))

	// admin_whitelist.go
	mux.HandleFunc("GET /api/ext/admin/ip-whitelist", s.requireAdmin(s.handleAdminIPWhitelistList))
	mux.HandleFunc("POST /api/ext/admin/ip-whitelist", s.requireAdmin(s.handleAdminIPWhitelistCreate))
	mux.HandleFunc("PUT /api/ext/admin/ip-whitelist/{id}", s.requireAdmin(s.handleAdminIPWhitelistUpdate))
	mux.HandleFunc("DELETE /api/ext/admin/ip-whitelist/{id}", s.requireAdmin(s.handleAdminIPWhitelistDelete))

	// admin_policy.go
	mux.HandleFunc("GET /api/ext/admin/policies", s.requireAdmin(s.handleAdminPolicyList))
	mux.HandleFunc("PUT /api/ext/admin/policies", s.requireAdmin(s.handleAdminPolicySave))
	mux.HandleFunc("DELETE /api/ext/admin/policies/{id}", s.requireAdmin(s.handleAdminPolicyDelete))

	// admin_trash.go
	mux.HandleFunc("GET /api/ext/admin/trash", s.requireAdmin(s.handleAdminTrashList))
	mux.HandleFunc("POST /api/ext/admin/trash/{id}/restore", s.requireAdmin(s.handleAdminTrashRestore))
	mux.HandleFunc("DELETE /api/ext/admin/trash/{id}", s.requireAdmin(s.handleAdminTrashPurge))
	mux.HandleFunc("POST /api/ext/admin/trash/empty", s.requireAdmin(s.handleAdminTrashEmpty))

	// admin_audit.go
	mux.HandleFunc("GET /api/ext/admin/audit-logs", s.requireAdmin(s.handleAdminAuditLogList))
	mux.HandleFunc("GET /api/ext/admin/audit-logs/export.csv", s.requireAdmin(s.handleAdminAuditLogExportCSV))

	// admin_release.go
	mux.HandleFunc("GET /api/ext/admin/app-releases", s.requireAdmin(s.handleAdminAppReleaseList))
	mux.HandleFunc("POST /api/ext/admin/app-releases", s.requireAdmin(s.handleAdminAppReleasePublish))
	mux.HandleFunc("PUT /api/ext/admin/app-releases/{id}", s.requireAdmin(s.handleAdminAppReleaseUpdate))
	mux.HandleFunc("DELETE /api/ext/admin/app-releases/{id}", s.requireAdmin(s.handleAdminAppReleaseDelete))

	// admin_settings.go
	mux.HandleFunc("GET /api/ext/admin/settings", s.requireAdmin(s.handleAdminSettingsGet))
	mux.HandleFunc("PUT /api/ext/admin/settings", s.requireAdmin(s.handleAdminSettingsSave))
	mux.HandleFunc("POST /api/ext/admin/maintenance/cleanup-meta", s.requireAdmin(s.handleAdminCleanupMeta))
	mux.HandleFunc("POST /api/ext/admin/maintenance/recalc-quota", s.requireAdmin(s.handleAdminRecalcQuota))
	mux.HandleFunc("POST /api/ext/admin/maintenance/rebuild-dup-index", s.requireAdmin(s.handleAdminRebuildDupIndex))

	// Custom static directory (brand logos etc.)
	if s.CustomDir != "" {
		mux.Handle("/custom/", http.StripPrefix("/custom/", http.FileServer(http.Dir(s.CustomDir))))
	}

	// Frontend static SPA
	if s.WebFS != nil {
		fileServer := http.FileServer(http.FS(s.WebFS))
		mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeError(w, http.StatusNotFound, "接口不存在")
				return
			}
			fileServer.ServeHTTP(w, r)
		})
	}

	return s.identityMiddleware(mux)
}

func (s *Server) identityMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		clientIP := whitelist.ExtractDirectIP(r.RemoteAddr)
		clientType := strings.ToLower(strings.TrimSpace(r.Header.Get("X-Client-Type")))
		if clientType != "android" {
			clientType = "web"
		}

		id := acl.Identity{
			Role:       "guest",
			ClientIP:   clientIP,
			ClientType: clientType,
		}

		// 1. Try Bearer Token or Session Cookie
		rawToken := extractToken(r)
		if rawToken != "" {
			hash := sha256Hex(rawToken)
			if tok, err := s.Store.GetTokenByHash(r.Context(), hash); err == nil {
				if u, err := s.Store.GetUserByID(r.Context(), tok.UserID); err == nil && u.Enabled {
					id.UserID = u.ID
					id.Username = u.Username
					id.Role = u.Role
					if tok.ClientType != "" {
						id.ClientType = tok.ClientType
					}
					if u.Role == "admin" {
						id.AllowPermanentDelete = true
					}
				}
			}
		}

		// 2. If unauthenticated, check IP Whitelist
		if id.Role == "guest" && s.Whitelist != nil {
			if m := s.Whitelist.Match(clientIP); m.Matched {
				id.Role = "ip_whitelist"
				id.AllowPermanentDelete = m.AllowPermanentDelete
				id.WhitelistLabel = m.Label
			}
		}

		ctx := context.WithValue(r.Context(), identityCtxKey, id)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func currentIdentity(r *http.Request) acl.Identity {
	if id, ok := r.Context().Value(identityCtxKey).(acl.Identity); ok {
		return id
	}
	return acl.Identity{Role: "guest", ClientType: "web"}
}

func (s *Server) requireAdmin(fn http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if currentIdentity(r).Role != "admin" {
			writeError(w, http.StatusForbidden, "仅管理员可访问此接口")
			return
		}
		fn(w, r)
	}
}

func (s *Server) repoFullPath(relPath string) (string, string, bool) {
	norm := acl.NormalizePath(relPath)
	if acl.IsProtectedSystemPath(norm) {
		return "", norm, false
	}
	full := filepath.Join(s.RepoRoot, filepath.FromSlash(strings.TrimPrefix(norm, "/")))
	absRoot, err1 := filepath.Abs(s.RepoRoot)
	absFull, err2 := filepath.Abs(full)
	if err1 != nil || err2 != nil {
		return "", norm, false
	}
	if absFull != absRoot && !strings.HasPrefix(absFull, absRoot+string(os.PathSeparator)) {
		return "", norm, false
	}
	return absFull, norm, true
}

func extractToken(r *http.Request) string {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	if c, err := r.Cookie(sessionCookieName); err == nil && c.Value != "" {
		return c.Value
	}
	return ""
}

func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	return json.NewDecoder(r.Body).Decode(dst)
}

func parsePathID(r *http.Request) (int64, error) {
	return strconv.ParseInt(r.PathValue("id"), 10, 64)
}
