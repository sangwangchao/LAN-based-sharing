-- 001_init.sql: MariaDB / MySQL 11-table schema (utf8mb4)

CREATE TABLE IF NOT EXISTS schema_migrations (
    version VARCHAR(32) NOT NULL PRIMARY KEY,
    applied_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS users (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    username VARCHAR(64) NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    role VARCHAR(16) NOT NULL DEFAULT 'user',
    enabled TINYINT(1) NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_users_username (username)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS user_tokens (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    user_id BIGINT NOT NULL,
    token_hash CHAR(64) NOT NULL,
    client_type VARCHAR(16) NOT NULL DEFAULT 'web',
    device_name VARCHAR(128) NOT NULL DEFAULT '',
    expires_at DATETIME NOT NULL,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_used_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_user_tokens_hash (token_hash),
    KEY idx_user_tokens_user (user_id),
    KEY idx_user_tokens_expires (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS acl_rules (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    subject_type VARCHAR(16) NOT NULL DEFAULT 'guest',
    subject_id VARCHAR(64) NOT NULL DEFAULT '*',
    path_prefix VARCHAR(512) NOT NULL,
    can_read TINYINT(1) NOT NULL DEFAULT 0,
    can_download TINYINT(1) NOT NULL DEFAULT 0,
    can_upload TINYINT(1) NOT NULL DEFAULT 0,
    can_create TINYINT(1) NOT NULL DEFAULT 0,
    can_overwrite TINYINT(1) NOT NULL DEFAULT 0,
    can_rename TINYINT(1) NOT NULL DEFAULT 0,
    can_delete TINYINT(1) NOT NULL DEFAULT 0,
    priority INT NOT NULL DEFAULT 0,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_acl_subject_path (subject_type, subject_id, path_prefix(255))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS ip_whitelist (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    cidr_or_ip VARCHAR(64) NOT NULL,
    label VARCHAR(128) NOT NULL DEFAULT '',
    allow_permanent_delete TINYINT(1) NOT NULL DEFAULT 0,
    enabled TINYINT(1) NOT NULL DEFAULT 1,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_ip_whitelist_cidr (cidr_or_ip),
    KEY idx_ip_whitelist_enabled (enabled)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS trash_items (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    original_path VARCHAR(1024) NOT NULL,
    trash_rel_path VARCHAR(1024) NOT NULL,
    file_name VARCHAR(255) NOT NULL,
    is_dir TINYINT(1) NOT NULL DEFAULT 0,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    deleted_by VARCHAR(64) NOT NULL DEFAULT '',
    deleted_role VARCHAR(32) NOT NULL DEFAULT 'guest',
    client_ip VARCHAR(64) NOT NULL DEFAULT '',
    deleted_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    expire_at DATETIME NOT NULL,
    meta_snapshot_json TEXT,
    KEY idx_trash_expire (expire_at),
    KEY idx_trash_deleted (deleted_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS audit_logs (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    client_ip VARCHAR(64) NOT NULL DEFAULT '',
    client_type VARCHAR(16) NOT NULL DEFAULT 'web',
    actor_name VARCHAR(64) NOT NULL DEFAULT '',
    actor_role VARCHAR(32) NOT NULL DEFAULT 'guest',
    action VARCHAR(64) NOT NULL,
    target_path VARCHAR(1024) NOT NULL DEFAULT '',
    extra_path VARCHAR(1024) NOT NULL DEFAULT '',
    size_bytes BIGINT NOT NULL DEFAULT 0,
    status VARCHAR(16) NOT NULL DEFAULT 'success',
    detail_json TEXT,
    KEY idx_audit_created (created_at),
    KEY idx_audit_action_created (action, created_at),
    KEY idx_audit_ip_created (client_ip, created_at),
    KEY idx_audit_actor_created (actor_name, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS dir_policies (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    path_prefix VARCHAR(512) NOT NULL,
    quota_bytes BIGINT NOT NULL DEFAULT 0,
    max_file_size_bytes BIGINT NOT NULL DEFAULT 0,
    ext_mode VARCHAR(16) NOT NULL DEFAULT 'none',
    ext_list_json TEXT,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_dir_policies_path (path_prefix(255))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS file_metadata (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    rel_path VARCHAR(1024) NOT NULL,
    note TEXT,
    updated_by VARCHAR(64) NOT NULL DEFAULT '',
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_file_meta_path (rel_path(255))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS tags (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    name VARCHAR(64) NOT NULL,
    color VARCHAR(16) NOT NULL DEFAULT '#2563eb',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_tags_name (name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS file_tag_links (
    file_meta_id BIGINT NOT NULL,
    tag_id BIGINT NOT NULL,
    PRIMARY KEY (file_meta_id, tag_id),
    KEY idx_file_tag_links_tag (tag_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS app_releases (
    id BIGINT AUTO_INCREMENT PRIMARY KEY,
    platform VARCHAR(16) NOT NULL DEFAULT 'android',
    version_code INT NOT NULL,
    version_name VARCHAR(32) NOT NULL,
    release_notes TEXT,
    apk_file_name VARCHAR(255) NOT NULL,
    apk_rel_path VARCHAR(512) NOT NULL,
    file_size_bytes BIGINT NOT NULL DEFAULT 0,
    sha256 CHAR(64) NOT NULL,
    force_update TINYINT(1) NOT NULL DEFAULT 0,
    enabled TINYINT(1) NOT NULL DEFAULT 1,
    uploaded_by VARCHAR(64) NOT NULL DEFAULT '',
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_app_releases_platform_code (platform, version_code),
    KEY idx_app_releases_lookup (platform, enabled, version_code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS system_settings (
    setting_key VARCHAR(64) NOT NULL PRIMARY KEY,
    setting_value TEXT NOT NULL,
    updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
