# Changelog

All notable changes to this project will be documented in this file.

## [1.0.0] - 2026-12-31

### Added
- **Architecture & Docs**: Complete system specification (`docs/DESIGN_SPEC.md`) and Synology Docker + MariaDB 10 deployment guide (`docs/SYNOLOGY_DEPLOY.md`).
- **Backend (`backend/`)**: Built on FileGator v8.2.1 (Go) with 1-to-1 per-feature API handlers under `backend/internal/ext/api/`:
  - Dual-client authentication (`auth_token_handler.go`) supporting Web Cookie and Android Bearer Token.
  - Directory-level 7-permission ACL matrix with longest-prefix matching (`admin_acl_handler.go`).
  - Global IP whitelist direct delete supporting single IP & CIDR with optional permanent delete (`admin_ip_whitelist_handler.go`).
  - Same-volume atomic recycle bin with scheduled expiration purge (`admin_trash_handler.go`).
  - Full audit trail with filtering and UTF-8 BOM CSV export (`admin_audit_log_handler.go`).
  - Upload preflight validation, conflict handling (`overwrite` / `rename` / `skip`), extension & file size policies, and folder/global capacity quotas (`upload_preflight_handler.go`, `quota_handler.go`, `admin_policy_handler.go`).
  - Admin-toggleable global duplicate filename check with private-directory redaction (`global_duplicate_check_handler.go`).
  - File notes & tags with ACL-filtered search (`file_tag_note_handler.go`, `file_search_handler.go`).
  - Self-hosted Android APK release management with SHA-256 verification (`app_release_handler.go`, `admin_app_release_handler.go`).
  - MariaDB / MySQL 11-table idempotent auto-migrations on startup.
- **Web Frontend (`frontend/`)**: Deep Chinese UI, dynamic ACL toolbar, text & image viewer (Office suite excluded), conflict & global duplicate modals, and 7-tab Admin Console.
- **Android Client (`android/`)**: Native Kotlin + Jetpack Compose app with manual IP/port configuration, isolated upgrade-safe DataStore persistence, LAN cleartext HTTP, daily file operations, text/image viewer, and in-app self-updater (`FileProvider` + SHA-256).
- **Deployment & CI (`deploy/`, `.github/workflows/`)**: Multi-arch Dockerfile (port `7700`, `PUID`/`PGID`), Synology `docker-compose.yml`, and GitHub Actions CI for Go, Docker, and Android APK.
