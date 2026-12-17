package config

import (
	"crypto/rand"
	"encoding/hex"
	"os"
	"strings"
)

// Config holds runtime configuration loaded from environment variables.
// Designed for stateless horizontal scaling: share DB_DSN and WEPAPER_SECRET across replicas.
type Config struct {
	Addr          string // HTTP listen address, e.g. ":8080"
	DBDriver      string // "sqlite" (default); extensible to "postgres"
	DBDSN         string // SQLite file path or Postgres DSN
	AdminPassword string // Initial/override admin password
	Secret        string // HMAC signing secret for stateless session cookies
	TypstBin      string // Path to typst binary (default "typst")
	FontDir       string // Optional extra font directory for typst --font-path
	TrustProxy    bool   // Respect X-Forwarded-Proto for Secure cookies
}

func Load() Config {
	secret := strings.TrimSpace(os.Getenv("WEPAPER_SECRET"))
	if secret == "" {
		// Deterministic fallback per-process if unset; production deployments should set WEPAPER_SECRET.
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		secret = hex.EncodeToString(b)
	}

	return Config{
		Addr:          envOr("WEPAPER_ADDR", ":8080"),
		DBDriver:      envOr("WEPAPER_DB_DRIVER", "sqlite"),
		DBDSN:         envOr("WEPAPER_DB_DSN", "./data/wepaper.db"),
		AdminPassword: envOr("WEPAPER_ADMIN_PASSWORD", "admin123"),
		Secret:        secret,
		TypstBin:      envOr("WEPAPER_TYPST_BIN", "typst"),
		FontDir:       strings.TrimSpace(os.Getenv("WEPAPER_FONT_DIR")),
		TrustProxy:    os.Getenv("WEPAPER_TRUST_PROXY") == "1" || strings.EqualFold(os.Getenv("WEPAPER_TRUST_PROXY"), "true"),
	}
}

func envOr(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
