package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const CookieName = "wepaper_session"

// Manager handles stateless HMAC-SHA256 admin sessions so multiple backend
// replicas can verify cookies without shared sticky memory.
type Manager struct {
	secret        []byte
	adminPassword string
	trustProxy    bool
}

func NewManager(secret, adminPassword string, trustProxy bool) *Manager {
	return &Manager{
		secret:        []byte(secret),
		adminPassword: adminPassword,
		trustProxy:    trustProxy,
	}
}

func (m *Manager) VerifyPassword(password string) bool {
	return subtle.ConstantTimeCompare([]byte(password), []byte(m.adminPassword)) == 1
}

func (m *Manager) IssueToken(ttl time.Duration) string {
	exp := time.Now().Add(ttl).Unix()
	payload := fmt.Sprintf("admin.%d", exp)
	sig := m.sign(payload)
	return base64.RawURLEncoding.EncodeToString([]byte(payload + "." + sig))
}

func (m *Manager) ValidateToken(token string) bool {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return false
	}
	parts := strings.Split(string(raw), ".")
	if len(parts) != 3 || parts[0] != "admin" {
		return false
	}
	exp, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || time.Now().Unix() > exp {
		return false
	}
	expected := m.sign(parts[0] + "." + parts[1])
	return hmac.Equal([]byte(parts[2]), []byte(expected))
}

func (m *Manager) SetCookie(w http.ResponseWriter, r *http.Request) {
	isSecure := r.TLS != nil || (m.trustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    m.IssueToken(7 * 24 * time.Hour),
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 3600,
	})
}

func (m *Manager) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
}

func (m *Manager) IsAuthenticated(r *http.Request) bool {
	if c, err := r.Cookie(CookieName); err == nil && m.ValidateToken(c.Value) {
		return true
	}
	if authz := r.Header.Get("Authorization"); strings.HasPrefix(authz, "Bearer ") {
		return m.ValidateToken(strings.TrimPrefix(authz, "Bearer "))
	}
	return false
}

func (m *Manager) sign(payload string) string {
	mac := hmac.New(sha256.New, m.secret)
	mac.Write([]byte(payload))
	return hex.EncodeToString(mac.Sum(nil))
}

func RandomToken(nBytes int) string {
	b := make([]byte, nBytes)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
