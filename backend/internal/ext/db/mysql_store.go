package db

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

type MySQLConfig struct {
	Host     string
	Port     string
	DBName   string
	User     string
	Password string
}

type MySQLStore struct {
	db *sql.DB
}

func NewMySQLStore(cfg MySQLConfig) (*MySQLStore, error) {
	if cfg.Port == "" {
		cfg.Port = "3306"
	}
	dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&parseTime=true&loc=Local&multiStatements=true",
		cfg.User, cfg.Password, cfg.Host, cfg.Port, cfg.DBName)
	conn, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, err
	}
	conn.SetMaxOpenConns(20)
	conn.SetMaxIdleConns(5)
	conn.SetConnMaxLifetime(30 * time.Minute)
	if err := conn.Ping(); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ping mariadb/mysql: %w", err)
	}
	return &MySQLStore{db: conn}, nil
}

func (s *MySQLStore) Close() error {
	if s.db == nil {
		return nil
	}
	return s.db.Close()
}

func (s *MySQLStore) Migrate(ctx context.Context) error {
	raw, err := migrationFS.ReadFile("migrations/001_init.sql")
	if err != nil {
		return fmt.Errorf("read migration 001: %w", err)
	}
	if _, err := s.db.ExecContext(ctx, string(raw)); err != nil {
		return fmt.Errorf("exec migration 001: %w", err)
	}
	_, err = s.db.ExecContext(ctx, `INSERT IGNORE INTO schema_migrations (version) VALUES ('001_init')`)
	return err
}

func (s *MySQLStore) UpsertUser(ctx context.Context, u User) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO users (username, password_hash, role, enabled) VALUES (?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE password_hash=VALUES(password_hash), role=VALUES(role), enabled=VALUES(enabled)`,
		u.Username, u.PasswordHash, u.Role, boolToInt(u.Enabled))
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	if id == 0 {
		existing, err := s.GetUserByUsername(ctx, u.Username)
		if err == nil {
			return existing.ID, nil
		}
	}
	return id, nil
}

func (s *MySQLStore) GetUserByUsername(ctx context.Context, username string) (*User, error) {
	var u User
	var en int
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, enabled, created_at, updated_at FROM users WHERE username = ?`,
		username).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &en, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Enabled = en != 0
	return &u, nil
}

func (s *MySQLStore) GetUserByID(ctx context.Context, id int64) (*User, error) {
	var u User
	var en int
	err := s.db.QueryRowContext(ctx,
		`SELECT id, username, password_hash, role, enabled, created_at, updated_at FROM users WHERE id = ?`,
		id).Scan(&u.ID, &u.Username, &u.PasswordHash, &u.Role, &en, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	u.Enabled = en != 0
	return &u, nil
}

func (s *MySQLStore) CreateToken(ctx context.Context, t UserToken) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO user_tokens (user_id, token_hash, client_type, device_name, expires_at) VALUES (?, ?, ?, ?, ?)`,
		t.UserID, t.TokenHash, t.ClientType, t.DeviceName, t.ExpiresAt)
	return err
}

func (s *MySQLStore) GetTokenByHash(ctx context.Context, hash string) (*UserToken, error) {
	var t UserToken
	err := s.db.QueryRowContext(ctx,
		`SELECT id, user_id, token_hash, client_type, device_name, expires_at, created_at, last_used_at
		 FROM user_tokens WHERE token_hash = ? AND expires_at > NOW()`,
		hash).Scan(&t.ID, &t.UserID, &t.TokenHash, &t.ClientType, &t.DeviceName, &t.ExpiresAt, &t.CreatedAt, &t.LastUsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE user_tokens SET last_used_at = NOW() WHERE id = ?`, t.ID)
	return &t, nil
}

func (s *MySQLStore) DeleteTokenByHash(ctx context.Context, hash string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM user_tokens WHERE token_hash = ?`, hash)
	return err
}

func (s *MySQLStore) ListACLRules(ctx context.Context) ([]ACLRule, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, subject_type, subject_id, path_prefix, can_read, can_download, can_upload, can_create, can_overwrite, can_rename, can_delete, priority, updated_at
		 FROM acl_rules ORDER BY path_prefix ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ACLRule
	for rows.Next() {
		var r ACLRule
		var cr, cd, cu, cc, co, crn, cdel int
		if err := rows.Scan(&r.ID, &r.SubjectType, &r.SubjectID, &r.PathPrefix, &cr, &cd, &cu, &cc, &co, &crn, &cdel, &r.Priority, &r.UpdatedAt); err != nil {
			return nil, err
		}
		r.CanRead, r.CanDownload, r.CanUpload, r.CanCreate, r.CanOverwrite, r.CanRename, r.CanDelete =
			cr != 0, cd != 0, cu != 0, cc != 0, co != 0, crn != 0, cdel != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpsertACLRule(ctx context.Context, r ACLRule) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO acl_rules (subject_type, subject_id, path_prefix, can_read, can_download, can_upload, can_create, can_overwrite, can_rename, can_delete, priority)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE
		   can_read=VALUES(can_read), can_download=VALUES(can_download), can_upload=VALUES(can_upload),
		   can_create=VALUES(can_create), can_overwrite=VALUES(can_overwrite), can_rename=VALUES(can_rename),
		   can_delete=VALUES(can_delete), priority=VALUES(priority)`,
		r.SubjectType, r.SubjectID, r.PathPrefix,
		boolToInt(r.CanRead), boolToInt(r.CanDownload), boolToInt(r.CanUpload),
		boolToInt(r.CanCreate), boolToInt(r.CanOverwrite), boolToInt(r.CanRename),
		boolToInt(r.CanDelete), r.Priority)
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, nil
}

func (s *MySQLStore) DeleteACLRule(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM acl_rules WHERE id = ?`, id)
	return err
}

func (s *MySQLStore) ListIPWhitelist(ctx context.Context) ([]IPWhitelistItem, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, cidr_or_ip, label, allow_permanent_delete, enabled, created_at, updated_at
		 FROM ip_whitelist ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IPWhitelistItem
	for rows.Next() {
		var it IPWhitelistItem
		var perm, en int
		if err := rows.Scan(&it.ID, &it.CIDROrIP, &it.Label, &perm, &en, &it.CreatedAt, &it.UpdatedAt); err != nil {
			return nil, err
		}
		it.AllowPermanentDelete = perm != 0
		it.Enabled = en != 0
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *MySQLStore) CreateIPWhitelist(ctx context.Context, item IPWhitelistItem) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO ip_whitelist (cidr_or_ip, label, allow_permanent_delete, enabled)
		 VALUES (?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE label=VALUES(label), allow_permanent_delete=VALUES(allow_permanent_delete), enabled=VALUES(enabled)`,
		item.CIDROrIP, item.Label, boolToInt(item.AllowPermanentDelete), boolToInt(item.Enabled))
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, nil
}

func (s *MySQLStore) UpdateIPWhitelist(ctx context.Context, item IPWhitelistItem) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE ip_whitelist SET cidr_or_ip=?, label=?, allow_permanent_delete=?, enabled=? WHERE id=?`,
		item.CIDROrIP, item.Label, boolToInt(item.AllowPermanentDelete), boolToInt(item.Enabled), item.ID)
	return err
}

func (s *MySQLStore) DeleteIPWhitelist(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM ip_whitelist WHERE id = ?`, id)
	return err
}

func (s *MySQLStore) CreateTrashItem(ctx context.Context, item TrashItem) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO trash_items (original_path, trash_rel_path, file_name, is_dir, size_bytes, deleted_by, deleted_role, client_ip, deleted_at, expire_at, meta_snapshot_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.OriginalPath, item.TrashRelPath, item.FileName, boolToInt(item.IsDir),
		item.SizeBytes, item.DeletedBy, item.DeletedRole, item.ClientIP, item.DeletedAt, item.ExpireAt, item.MetaSnapshotJSON)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *MySQLStore) ListTrashItems(ctx context.Context) ([]TrashItem, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, original_path, trash_rel_path, file_name, is_dir, size_bytes, deleted_by, deleted_role, client_ip, deleted_at, expire_at, COALESCE(meta_snapshot_json,'')
		 FROM trash_items ORDER BY deleted_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTrashRows(rows)
}

func (s *MySQLStore) GetTrashItem(ctx context.Context, id int64) (*TrashItem, error) {
	var it TrashItem
	var isDir int
	err := s.db.QueryRowContext(ctx,
		`SELECT id, original_path, trash_rel_path, file_name, is_dir, size_bytes, deleted_by, deleted_role, client_ip, deleted_at, expire_at, COALESCE(meta_snapshot_json,'')
		 FROM trash_items WHERE id = ?`, id).
		Scan(&it.ID, &it.OriginalPath, &it.TrashRelPath, &it.FileName, &isDir, &it.SizeBytes, &it.DeletedBy, &it.DeletedRole, &it.ClientIP, &it.DeletedAt, &it.ExpireAt, &it.MetaSnapshotJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	it.IsDir = isDir != 0
	return &it, nil
}

func (s *MySQLStore) DeleteTrashItem(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM trash_items WHERE id = ?`, id)
	return err
}

func (s *MySQLStore) ListExpiredTrashItems(ctx context.Context, now time.Time) ([]TrashItem, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, original_path, trash_rel_path, file_name, is_dir, size_bytes, deleted_by, deleted_role, client_ip, deleted_at, expire_at, COALESCE(meta_snapshot_json,'')
		 FROM trash_items WHERE expire_at <= ?`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanTrashRows(rows)
}

func scanTrashRows(rows *sql.Rows) ([]TrashItem, error) {
	var out []TrashItem
	for rows.Next() {
		var it TrashItem
		var isDir int
		if err := rows.Scan(&it.ID, &it.OriginalPath, &it.TrashRelPath, &it.FileName, &isDir, &it.SizeBytes, &it.DeletedBy, &it.DeletedRole, &it.ClientIP, &it.DeletedAt, &it.ExpireAt, &it.MetaSnapshotJSON); err != nil {
			return nil, err
		}
		it.IsDir = isDir != 0
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *MySQLStore) InsertAuditLog(ctx context.Context, l AuditLog) error {
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO audit_logs (created_at, client_ip, client_type, actor_name, actor_role, action, target_path, extra_path, size_bytes, status, detail_json)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.CreatedAt, l.ClientIP, l.ClientType, l.ActorName, l.ActorRole, l.Action, l.TargetPath, l.ExtraPath, l.SizeBytes, l.Status, l.DetailJSON)
	return err
}

func (s *MySQLStore) ListAuditLogs(ctx context.Context, f AuditFilter) ([]AuditLog, error) {
	var where []string
	var args []any
	if f.Action != "" {
		where = append(where, "action = ?")
		args = append(args, f.Action)
	}
	if f.ClientIP != "" {
		where = append(where, "client_ip LIKE ?")
		args = append(args, "%"+f.ClientIP+"%")
	}
	if f.ClientType != "" {
		where = append(where, "client_type = ?")
		args = append(args, f.ClientType)
	}
	if f.ActorName != "" {
		where = append(where, "actor_name LIKE ?")
		args = append(args, "%"+f.ActorName+"%")
	}
	if f.PathQuery != "" {
		where = append(where, "(target_path LIKE ? OR extra_path LIKE ?)")
		args = append(args, "%"+f.PathQuery+"%", "%"+f.PathQuery+"%")
	}
	if f.From != nil {
		where = append(where, "created_at >= ?")
		args = append(args, *f.From)
	}
	if f.To != nil {
		where = append(where, "created_at <= ?")
		args = append(args, *f.To)
	}
	q := `SELECT id, created_at, client_ip, client_type, actor_name, actor_role, action, target_path, extra_path, size_bytes, status, COALESCE(detail_json,'') FROM audit_logs`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY id DESC"
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	q += fmt.Sprintf(" LIMIT %d OFFSET %d", limit, max(0, f.Offset))

	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditLog
	for rows.Next() {
		var l AuditLog
		if err := rows.Scan(&l.ID, &l.CreatedAt, &l.ClientIP, &l.ClientType, &l.ActorName, &l.ActorRole, &l.Action, &l.TargetPath, &l.ExtraPath, &l.SizeBytes, &l.Status, &l.DetailJSON); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (s *MySQLStore) ListDirPolicies(ctx context.Context) ([]DirPolicy, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, path_prefix, quota_bytes, max_file_size_bytes, ext_mode, COALESCE(ext_list_json,'[]'), updated_at
		 FROM dir_policies ORDER BY path_prefix ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DirPolicy
	for rows.Next() {
		var p DirPolicy
		var raw string
		if err := rows.Scan(&p.ID, &p.PathPrefix, &p.QuotaBytes, &p.MaxFileSizeBytes, &p.ExtMode, &raw, &p.UpdatedAt); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &p.ExtList)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *MySQLStore) UpsertDirPolicy(ctx context.Context, p DirPolicy) (int64, error) {
	raw, _ := json.Marshal(p.ExtList)
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO dir_policies (path_prefix, quota_bytes, max_file_size_bytes, ext_mode, ext_list_json)
		 VALUES (?, ?, ?, ?, ?)
		 ON DUPLICATE KEY UPDATE quota_bytes=VALUES(quota_bytes), max_file_size_bytes=VALUES(max_file_size_bytes), ext_mode=VALUES(ext_mode), ext_list_json=VALUES(ext_list_json)`,
		p.PathPrefix, p.QuotaBytes, p.MaxFileSizeBytes, p.ExtMode, string(raw))
	if err != nil {
		return 0, err
	}
	id, _ := res.LastInsertId()
	return id, nil
}

func (s *MySQLStore) DeleteDirPolicy(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM dir_policies WHERE id = ?`, id)
	return err
}

func (s *MySQLStore) ListTags(ctx context.Context) ([]Tag, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name, color, created_at FROM tags ORDER BY name ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Tag
	for rows.Next() {
		var t Tag
		if err := rows.Scan(&t.ID, &t.Name, &t.Color, &t.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *MySQLStore) CreateTag(ctx context.Context, name, color string) (Tag, error) {
	if color == "" {
		color = "#2563eb"
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO tags (name, color) VALUES (?, ?) ON DUPLICATE KEY UPDATE color=VALUES(color)`,
		name, color)
	if err != nil {
		return Tag{}, err
	}
	var t Tag
	err = s.db.QueryRowContext(ctx, `SELECT id, name, color, created_at FROM tags WHERE name = ?`, name).
		Scan(&t.ID, &t.Name, &t.Color, &t.CreatedAt)
	return t, err
}

func (s *MySQLStore) UpsertFileMetadata(ctx context.Context, relPath, note string, tagIDs []int64, updatedBy string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx,
		`INSERT INTO file_metadata (rel_path, note, updated_by) VALUES (?, ?, ?)
		 ON DUPLICATE KEY UPDATE note=VALUES(note), updated_by=VALUES(updated_by)`,
		relPath, note, updatedBy)
	if err != nil {
		return err
	}
	var metaID int64
	if err := tx.QueryRowContext(ctx, `SELECT id FROM file_metadata WHERE rel_path = ?`, relPath).Scan(&metaID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM file_tag_links WHERE file_meta_id = ?`, metaID); err != nil {
		return err
	}
	for _, tid := range tagIDs {
		if _, err := tx.ExecContext(ctx, `INSERT IGNORE INTO file_tag_links (file_meta_id, tag_id) VALUES (?, ?)`, metaID, tid); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (s *MySQLStore) GetFileMetadataByPaths(ctx context.Context, relPaths []string) (map[string]FileMetadata, error) {
	all, err := s.ListAllFileMetadata(ctx)
	if err != nil {
		return nil, err
	}
	want := make(map[string]struct{}, len(relPaths))
	for _, p := range relPaths {
		want[p] = struct{}{}
	}
	out := make(map[string]FileMetadata)
	for _, m := range all {
		if _, ok := want[m.RelPath]; ok {
			out[m.RelPath] = m
		}
	}
	return out, nil
}

func (s *MySQLStore) ListAllFileMetadata(ctx context.Context) ([]FileMetadata, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, rel_path, COALESCE(note,''), updated_by, updated_at FROM file_metadata`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := make(map[int64]*FileMetadata)
	var order []int64
	for rows.Next() {
		var m FileMetadata
		if err := rows.Scan(&m.ID, &m.RelPath, &m.Note, &m.UpdatedBy, &m.UpdatedAt); err != nil {
			return nil, err
		}
		m.Tags = []Tag{}
		byID[m.ID] = &m
		order = append(order, m.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	tagRows, err := s.db.QueryContext(ctx,
		`SELECT l.file_meta_id, t.id, t.name, t.color, t.created_at
		 FROM file_tag_links l JOIN tags t ON l.tag_id = t.id`)
	if err != nil {
		return nil, err
	}
	defer tagRows.Close()
	for tagRows.Next() {
		var metaID int64
		var t Tag
		if err := tagRows.Scan(&metaID, &t.ID, &t.Name, &t.Color, &t.CreatedAt); err != nil {
			return nil, err
		}
		if m, ok := byID[metaID]; ok {
			m.Tags = append(m.Tags, t)
		}
	}
	out := make([]FileMetadata, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out, tagRows.Err()
}

func (s *MySQLStore) RenameFileMetadataPath(ctx context.Context, oldPath, newPath string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE file_metadata SET rel_path = ? WHERE rel_path = ?`, newPath, oldPath)
	return err
}

func (s *MySQLStore) DeleteFileMetadataByPath(ctx context.Context, relPath string) error {
	var metaID int64
	err := s.db.QueryRowContext(ctx, `SELECT id FROM file_metadata WHERE rel_path = ?`, relPath).Scan(&metaID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `DELETE FROM file_tag_links WHERE file_meta_id = ?`, metaID)
	_, err = s.db.ExecContext(ctx, `DELETE FROM file_metadata WHERE id = ?`, metaID)
	return err
}

func (s *MySQLStore) CreateAppRelease(ctx context.Context, r AppRelease) (int64, error) {
	res, err := s.db.ExecContext(ctx,
		`INSERT INTO app_releases (platform, version_code, version_name, release_notes, apk_file_name, apk_rel_path, file_size_bytes, sha256, force_update, enabled, uploaded_by)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.Platform, r.VersionCode, r.VersionName, r.ReleaseNotes, r.APKFileName, r.APKRelPath, r.FileSizeBytes, r.SHA256, boolToInt(r.ForceUpdate), boolToInt(r.Enabled), r.UploadedBy)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *MySQLStore) ListAppReleases(ctx context.Context, platform string) ([]AppRelease, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, platform, version_code, version_name, COALESCE(release_notes,''), apk_file_name, apk_rel_path, file_size_bytes, sha256, force_update, enabled, uploaded_by, created_at
		 FROM app_releases WHERE platform = ? ORDER BY version_code DESC`, platform)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AppRelease
	for rows.Next() {
		var r AppRelease
		var force, en int
		if err := rows.Scan(&r.ID, &r.Platform, &r.VersionCode, &r.VersionName, &r.ReleaseNotes, &r.APKFileName, &r.APKRelPath, &r.FileSizeBytes, &r.SHA256, &force, &en, &r.UploadedBy, &r.CreatedAt); err != nil {
			return nil, err
		}
		r.ForceUpdate = force != 0
		r.Enabled = en != 0
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *MySQLStore) GetAppRelease(ctx context.Context, id int64) (*AppRelease, error) {
	var r AppRelease
	var force, en int
	err := s.db.QueryRowContext(ctx,
		`SELECT id, platform, version_code, version_name, COALESCE(release_notes,''), apk_file_name, apk_rel_path, file_size_bytes, sha256, force_update, enabled, uploaded_by, created_at
		 FROM app_releases WHERE id = ?`, id).
		Scan(&r.ID, &r.Platform, &r.VersionCode, &r.VersionName, &r.ReleaseNotes, &r.APKFileName, &r.APKRelPath, &r.FileSizeBytes, &r.SHA256, &force, &en, &r.UploadedBy, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.ForceUpdate = force != 0
	r.Enabled = en != 0
	return &r, nil
}

func (s *MySQLStore) GetLatestEnabledAppRelease(ctx context.Context, platform string) (*AppRelease, error) {
	var r AppRelease
	var force, en int
	err := s.db.QueryRowContext(ctx,
		`SELECT id, platform, version_code, version_name, COALESCE(release_notes,''), apk_file_name, apk_rel_path, file_size_bytes, sha256, force_update, enabled, uploaded_by, created_at
		 FROM app_releases WHERE platform = ? AND enabled = 1 ORDER BY version_code DESC LIMIT 1`, platform).
		Scan(&r.ID, &r.Platform, &r.VersionCode, &r.VersionName, &r.ReleaseNotes, &r.APKFileName, &r.APKRelPath, &r.FileSizeBytes, &r.SHA256, &force, &en, &r.UploadedBy, &r.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	r.ForceUpdate = force != 0
	r.Enabled = en != 0
	return &r, nil
}

func (s *MySQLStore) UpdateAppRelease(ctx context.Context, r AppRelease) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE app_releases SET release_notes=?, force_update=?, enabled=? WHERE id=?`,
		r.ReleaseNotes, boolToInt(r.ForceUpdate), boolToInt(r.Enabled), r.ID)
	return err
}

func (s *MySQLStore) DeleteAppRelease(ctx context.Context, id int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM app_releases WHERE id = ?`, id)
	return err
}

func (s *MySQLStore) GetSettings(ctx context.Context) (SystemSettings, error) {
	out := DefaultSettings()
	rows, err := s.db.QueryContext(ctx, `SELECT setting_key, setting_value FROM system_settings`)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return out, err
		}
		switch k {
		case "site_title":
			if v != "" {
				out.SiteTitle = v
			}
		case "site_logo_url":
			out.SiteLogoURL = v
		case "trash_retention_days":
			if n, err := strconv.Atoi(v); err == nil && n > 0 {
				out.TrashRetentionDays = n
			}
		case "global_dup_filename_check_enabled":
			out.GlobalDupFilenameCheckEnabled = v == "true" || v == "1"
		}
	}
	return out, rows.Err()
}

func (s *MySQLStore) SaveSettings(ctx context.Context, cfg SystemSettings) error {
	kv := map[string]string{
		"site_title":                        cfg.SiteTitle,
		"site_logo_url":                     cfg.SiteLogoURL,
		"trash_retention_days":              strconv.Itoa(max(1, cfg.TrashRetentionDays)),
		"global_dup_filename_check_enabled": strconv.FormatBool(cfg.GlobalDupFilenameCheckEnabled),
	}
	for k, v := range kv {
		if _, err := s.db.ExecContext(ctx,
			`INSERT INTO system_settings (setting_key, setting_value) VALUES (?, ?)
			 ON DUPLICATE KEY UPDATE setting_value=VALUES(setting_value)`, k, v); err != nil {
			return err
		}
	}
	return nil
}

func DefaultSettings() SystemSettings {
	return SystemSettings{
		SiteTitle:                     "局域网文件共享系统",
		SiteLogoURL:                   "",
		TrashRetentionDays:            30,
		GlobalDupFilenameCheckEnabled: true,
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
