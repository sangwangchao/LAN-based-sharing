package db

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
)

// MemoryStore implements Store in memory for unit/integration tests and standalone demo runs.
type MemoryStore struct {
	mu           sync.RWMutex
	nextID       int64
	users        map[int64]User
	tokens       map[string]UserToken
	acls         map[int64]ACLRule
	whitelist    map[int64]IPWhitelistItem
	trash        map[int64]TrashItem
	audits       []AuditLog
	policies     map[int64]DirPolicy
	tags         map[int64]Tag
	fileMeta     map[string]FileMetadata
	releases     map[int64]AppRelease
	settings     SystemSettings
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		nextID:    1,
		users:     make(map[int64]User),
		tokens:    make(map[string]UserToken),
		acls:      make(map[int64]ACLRule),
		whitelist: make(map[int64]IPWhitelistItem),
		trash:     make(map[int64]TrashItem),
		policies:  make(map[int64]DirPolicy),
		tags:      make(map[int64]Tag),
		fileMeta:  make(map[string]FileMetadata),
		releases:  make(map[int64]AppRelease),
		settings:  DefaultSettings(),
	}
}

func (m *MemoryStore) id() int64 {
	id := m.nextID
	m.nextID++
	return id
}

func (m *MemoryStore) Close() error                 { return nil }
func (m *MemoryStore) Migrate(context.Context) error { return nil }

func (m *MemoryStore) UpsertUser(_ context.Context, u User) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for id, ex := range m.users {
		if ex.Username == u.Username {
			ex.PasswordHash = u.PasswordHash
			ex.Role = u.Role
			ex.Enabled = u.Enabled
			ex.UpdatedAt = now
			m.users[id] = ex
			return id, nil
		}
	}
	u.ID = m.id()
	u.CreatedAt = now
	u.UpdatedAt = now
	m.users[u.ID] = u
	return u.ID, nil
}

func (m *MemoryStore) GetUserByUsername(_ context.Context, username string) (*User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, u := range m.users {
		if u.Username == username {
			cp := u
			return &cp, nil
		}
	}
	return nil, ErrNotFound
}

func (m *MemoryStore) GetUserByID(_ context.Context, id int64) (*User, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	u, ok := m.users[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := u
	return &cp, nil
}

func (m *MemoryStore) CreateToken(_ context.Context, t UserToken) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t.ID = m.id()
	t.CreatedAt = time.Now()
	t.LastUsedAt = t.CreatedAt
	m.tokens[t.TokenHash] = t
	return nil
}

func (m *MemoryStore) GetTokenByHash(_ context.Context, hash string) (*UserToken, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tokens[hash]
	if !ok || time.Now().After(t.ExpiresAt) {
		return nil, ErrNotFound
	}
	t.LastUsedAt = time.Now()
	m.tokens[hash] = t
	cp := t
	return &cp, nil
}

func (m *MemoryStore) DeleteTokenByHash(_ context.Context, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.tokens, hash)
	return nil
}

func (m *MemoryStore) ListACLRules(_ context.Context) ([]ACLRule, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]ACLRule, 0, len(m.acls))
	for _, r := range m.acls {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PathPrefix < out[j].PathPrefix })
	return out, nil
}

func (m *MemoryStore) UpsertACLRule(_ context.Context, r ACLRule) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r.UpdatedAt = time.Now()
	for id, ex := range m.acls {
		if ex.SubjectType == r.SubjectType && ex.SubjectID == r.SubjectID && ex.PathPrefix == r.PathPrefix {
			r.ID = id
			m.acls[id] = r
			return id, nil
		}
	}
	r.ID = m.id()
	m.acls[r.ID] = r
	return r.ID, nil
}

func (m *MemoryStore) DeleteACLRule(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.acls, id)
	return nil
}

func (m *MemoryStore) ListIPWhitelist(_ context.Context) ([]IPWhitelistItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]IPWhitelistItem, 0, len(m.whitelist))
	for _, it := range m.whitelist {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	return out, nil
}

func (m *MemoryStore) CreateIPWhitelist(_ context.Context, item IPWhitelistItem) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	for id, ex := range m.whitelist {
		if ex.CIDROrIP == item.CIDROrIP {
			item.ID = id
			item.CreatedAt = ex.CreatedAt
			item.UpdatedAt = now
			m.whitelist[id] = item
			return id, nil
		}
	}
	item.ID = m.id()
	item.CreatedAt = now
	item.UpdatedAt = now
	m.whitelist[item.ID] = item
	return item.ID, nil
}

func (m *MemoryStore) UpdateIPWhitelist(_ context.Context, item IPWhitelistItem) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ex, ok := m.whitelist[item.ID]
	if !ok {
		return ErrNotFound
	}
	item.CreatedAt = ex.CreatedAt
	item.UpdatedAt = time.Now()
	m.whitelist[item.ID] = item
	return nil
}

func (m *MemoryStore) DeleteIPWhitelist(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.whitelist, id)
	return nil
}

func (m *MemoryStore) CreateTrashItem(_ context.Context, item TrashItem) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	item.ID = m.id()
	m.trash[item.ID] = item
	return item.ID, nil
}

func (m *MemoryStore) ListTrashItems(_ context.Context) ([]TrashItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]TrashItem, 0, len(m.trash))
	for _, it := range m.trash {
		out = append(out, it)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].DeletedAt.After(out[j].DeletedAt) })
	return out, nil
}

func (m *MemoryStore) GetTrashItem(_ context.Context, id int64) (*TrashItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	it, ok := m.trash[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := it
	return &cp, nil
}

func (m *MemoryStore) DeleteTrashItem(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.trash, id)
	return nil
}

func (m *MemoryStore) ListExpiredTrashItems(_ context.Context, now time.Time) ([]TrashItem, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []TrashItem
	for _, it := range m.trash {
		if !it.ExpireAt.After(now) {
			out = append(out, it)
		}
	}
	return out, nil
}

func (m *MemoryStore) InsertAuditLog(_ context.Context, l AuditLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	l.ID = m.id()
	if l.CreatedAt.IsZero() {
		l.CreatedAt = time.Now()
	}
	m.audits = append(m.audits, l)
	return nil
}

func (m *MemoryStore) ListAuditLogs(_ context.Context, f AuditFilter) ([]AuditLog, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var filtered []AuditLog
	for i := len(m.audits) - 1; i >= 0; i-- {
		l := m.audits[i]
		if f.Action != "" && l.Action != f.Action {
			continue
		}
		if f.ClientIP != "" && !strings.Contains(l.ClientIP, f.ClientIP) {
			continue
		}
		if f.ClientType != "" && l.ClientType != f.ClientType {
			continue
		}
		if f.ActorName != "" && !strings.Contains(l.ActorName, f.ActorName) {
			continue
		}
		if f.PathQuery != "" && !strings.Contains(l.TargetPath, f.PathQuery) && !strings.Contains(l.ExtraPath, f.PathQuery) {
			continue
		}
		if f.From != nil && l.CreatedAt.Before(*f.From) {
			continue
		}
		if f.To != nil && l.CreatedAt.After(*f.To) {
			continue
		}
		filtered = append(filtered, l)
	}
	offset := max(0, f.Offset)
	if offset >= len(filtered) {
		return []AuditLog{}, nil
	}
	limit := f.Limit
	if limit <= 0 || limit > 1000 {
		limit = 100
	}
	end := min(len(filtered), offset+limit)
	return filtered[offset:end], nil
}

func (m *MemoryStore) ListDirPolicies(_ context.Context) ([]DirPolicy, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]DirPolicy, 0, len(m.policies))
	for _, p := range m.policies {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PathPrefix < out[j].PathPrefix })
	return out, nil
}

func (m *MemoryStore) UpsertDirPolicy(_ context.Context, p DirPolicy) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p.UpdatedAt = time.Now()
	for id, ex := range m.policies {
		if ex.PathPrefix == p.PathPrefix {
			p.ID = id
			m.policies[id] = p
			return id, nil
		}
	}
	p.ID = m.id()
	m.policies[p.ID] = p
	return p.ID, nil
}

func (m *MemoryStore) DeleteDirPolicy(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.policies, id)
	return nil
}

func (m *MemoryStore) ListTags(_ context.Context) ([]Tag, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]Tag, 0, len(m.tags))
	for _, t := range m.tags {
		out = append(out, t)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (m *MemoryStore) CreateTag(_ context.Context, name, color string) (Tag, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if color == "" {
		color = "#2563eb"
	}
	for id, ex := range m.tags {
		if ex.Name == name {
			ex.Color = color
			m.tags[id] = ex
			return ex, nil
		}
	}
	t := Tag{ID: m.id(), Name: name, Color: color, CreatedAt: time.Now()}
	m.tags[t.ID] = t
	return t, nil
}

func (m *MemoryStore) UpsertFileMetadata(_ context.Context, relPath, note string, tagIDs []int64, updatedBy string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	var resolved []Tag
	for _, tid := range tagIDs {
		if t, ok := m.tags[tid]; ok {
			resolved = append(resolved, t)
		}
	}
	ex := m.fileMeta[relPath]
	if ex.ID == 0 {
		ex.ID = m.id()
	}
	ex.RelPath = relPath
	ex.Note = note
	ex.Tags = resolved
	ex.UpdatedBy = updatedBy
	ex.UpdatedAt = time.Now()
	m.fileMeta[relPath] = ex
	return nil
}

func (m *MemoryStore) GetFileMetadataByPaths(_ context.Context, relPaths []string) (map[string]FileMetadata, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make(map[string]FileMetadata)
	for _, p := range relPaths {
		if fm, ok := m.fileMeta[p]; ok {
			out[p] = fm
		}
	}
	return out, nil
}

func (m *MemoryStore) ListAllFileMetadata(_ context.Context) ([]FileMetadata, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]FileMetadata, 0, len(m.fileMeta))
	for _, fm := range m.fileMeta {
		out = append(out, fm)
	}
	return out, nil
}

func (m *MemoryStore) RenameFileMetadataPath(_ context.Context, oldPath, newPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if fm, ok := m.fileMeta[oldPath]; ok {
		delete(m.fileMeta, oldPath)
		fm.RelPath = newPath
		m.fileMeta[newPath] = fm
	}
	return nil
}

func (m *MemoryStore) DeleteFileMetadataByPath(_ context.Context, relPath string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.fileMeta, relPath)
	return nil
}

func (m *MemoryStore) CreateAppRelease(_ context.Context, r AppRelease) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r.ID = m.id()
	r.CreatedAt = time.Now()
	m.releases[r.ID] = r
	return r.ID, nil
}

func (m *MemoryStore) ListAppReleases(_ context.Context, platform string) ([]AppRelease, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var out []AppRelease
	for _, r := range m.releases {
		if r.Platform == platform {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VersionCode > out[j].VersionCode })
	return out, nil
}

func (m *MemoryStore) GetAppRelease(_ context.Context, id int64) (*AppRelease, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	r, ok := m.releases[id]
	if !ok {
		return nil, ErrNotFound
	}
	cp := r
	return &cp, nil
}

func (m *MemoryStore) GetLatestEnabledAppRelease(_ context.Context, platform string) (*AppRelease, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	var best *AppRelease
	for _, r := range m.releases {
		if r.Platform == platform && r.Enabled {
			if best == nil || r.VersionCode > best.VersionCode {
				cp := r
				best = &cp
			}
		}
	}
	if best == nil {
		return nil, ErrNotFound
	}
	return best, nil
}

func (m *MemoryStore) UpdateAppRelease(_ context.Context, r AppRelease) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	ex, ok := m.releases[r.ID]
	if !ok {
		return ErrNotFound
	}
	ex.ReleaseNotes = r.ReleaseNotes
	ex.ForceUpdate = r.ForceUpdate
	ex.Enabled = r.Enabled
	m.releases[r.ID] = ex
	return nil
}

func (m *MemoryStore) DeleteAppRelease(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.releases, id)
	return nil
}

func (m *MemoryStore) GetSettings(_ context.Context) (SystemSettings, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.settings, nil
}

func (m *MemoryStore) SaveSettings(_ context.Context, s SystemSettings) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.settings = s
	return nil
}
