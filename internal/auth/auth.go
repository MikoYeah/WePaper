package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const CookieName = "wepaper_session"

type Claims struct {
	UserID      int64    `json:"uid"`
	Username    string   `json:"u"`
	DisplayName string   `json:"n"`
	Role        string   `json:"r"` // admin | teacher | grader
	Subjects    []string `json:"s,omitempty"`
	Exp         int64    `json:"exp"`
}

// Manager handles stateless HMAC-SHA256 multi-role sessions so multiple backend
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

// HashPassword produces a salted SHA-256 hash using stdlib only (zero external deps).
func HashPassword(password string) string {
	salt := RandomToken(16)
	h := sha256.Sum256([]byte(salt + ":" + password))
	return salt + "$" + hex.EncodeToString(h[:])
}

func CheckPassword(password, stored string) bool {
	parts := strings.SplitN(stored, "$", 2)
	if len(parts) != 2 {
		return false
	}
	h := sha256.Sum256([]byte(parts[0] + ":" + password))
	expected := hex.EncodeToString(h[:])
	return subtle.ConstantTimeCompare([]byte(expected), []byte(parts[1])) == 1
}

func (m *Manager) IssueTokenFor(c Claims, ttl time.Duration) string {
	c.Exp = time.Now().Add(ttl).Unix()
	raw, _ := json.Marshal(c)
	payload := base64.RawURLEncoding.EncodeToString(raw)
	sig := m.sign(payload)
	return payload + "." + sig
}

func (m *Manager) IssueToken(ttl time.Duration) string {
	return m.IssueTokenFor(Claims{UserID: 1, Username: "admin", DisplayName: "系统管理员", Role: "admin"}, ttl)
}

func (m *Manager) ParseToken(token string) (*Claims, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return nil, false
	}
	expected := m.sign(parts[0])
	if !hmac.Equal([]byte(parts[1]), []byte(expected)) {
		return nil, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, false
	}
	var c Claims
	if err := json.Unmarshal(raw, &c); err != nil || c.Username == "" || time.Now().Unix() > c.Exp {
		return nil, false
	}
	return &c, true
}

func (m *Manager) ValidateToken(token string) bool {
	_, ok := m.ParseToken(token)
	return ok
}

func (m *Manager) SetCookieFor(w http.ResponseWriter, r *http.Request, c Claims) {
	isSecure := r.TLS != nil || (m.trustProxy && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    m.IssueTokenFor(c, 7*24*time.Hour),
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   7 * 24 * 3600,
	})
}

func (m *Manager) SetCookie(w http.ResponseWriter, r *http.Request) {
	m.SetCookieFor(w, r, Claims{UserID: 1, Username: "admin", DisplayName: "系统管理员", Role: "admin"})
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

func (m *Manager) ClaimsFromRequest(r *http.Request) (*Claims, bool) {
	if c, err := r.Cookie(CookieName); err == nil {
		if claims, ok := m.ParseToken(c.Value); ok {
			return claims, true
		}
	}
	if authz := r.Header.Get("Authorization"); strings.HasPrefix(authz, "Bearer ") {
		if claims, ok := m.ParseToken(strings.TrimPrefix(authz, "Bearer ")); ok {
			return claims, true
		}
	}
	return nil, false
}

func (m *Manager) IsAuthenticated(r *http.Request) bool {
	_, ok := m.ClaimsFromRequest(r)
	return ok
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
