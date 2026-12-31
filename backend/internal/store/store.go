package store

import (
	"context"
	"errors"
	"time"
)

var ErrNotFound = errors.New("record not found")

// Store abstracts persistence over Synology MariaDB/MySQL (production) and MemoryStore (tests/local dev).
type Store interface {
	Close() error
	Migrate(ctx context.Context) error

	// Users & Tokens
	UpsertUser(ctx context.Context, u User) (int64, error)
	GetUserByUsername(ctx context.Context, username string) (*User, error)
	GetUserByID(ctx context.Context, id int64) (*User, error)
	CreateToken(ctx context.Context, t UserToken) error
	GetTokenByHash(ctx context.Context, hash string) (*UserToken, error)
	DeleteTokenByHash(ctx context.Context, hash string) error

	// ACL
	ListACLRules(ctx context.Context) ([]ACLRule, error)
	UpsertACLRule(ctx context.Context, r ACLRule) (int64, error)
	DeleteACLRule(ctx context.Context, id int64) error

	// IP Whitelist
	ListIPWhitelist(ctx context.Context) ([]IPWhitelistItem, error)
	CreateIPWhitelist(ctx context.Context, item IPWhitelistItem) (int64, error)
	UpdateIPWhitelist(ctx context.Context, item IPWhitelistItem) error
	DeleteIPWhitelist(ctx context.Context, id int64) error

	// Trash
	CreateTrashItem(ctx context.Context, item TrashItem) (int64, error)
	ListTrashItems(ctx context.Context) ([]TrashItem, error)
	GetTrashItem(ctx context.Context, id int64) (*TrashItem, error)
	DeleteTrashItem(ctx context.Context, id int64) error
	ListExpiredTrashItems(ctx context.Context, now time.Time) ([]TrashItem, error)

	// Audit Logs
	InsertAuditLog(ctx context.Context, log AuditLog) error
	ListAuditLogs(ctx context.Context, filter AuditFilter) ([]AuditLog, error)

	// Directory Policies
	ListDirPolicies(ctx context.Context) ([]DirPolicy, error)
	UpsertDirPolicy(ctx context.Context, p DirPolicy) (int64, error)
	DeleteDirPolicy(ctx context.Context, id int64) error

	// Tags & File Metadata
	ListTags(ctx context.Context) ([]Tag, error)
	CreateTag(ctx context.Context, name, color string) (Tag, error)
	UpsertFileMetadata(ctx context.Context, relPath, note string, tagIDs []int64, updatedBy string) error
	GetFileMetadataByPaths(ctx context.Context, relPaths []string) (map[string]FileMetadata, error)
	ListAllFileMetadata(ctx context.Context) ([]FileMetadata, error)
	RenameFileMetadataPath(ctx context.Context, oldPath, newPath string) error
	DeleteFileMetadataByPath(ctx context.Context, relPath string) error

	// Android App Releases
	CreateAppRelease(ctx context.Context, r AppRelease) (int64, error)
	ListAppReleases(ctx context.Context, platform string) ([]AppRelease, error)
	GetAppRelease(ctx context.Context, id int64) (*AppRelease, error)
	GetLatestEnabledAppRelease(ctx context.Context, platform string) (*AppRelease, error)
	UpdateAppRelease(ctx context.Context, r AppRelease) error
	DeleteAppRelease(ctx context.Context, id int64) error

	// System Settings
	GetSettings(ctx context.Context) (SystemSettings, error)
	SaveSettings(ctx context.Context, s SystemSettings) error
}
