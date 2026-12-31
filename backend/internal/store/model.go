package store

import "time"

type User struct {
	ID           int64     `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	Role         string    `json:"role"` // admin | user
	Enabled      bool      `json:"enabled"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type UserToken struct {
	ID         int64     `json:"id"`
	UserID     int64     `json:"user_id"`
	TokenHash  string    `json:"-"`
	ClientType string    `json:"client_type"` // web | android
	DeviceName string    `json:"device_name"`
	ExpiresAt  time.Time `json:"expires_at"`
	CreatedAt  time.Time `json:"created_at"`
	LastUsedAt time.Time `json:"last_used_at"`
}

type ACLRule struct {
	ID           int64     `json:"id"`
	SubjectType  string    `json:"subject_type"` // guest | user
	SubjectID    string    `json:"subject_id"`   // * or username
	PathPrefix   string    `json:"path_prefix"`
	CanRead      bool      `json:"can_read"`
	CanDownload  bool      `json:"can_download"`
	CanUpload    bool      `json:"can_upload"`
	CanCreate    bool      `json:"can_create"`
	CanOverwrite bool      `json:"can_overwrite"`
	CanRename    bool      `json:"can_rename"`
	CanDelete    bool      `json:"can_delete"`
	Priority     int       `json:"priority"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type IPWhitelistItem struct {
	ID                   int64     `json:"id"`
	CIDROrIP             string    `json:"cidr_or_ip"`
	Label                string    `json:"label"`
	AllowPermanentDelete bool      `json:"allow_permanent_delete"`
	Enabled              bool      `json:"enabled"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type TrashItem struct {
	ID               int64     `json:"id"`
	OriginalPath     string    `json:"original_path"`
	TrashRelPath     string    `json:"trash_rel_path"`
	FileName         string    `json:"file_name"`
	IsDir            bool      `json:"is_dir"`
	SizeBytes        int64     `json:"size_bytes"`
	DeletedBy        string    `json:"deleted_by"`
	DeletedRole      string    `json:"deleted_role"`
	ClientIP         string    `json:"client_ip"`
	DeletedAt        time.Time `json:"deleted_at"`
	ExpireAt         time.Time `json:"expire_at"`
	MetaSnapshotJSON string    `json:"meta_snapshot_json,omitempty"`
}

type AuditLog struct {
	ID         int64     `json:"id"`
	CreatedAt  time.Time `json:"created_at"`
	ClientIP   string    `json:"client_ip"`
	ClientType string    `json:"client_type"`
	ActorName  string    `json:"actor_name"`
	ActorRole  string    `json:"actor_role"`
	Action     string    `json:"action"`
	TargetPath string    `json:"target_path"`
	ExtraPath  string    `json:"extra_path"`
	SizeBytes  int64     `json:"size_bytes"`
	Status     string    `json:"status"`
	DetailJSON string    `json:"detail_json,omitempty"`
}

type AuditFilter struct {
	Action     string
	ClientIP   string
	ClientType string
	ActorName  string
	PathQuery  string
	From       *time.Time
	To         *time.Time
	Limit      int
	Offset     int
}

type DirPolicy struct {
	ID               int64     `json:"id"`
	PathPrefix       string    `json:"path_prefix"`
	QuotaBytes       int64     `json:"quota_bytes"`
	MaxFileSizeBytes int64     `json:"max_file_size_bytes"`
	ExtMode          string    `json:"ext_mode"` // none | blacklist | whitelist
	ExtList          []string  `json:"ext_list"`
	UpdatedAt        time.Time `json:"updated_at"`
}

type Tag struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"created_at"`
}

type FileMetadata struct {
	ID        int64     `json:"id"`
	RelPath   string    `json:"rel_path"`
	Note      string    `json:"note"`
	Tags      []Tag     `json:"tags"`
	UpdatedBy string    `json:"updated_by"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AppRelease struct {
	ID            int64     `json:"id"`
	Platform      string    `json:"platform"`
	VersionCode   int       `json:"version_code"`
	VersionName   string    `json:"version_name"`
	ReleaseNotes  string    `json:"release_notes"`
	APKFileName   string    `json:"apk_file_name"`
	APKRelPath    string    `json:"apk_rel_path"`
	FileSizeBytes int64     `json:"file_size_bytes"`
	SHA256        string    `json:"sha256"`
	ForceUpdate   bool      `json:"force_update"`
	Enabled       bool      `json:"enabled"`
	UploadedBy    string    `json:"uploaded_by"`
	CreatedAt     time.Time `json:"created_at"`
}

type SystemSettings struct {
	SiteTitle                     string `json:"site_title"`
	SiteLogoURL                   string `json:"site_logo_url"`
	TrashRetentionDays            int    `json:"trash_retention_days"`
	GlobalDupFilenameCheckEnabled bool   `json:"global_dup_filename_check_enabled"`
}
