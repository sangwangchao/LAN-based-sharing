package handler

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/sangwangchao/LAN-based-sharing/backend/internal/store"
)

type loginRequest struct {
	Username   string `json:"username"`
	Password   string `json:"password"`
	ClientType string `json:"client_type"` // web | android
	DeviceName string `json:"device_name"`
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式错误")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	id := currentIdentity(r)
	if req.ClientType == "android" {
		id.ClientType = "android"
	}

	user, err := s.Store.GetUserByUsername(r.Context(), req.Username)
	if err != nil || !user.Enabled || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		s.Audit.Record(r.Context(), id, "login_failed", "", "", 0, "denied", map[string]string{"username": req.Username})
		writeError(w, http.StatusUnauthorized, "用户名或密码错误")
		return
	}

	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		writeError(w, http.StatusInternalServerError, "生成登录凭证失败")
		return
	}
	rawToken := hex.EncodeToString(rawBytes)
	clientType := "web"
	ttl := 7 * 24 * time.Hour
	if strings.ToLower(req.ClientType) == "android" || id.ClientType == "android" {
		clientType = "android"
		ttl = 30 * 24 * time.Hour
	}

	tok := store.UserToken{
		UserID:     user.ID,
		TokenHash:  sha256Hex(rawToken),
		ClientType: clientType,
		DeviceName: req.DeviceName,
		ExpiresAt:  time.Now().Add(ttl),
	}
	if err := s.Store.CreateToken(r.Context(), tok); err != nil {
		writeError(w, http.StatusInternalServerError, "保存会话失败")
		return
	}

	// Pure LAN HTTP direct access: Secure=false so LAN IP cookies always work cleanly
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    rawToken,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   false,
		MaxAge:   int(ttl.Seconds()),
	})

	id.UserID = user.ID
	id.Username = user.Username
	id.Role = user.Role
	id.ClientType = clientType
	s.Audit.Record(r.Context(), id, "login_success", "", "", 0, "success", map[string]string{"device": req.DeviceName})

	writeJSON(w, http.StatusOK, map[string]any{
		"token":      rawToken,
		"expires_at": tok.ExpiresAt,
		"user": map[string]any{
			"id":       user.ID,
			"username": user.Username,
			"role":     user.Role,
		},
	})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	id := currentIdentity(r)
	if raw := extractToken(r); raw != "" {
		_ = s.Store.DeleteTokenByHash(r.Context(), sha256Hex(raw))
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	s.Audit.Record(r.Context(), id, "logout", "", "", 0, "success", nil)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"identity": currentIdentity(r)})
}
