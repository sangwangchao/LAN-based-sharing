package handler_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"lan-file-manager/internal/acl"
	"lan-file-manager/internal/audit"
	"lan-file-manager/internal/dupcheck"
	"lan-file-manager/internal/handler"
	"lan-file-manager/internal/metadata"
	"lan-file-manager/internal/policy"
	"lan-file-manager/internal/quota"
	"lan-file-manager/internal/release"
	"lan-file-manager/internal/settings"
	"lan-file-manager/internal/store"
	"lan-file-manager/internal/trash"
	"lan-file-manager/internal/whitelist"
)

func setupTestServer(t *testing.T) (*handler.Server, http.Handler, string) {
	t.Helper()
	tmp := t.TempDir()
	repoRoot := filepath.Join(tmp, "repo")
	releasesDir := filepath.Join(tmp, "releases")
	_ = os.MkdirAll(filepath.Join(repoRoot, "public"), 0o775)
	_ = os.MkdirAll(filepath.Join(repoRoot, "dropzone"), 0o775)
	_ = os.MkdirAll(filepath.Join(repoRoot, "private"), 0o775)
	_ = os.MkdirAll(releasesDir, 0o775)

	_ = os.WriteFile(filepath.Join(repoRoot, "public", "readme.txt"), []byte("hello public"), 0o664)
	_ = os.WriteFile(filepath.Join(repoRoot, "private", "secret.txt"), []byte("top secret"), 0o664)

	st := store.NewMemory()
	ctx := context.Background()
	hash, _ := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.MinCost)
	_, _ = st.UpsertUser(ctx, store.User{Username: "admin", PasswordHash: string(hash), Role: "admin", Enabled: true})

	// ACL rules: / deny, /public read+download, /dropzone read+download+upload+create (no delete, no overwrite)
	_, _ = st.UpsertACLRule(ctx, store.ACLRule{SubjectType: "guest", SubjectID: "*", PathPrefix: "/", CanRead: false})
	_, _ = st.UpsertACLRule(ctx, store.ACLRule{SubjectType: "guest", SubjectID: "*", PathPrefix: "/public", CanRead: true, CanDownload: true})
	_, _ = st.UpsertACLRule(ctx, store.ACLRule{SubjectType: "guest", SubjectID: "*", PathPrefix: "/dropzone", CanRead: true, CanDownload: true, CanUpload: true, CanCreate: true})

	aclSvc := acl.New(st)
	wlSvc := whitelist.New(st)
	dupSvc := dupcheck.New(repoRoot, aclSvc)
	_, _ = dupSvc.Rebuild()

	srv := &handler.Server{
		RepoRoot:     repoRoot,
		Store:        st,
		ACL:          aclSvc,
		Whitelist:    wlSvc,
		DupCheck:     dupSvc,
		Trash:        trash.New(repoRoot, st),
		Audit:        audit.New(st),
		UploadPolicy: policy.New(st),
		Quota:        quota.New(repoRoot, st),
		Metadata:     metadata.New(repoRoot, st, aclSvc),
		AppRelease:   release.New(releasesDir, st),
		Settings:     settings.New(st),
	}
	return srv, srv.Handler(), repoRoot
}

func doJSONReq(h http.Handler, method, url, remoteIP, token string, body any) *httptest.ResponseRecorder {
	var rdr io.Reader
	if body != nil {
		raw, _ := json.Marshal(body)
		rdr = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, url, rdr)
	req.RemoteAddr = remoteIP + ":54321"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func loginAdmin(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := doJSONReq(h, "POST", "/api/ext/auth/login", "192.168.1.10", "", map[string]string{
		"username": "admin", "password": "admin123", "client_type": "android",
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("admin login failed: %d %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Token string `json:"token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	if resp.Token == "" {
		t.Fatal("expected bearer token")
	}
	return resp.Token
}

func TestACLAndIPWhitelistDirectDelete(t *testing.T) {
	_, h, repoRoot := setupTestServer(t)
	adminTok := loginAdmin(t, h)

	// Guest cannot see /private when listing /
	rec := doJSONReq(h, "GET", "/api/files/list?path=/", "192.168.1.99", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("guest list / failed: %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "private") {
		t.Fatalf("private dir must be hidden from guest: %s", rec.Body.String())
	}

	// Normal guest cannot delete /public/readme.txt
	rec = doJSONReq(h, "POST", "/api/files/delete", "192.168.1.99", "", map[string]any{"path": "/public/readme.txt"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for guest delete, got %d", rec.Code)
	}

	// Admin adds 192.168.1.50 to IP whitelist (allow_permanent_delete=false) and 192.168.1.88 (allow_permanent_delete=true)
	_ = doJSONReq(h, "POST", "/api/ext/admin/ip-whitelist", "192.168.1.10", adminTok, map[string]any{
		"cidr_or_ip": "192.168.1.50", "label": "办公机A", "enabled": true, "allow_permanent_delete": false,
	})
	_ = doJSONReq(h, "POST", "/api/ext/admin/ip-whitelist", "192.168.1.10", adminTok, map[string]any{
		"cidr_or_ip": "192.168.1.88", "label": "主管机B", "enabled": true, "allow_permanent_delete": true,
	})

	// Whitelist IP 192.168.1.50 STILL cannot delete /private/secret.txt (private dir!)
	rec = doJSONReq(h, "POST", "/api/files/delete", "192.168.1.50", "", map[string]any{"path": "/private/secret.txt"})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("whitelist IP must NOT delete private dir, got %d", rec.Code)
	}

	// Whitelist IP 192.168.1.50 cannot permanent-delete
	rec = doJSONReq(h, "POST", "/api/files/delete", "192.168.1.50", "", map[string]any{"path": "/public/readme.txt", "permanent": true})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for permanent delete when disabled, got %d", rec.Code)
	}

	// Whitelist IP 192.168.1.50 CAN delete /public/readme.txt -> moves to trash
	rec = doJSONReq(h, "POST", "/api/files/delete", "192.168.1.50", "", map[string]any{"path": "/public/readme.txt", "permanent": false})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for whitelist delete to trash, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(repoRoot, "public", "readme.txt")); !os.IsNotExist(err) {
		t.Fatal("expected file moved to trash")
	}

	// Admin restores from trash
	trashRec := doJSONReq(h, "GET", "/api/ext/admin/trash", "192.168.1.10", adminTok, nil)
	var trashList struct {
		Items []store.TrashItem `json:"items"`
	}
	_ = json.Unmarshal(trashRec.Body.Bytes(), &trashList)
	if len(trashList.Items) != 1 {
		t.Fatalf("expected 1 trash item, got %d", len(trashList.Items))
	}
	rec = doJSONReq(h, "POST", fmt.Sprintf("/api/ext/admin/trash/%d/restore", trashList.Items[0].ID), "192.168.1.10", adminTok, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("restore failed: %d %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(repoRoot, "public", "readme.txt")); err != nil {
		t.Fatal("expected file restored")
	}

	// Whitelist IP 192.168.1.88 CAN permanent-delete /public/readme.txt
	rec = doJSONReq(h, "POST", "/api/files/delete", "192.168.1.88", "", map[string]any{"path": "/public/readme.txt", "permanent": true})
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for whitelist permanent delete, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(repoRoot, "public", "readme.txt")); !os.IsNotExist(err) {
		t.Fatal("expected file permanently deleted")
	}
}

func TestGlobalDuplicateCheckRedactionAndToggle(t *testing.T) {
	_, h, _ := setupTestServer(t)
	adminTok := loginAdmin(t, h)

	// Guest checks "readme.txt" (exists in /public -> visible) and "secret.txt" (exists in /private -> redacted!)
	rec := doJSONReq(h, "POST", "/api/ext/upload-preflight", "192.168.1.99", "", map[string]any{
		"dir_path": "/dropzone",
		"files": []map[string]any{
			{"name": "readme.txt", "size": 100},
			{"name": "secret.txt", "size": 100},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("preflight failed: %d %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	if !strings.Contains(body, "/public/readme.txt") {
		t.Fatalf("expected visible duplicate path /public/readme.txt, got: %s", body)
	}
	if strings.Contains(body, "/private/secret.txt") {
		t.Fatalf("MUST NOT leak private path in global duplicate check: %s", body)
	}
	if !strings.Contains(body, `"restricted_match_count":1`) {
		t.Fatalf("expected restricted_match_count=1 for private duplicate: %s", body)
	}

	// Admin disables global_dup_filename_check_enabled
	_ = doJSONReq(h, "PUT", "/api/ext/admin/settings", "192.168.1.10", adminTok, map[string]any{
		"site_title":                        "局域网共享",
		"trash_retention_days":              30,
		"global_dup_filename_check_enabled": false,
	})
	rec = doJSONReq(h, "POST", "/api/ext/global-duplicate-check", "192.168.1.99", "", map[string]string{"filename": "readme.txt"})
	if !strings.Contains(rec.Body.String(), `"has_duplicate":false`) {
		t.Fatalf("expected duplicate check disabled, got: %s", rec.Body.String())
	}
}

func TestAndroidAPKReleaseAndAuditCSV(t *testing.T) {
	_, h, _ := setupTestServer(t)
	adminTok := loginAdmin(t, h)

	// Upload dummy APK
	apkBytes := []byte("PK\x03\x04dummy-android-apk-binary-content")
	expectedHash := sha256.Sum256(apkBytes)
	expectedHex := hex.EncodeToString(expectedHash[:])

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("version_code", "10002")
	_ = mw.WriteField("version_name", "1.0.1")
	_ = mw.WriteField("release_notes", "修复问题并优化上传")
	_ = mw.WriteField("force_update", "true")
	_ = mw.WriteField("enabled", "true")
	fw, _ := mw.CreateFormFile("apk", "app-release.apk")
	_, _ = fw.Write(apkBytes)
	_ = mw.Close()

	req := httptest.NewRequest("POST", "/api/ext/admin/app-releases", &buf)
	req.RemoteAddr = "192.168.1.10:12345"
	req.Header.Set("Authorization", "Bearer "+adminTok)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("publish apk failed: %d %s", rec.Code, rec.Body.String())
	}

	// Android client checks latest version without logging in
	latestRec := doJSONReq(h, "GET", "/api/ext/app/android/latest", "192.168.1.77", "", nil)
	if latestRec.Code != http.StatusOK {
		t.Fatalf("latest check failed: %d", latestRec.Code)
	}
	if !strings.Contains(latestRec.Body.String(), expectedHex) || !strings.Contains(latestRec.Body.String(), `"force_update":true`) {
		t.Fatalf("unexpected latest payload: %s", latestRec.Body.String())
	}

	// Audit CSV export starts with UTF-8 BOM
	csvRec := doJSONReq(h, "GET", "/api/ext/admin/audit-logs/export.csv", "192.168.1.10", adminTok, nil)
	if csvRec.Code != http.StatusOK {
		t.Fatalf("csv export failed: %d", csvRec.Code)
	}
	if !bytes.HasPrefix(csvRec.Body.Bytes(), []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("expected UTF-8 BOM prefix on exported CSV")
	}
}

func TestWebGuestUploadAndConflictHandling(t *testing.T) {
	_, h, repoRoot := setupTestServer(t)

	uploadMultipart := func(dir, name, content, conflict string) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		_ = mw.WriteField("path", dir)
		_ = mw.WriteField("conflict", conflict)
		fw, _ := mw.CreateFormFile("file", name)
		_, _ = fw.Write([]byte(content))
		_ = mw.Close()
		req := httptest.NewRequest("POST", "/api/files/upload", &buf)
		req.RemoteAddr = "192.168.1.99:55555"
		req.Header.Set("Content-Type", mw.FormDataContentType())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}

	// Guest uploads a new file into /dropzone -> succeeds
	rec := uploadMultipart("/dropzone", "demo.txt", "first version", "normal")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on guest upload, got %d: %s", rec.Code, rec.Body.String())
	}

	// Guest tries to overwrite without CanOverwrite -> 403 Forbidden
	rec = uploadMultipart("/dropzone", "demo.txt", "overwrite attempt", "overwrite")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on guest overwrite without permission, got %d", rec.Code)
	}

	// Guest uploads same name with rename -> saved as "demo (1).txt"
	rec = uploadMultipart("/dropzone", "demo.txt", "second copy", "rename")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "demo (1).txt") {
		t.Fatalf("expected auto-renamed file demo (1).txt, got %d: %s", rec.Code, rec.Body.String())
	}
	if _, err := os.Stat(filepath.Join(repoRoot, "dropzone", "demo (1).txt")); err != nil {
		t.Fatalf("expected demo (1).txt on disk: %v", err)
	}
}
