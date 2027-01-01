package config

import (
	"os"
	"path/filepath"
)

// Version is set at build time via -ldflags.
var Version = "dev"

// Official project homepages (English and Russian).
const (
	ProjectURL   = "https://mitya.su/en/inkbin"
	ProjectURLRU = "https://mitya.su/inkbin"
)

// Config holds runtime configuration for Inkbin.
type Config struct {
	Addr       string
	DataDir    string
	Domain     string
	WorkDir    string
	SecureCook bool
}

// Default returns zero-config defaults with optional environment variable overrides.
func Default() Config {
	addr := envOr("INKBIN_ADDR", ":8080")
	dataDir := envOr("INKBIN_DATA", "data")
	domain := os.Getenv("INKBIN_DOMAIN")
	workDir, err := os.Getwd()
	if err != nil {
		workDir = "."
	}
	return Config{
		Addr:       addr,
		DataDir:    dataDir,
		Domain:     domain,
		WorkDir:    workDir,
		SecureCook: domain != "" || os.Getenv("INKBIN_SECURE_COOKIE") == "1",
	}
}

// DBPath returns the path to the SQLite database file.
func (c Config) DBPath() string {
	return filepath.Join(c.DataDir, "inkbin.db")
}

// UploadsDir returns the directory for uploaded media files.
func (c Config) UploadsDir() string {
	return filepath.Join(c.DataDir, "uploads")
}

// OGCacheDir returns the directory for cached OpenGraph images.
func (c Config) OGCacheDir() string {
	return filepath.Join(c.DataDir, "og-cache")
}

// CertsDir returns the directory for Let's Encrypt certificates.
func (c Config) CertsDir() string {
	return filepath.Join(c.DataDir, "certs")
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
