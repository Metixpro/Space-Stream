// Package relay implements an unbuffered, high-concurrency Edge Caching Relay
// for Space Stream Bot that streams and caches 1 MiB video blocks from a
// foreign Origin server over HTTPS without requiring Telegram credentials or VPN.
package relay

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config holds runtime configuration for a Space Edge Relay node.
type Config struct {
	OriginURL          string
	ListenAddr         string
	BasePath           string
	DataDir            string
	CacheBytes         int64
	RAMCacheBytes      int64
	ReadaheadBlocks    int
	MetaTTLSeconds     int
	MaxActiveStreams   int
	SharedSecret       string
	InsecureSkipVerify bool
}

// Secrets returns sensitive values configured on the relay so errors/logs can scrub them.
func (c Config) Secrets() []string {
	if c.SharedSecret == "" {
		return nil
	}
	return []string{c.SharedSecret}
}

// LoadConfig reads envPath if it exists and merges it with process environment variables.
func LoadConfig(envPath string) (Config, error) {
	fileVals := map[string]string{}
	if envPath != "" {
		m, err := godotenv.Read(envPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("read %s: %w", envPath, err)
		}
		if err == nil {
			fileVals = m
		}
	}
	lookup := func(key string) string {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
		return strings.TrimSpace(fileVals[key])
	}
	get := func(key, def string) string {
		if v := lookup(key); v != "" {
			return v
		}
		return def
	}

	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }
	getInt := func(key string, def int) int {
		raw := get(key, "")
		if raw == "" {
			return def
		}
		n, err := strconv.Atoi(raw)
		if err != nil {
			fail("%s must be an integer", key)
			return def
		}
		return n
	}

	credsDir := strings.TrimSpace(os.Getenv("CREDENTIALS_DIRECTORY"))
	getSecret := func(key string) string {
		if v := lookup(key); v != "" {
			return v
		}
		if path := lookup(key + "_FILE"); path != "" {
			raw, err := os.ReadFile(path)
			if err != nil {
				fail("%s_FILE (%s): %v", key, path, err)
				return ""
			}
			return strings.TrimSpace(string(raw))
		}
		if credsDir != "" {
			p := filepath.Join(credsDir, key)
			raw, err := os.ReadFile(p)
			if err == nil {
				return strings.TrimSpace(string(raw))
			}
			if !errors.Is(err, os.ErrNotExist) {
				fail("credential %s (%s): %v", key, p, err)
				return ""
			}
		}
		return ""
	}

	c := Config{
		OriginURL:    strings.TrimRight(get("RELAY_ORIGIN_URL", ""), "/"),
		ListenAddr:   get("RELAY_LISTEN_ADDR", "127.0.0.1:8099"),
		BasePath:     normalizeBasePath(get("RELAY_BASE_PATH", "")),
		DataDir:      get("RELAY_DATA_DIR", "./relay-data"),
		SharedSecret: getSecret("RELAY_SHARED_SECRET"),
	}

	if c.OriginURL == "" {
		fail("RELAY_ORIGIN_URL is required (e.g. https://origin.example.com)")
	} else {
		u, err := url.Parse(c.OriginURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			fail("RELAY_ORIGIN_URL must be a valid http or https URL")
		}
	}
	if c.ListenAddr == "" {
		fail("RELAY_LISTEN_ADDR is required")
	}

	if rawMB := get("RELAY_CACHE_MAX_MB", ""); rawMB != "" {
		mb := getInt("RELAY_CACHE_MAX_MB", 10240)
		if mb < 0 {
			fail("RELAY_CACHE_MAX_MB must not be negative")
		}
		c.CacheBytes = int64(mb) << 20
	} else if rawGB := get("RELAY_CACHE_MAX_GB", ""); rawGB != "" {
		gb := getInt("RELAY_CACHE_MAX_GB", 10)
		if gb < 0 {
			fail("RELAY_CACHE_MAX_GB must not be negative")
		}
		c.CacheBytes = int64(gb) << 30
	} else {
		c.CacheBytes = int64(10240) << 20 // 10 GiB default
	}

	ramMB := getInt("RELAY_RAM_CACHE_MB", 256)
	if ramMB < 0 {
		fail("RELAY_RAM_CACHE_MB must not be negative")
	}
	c.RAMCacheBytes = int64(ramMB) << 20

	c.ReadaheadBlocks = getInt("RELAY_READAHEAD_BLOCKS", 4)
	if c.ReadaheadBlocks < 0 || c.ReadaheadBlocks > 32 {
		fail("RELAY_READAHEAD_BLOCKS must be between 0 and 32")
	}

	c.MetaTTLSeconds = getInt("RELAY_META_TTL_SECONDS", 5)
	if c.MetaTTLSeconds < 0 || c.MetaTTLSeconds > 3600 {
		fail("RELAY_META_TTL_SECONDS must be between 0 and 3600")
	}

	c.MaxActiveStreams = getInt("RELAY_MAX_ACTIVE_STREAMS", 0)
	if c.MaxActiveStreams < 0 {
		fail("RELAY_MAX_ACTIVE_STREAMS must not be negative")
	}

	switch strings.ToLower(get("RELAY_INSECURE_SKIP_VERIFY", "")) {
	case "1", "true", "yes", "on":
		c.InsecureSkipVerify = true
	}

	return c, errors.Join(errs...)
}

func normalizeBasePath(raw string) string {
	p := strings.TrimRight(strings.TrimSpace(raw), "/")
	if p == "" || p == "/" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}
