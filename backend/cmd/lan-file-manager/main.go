package main

import (
	"context"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/acl"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/api"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/apprelease"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/audit"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/db"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/dupcheck"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/ipwhitelist"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/metadata"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/quota"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/settings"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/trash"
	"github.com/sangwangchao/LAN-based-sharing/backend/internal/ext/uploadpolicy"
)

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func main() {
	ctx := context.Background()

	appPort := envOr("APP_PORT", "7700")
	repoRoot := envOr("REPO_ROOT", "./data/repository")
	releasesDir := envOr("RELEASES_DIR", "./data/releases")
	customDir := envOr("CUSTOM_DIR", "./data/custom")
	frontendDir := envOr("FRONTEND_DIR", "")

	for _, dir := range []string{repoRoot, releasesDir, customDir} {
		if err := os.MkdirAll(dir, 0o775); err != nil {
			log.Fatalf("create dir %s: %v", dir, err)
		}
	}

	// Database initialization: defaults to MariaDB/MySQL when DB_HOST is set, or MemoryStore for local dev.
	var store db.Store
	var err error
	dbDriver := envOr("DB_DRIVER", "mysql")
	if dbDriver == "memory" || os.Getenv("DB_HOST") == "" {
		log.Printf("[db] DB_HOST not set or DB_DRIVER=memory; starting with in-memory store (dev mode)")
		store = db.NewMemoryStore()
	} else {
		store, err = db.NewMySQLStore(db.MySQLConfig{
			Host:     os.Getenv("DB_HOST"),
			Port:     envOr("DB_PORT", "3306"),
			DBName:   envOr("DB_NAME", "lan_fileshare"),
			User:     envOr("DB_USER", "fileshare"),
			Password: os.Getenv("DB_PASSWORD"),
		})
		if err != nil {
			log.Fatalf("connect mariadb/mysql: %v", err)
		}
		log.Printf("[db] connected to MariaDB/MySQL %s:%s/%s", os.Getenv("DB_HOST"), envOr("DB_PORT", "3306"), envOr("DB_NAME", "lan_fileshare"))
	}
	defer store.Close()

	if envOr("AUTO_MIGRATE", "true") == "true" {
		if err := store.Migrate(ctx); err != nil {
			log.Fatalf("database migration failed: %v", err)
		}
		log.Printf("[db] schema migrations verified")
	}

	// Seed default admin user if absent
	adminUser := envOr("ADMIN_USERNAME", "admin")
	adminPass := envOr("ADMIN_PASSWORD", "ChangeMeStrongPass123!")
	if _, err := store.GetUserByUsername(ctx, adminUser); err == db.ErrNotFound {
		hash, err := bcrypt.GenerateFromPassword([]byte(adminPass), bcrypt.DefaultCost)
		if err != nil {
			log.Fatalf("hash admin password: %v", err)
		}
		if _, err := store.UpsertUser(ctx, db.User{
			Username:     adminUser,
			PasswordHash: string(hash),
			Role:         "admin",
			Enabled:      true,
		}); err != nil {
			log.Fatalf("seed admin user: %v", err)
		}
		log.Printf("[auth] initialized default admin account: %s", adminUser)
	}

	// Seed initial trash retention days if configured
	if daysStr := os.Getenv("TRASH_RETENTION_DAYS"); daysStr != "" {
		if days, err := strconv.Atoi(daysStr); err == nil && days > 0 {
			cur, _ := store.GetSettings(ctx)
			cur.TrashRetentionDays = days
			_ = store.SaveSettings(ctx, cur)
		}
	}

	// Seed default guest ACL on "/" (read + download) if no ACL rules exist yet
	if rules, err := store.ListACLRules(ctx); err == nil && len(rules) == 0 {
		_, _ = store.UpsertACLRule(ctx, db.ACLRule{
			SubjectType: "guest",
			SubjectID:   "*",
			PathPrefix:  "/",
			CanRead:     true,
			CanDownload: true,
			CanUpload:   false,
			CanCreate:   false,
			CanDelete:   false,
		})
	}

	aclSvc := acl.NewService(store)
	wlSvc := ipwhitelist.NewService(store)
	if initWL := os.Getenv("IP_WHITELIST_INIT"); initWL != "" {
		_ = wlSvc.SeedFromEnv(ctx, initWL)
	} else {
		_ = wlSvc.Reload(ctx)
	}
	dupSvc := dupcheck.NewService(repoRoot, aclSvc)
	if n, err := dupSvc.Rebuild(); err == nil {
		log.Printf("[dupcheck] indexed %d files", n)
	}
	trashSvc := trash.NewService(repoRoot, store)
	auditSvc := audit.NewService(store)
	policySvc := uploadpolicy.NewService(store)
	quotaSvc := quota.NewService(repoRoot, store)
	metaSvc := metadata.NewService(repoRoot, store, aclSvc)
	releaseSvc := apprelease.NewService(releasesDir, store)
	settingsSvc := settings.NewService(store)

	// Background schedulers: hourly trash expiration purge & 10-min dupcheck SMB sync
	go func() {
		trashTicker := time.NewTicker(1 * time.Hour)
		dupTicker := time.NewTicker(10 * time.Minute)
		defer trashTicker.Stop()
		defer dupTicker.Stop()
		for {
			select {
			case <-trashTicker.C:
				if purged, err := trashSvc.PurgeExpired(context.Background()); err == nil {
					for _, it := range purged {
						auditSvc.Record(context.Background(), acl.Identity{Role: "system", ClientIP: "127.0.0.1"}, "trash_auto_purge", it.OriginalPath, "", it.SizeBytes, "success", nil)
					}
				}
			case <-dupTicker.C:
				_, _ = dupSvc.Rebuild()
			}
		}
	}()

	var webFS fs.FS
	if frontendDir != "" {
		webFS = os.DirFS(frontendDir)
	} else if _, err := os.Stat("./web_dist/index.html"); err == nil {
		webFS = os.DirFS("./web_dist")
	} else if _, err := os.Stat("../frontend/index.html"); err == nil {
		webFS = os.DirFS(filepath.Clean("../frontend"))
	}

	srv := &api.Server{
		RepoRoot:     repoRoot,
		CustomDir:    customDir,
		Store:        store,
		ACL:          aclSvc,
		Whitelist:    wlSvc,
		DupCheck:     dupSvc,
		Trash:        trashSvc,
		Audit:        auditSvc,
		UploadPolicy: policySvc,
		Quota:        quotaSvc,
		Metadata:     metaSvc,
		AppRelease:   releaseSvc,
		Settings:     settingsSvc,
		WebFS:        webFS,
	}

	addr := fmt.Sprintf(":%s", appPort)
	log.Printf("[server] LAN File Manager (based on FileGator v8.2.1) listening on http://0.0.0.0%s", addr)
	if err := http.ListenAndServe(addr, srv.Handler()); err != nil {
		log.Fatalf("http server error: %v", err)
	}
}
