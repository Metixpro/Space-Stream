// Package config loads and validates Space Stream Bot configuration and handles
// Telegram channel/message reference normalization and secret redaction.
//
// Derived from github.com/Aryan-mor/jellyfin-telegram (GPL-3.0) and modified for
// Space Stream Bot (2026-12-06).
package config

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

var (
	// ErrPublicLinkNotSupported is returned when a public t.me/<username>/<msg> link is passed
	// instead of a private channel link t.me/c/<channel>/<msg>.
	ErrPublicLinkNotSupported = errors.New("public channel links are not supported; use a private t.me/c/<channel>/<message> link")
	// ErrInvalidMessageRef is returned when a link or message reference cannot be parsed.
	ErrInvalidMessageRef = errors.New("invalid message link or ID")
)

// Config holds the runtime configuration for Space Stream Bot.
type Config struct {
	APIID           int
	APIHash         string
	ManagerBotToken string
	StreamBotTokens []string
	AllowedUserIDs  []int64

	ListenAddr         string
	PublicBaseURL      string
	DataDir            string
	CacheBytes         int64
	RAMCacheBytes      int64
	BotConcurrency     int
	ReadaheadBlocks    int
	EdgeCacheSeconds   int
	MaxActiveStreams   int
	RelaySharedSecret  string
	RelayRequireSecret bool
	DefaultLanguage    string

	// InitialChannelID is optional; the owner can also set or change the private
	// channel inside the management bot (persisted in SQLite).
	InitialChannelID int64

	// BotAPIBaseURL defaults to https://api.telegram.org and can be overridden for tests
	// or a local Telegram Bot API server.
	BotAPIBaseURL string
}

// MessageRef is a parsed reference to a Telegram channel message.
type MessageRef struct {
	ChannelID  int64 // bare positive channel ID (without -100 prefix), or 0 when HasChannel is false
	MessageID  int
	HasChannel bool
}

// Load reads envPath if it exists and merges it with process environment variables.
// Non-empty process environment variables take precedence over envPath without mutating
// the process environment. Error messages name variable keys and never include secret values.
func Load(envPath string) (Config, error) {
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
	return loadWithLookup(func(key string) string {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
		return strings.TrimSpace(fileVals[key])
	})
}

// LoadFromEnv loads configuration solely from the current process environment.
func LoadFromEnv() (Config, error) {
	return loadWithLookup(func(key string) string {
		return strings.TrimSpace(os.Getenv(key))
	})
}

func loadWithLookup(lookup func(string) string) (Config, error) {
	get := func(key, def string) string {
		if v := lookup(key); v != "" {
			return v
		}
		return def
	}
	getInt := func(key string, def int, fail func(string, ...any)) int {
		v := get(key, "")
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			fail("%s must be an integer", key)
			return def
		}
		return n
	}

	var errs []error
	fail := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	credsDir := strings.TrimSpace(os.Getenv("CREDENTIALS_DIRECTORY"))
	getSecret := func(key string) string {
		if v := lookup(key); v != "" {
			return v
		}
		if path := lookup(key + "_FILE"); path != "" {
			raw, readErr := os.ReadFile(path)
			if readErr != nil {
				fail("%s_FILE (%s): %v", key, path, readErr)
				return ""
			}
			return strings.TrimSpace(string(raw))
		}
		if credsDir != "" {
			credPath := filepath.Join(credsDir, key)
			raw, readErr := os.ReadFile(credPath)
			if readErr == nil {
				return strings.TrimSpace(string(raw))
			}
			if !errors.Is(readErr, os.ErrNotExist) {
				fail("credential %s (%s): %v", key, credPath, readErr)
				return ""
			}
		}
		return ""
	}

	c := Config{
		APIHash:         getSecret("TELEGRAM_API_HASH"),
		ManagerBotToken: getSecret("MANAGER_BOT_TOKEN"),
		ListenAddr:      get("LISTEN_ADDR", "127.0.0.1:8098"),
		PublicBaseURL:   strings.TrimRight(get("PUBLIC_BASE_URL", ""), "/"),
		DataDir:         get("DATA_DIR", "./data"),
		DefaultLanguage: strings.ToLower(get("DEFAULT_LANGUAGE", "fa")),
		BotAPIBaseURL:   strings.TrimRight(get("BOT_API_BASE_URL", "https://api.telegram.org"), "/"),
	}

	c.APIID = getInt("TELEGRAM_API_ID", 0, fail)
	if c.APIID <= 0 {
		fail("TELEGRAM_API_ID is required and must be a positive integer")
	}
	if c.APIHash == "" {
		fail("TELEGRAM_API_HASH is required")
	}
	if c.ManagerBotToken == "" {
		fail("MANAGER_BOT_TOKEN is required")
	} else if _, err := BotID(c.ManagerBotToken); err != nil {
		fail("MANAGER_BOT_TOKEN is invalid: %v", err)
	}

	var err error
	c.StreamBotTokens, err = ParseTokens(getSecret("STREAM_BOT_TOKENS"))
	if err != nil {
		fail("STREAM_BOT_TOKENS: %v", err)
	}

	c.AllowedUserIDs, err = ParseAllowedUserIDs(get("ALLOWED_USER_IDS", ""))
	if err != nil {
		fail("ALLOWED_USER_IDS: %v", err)
	}

	if c.PublicBaseURL != "" {
		u, parseErr := url.Parse(c.PublicBaseURL)
		if parseErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			fail("PUBLIC_BASE_URL must be a valid http or https URL")
		}
	}

	if c.BotAPIBaseURL != "" {
		u, parseErr := url.Parse(c.BotAPIBaseURL)
		if parseErr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			fail("BOT_API_BASE_URL must be a valid http or https URL")
		}
	}

	c.BotConcurrency = getInt("STREAM_BOT_CONCURRENCY", 2, fail)
	if c.BotConcurrency < 1 {
		fail("STREAM_BOT_CONCURRENCY must be at least 1")
	}

	c.ReadaheadBlocks = getInt("READAHEAD_BLOCKS", 4, fail)
	if c.ReadaheadBlocks < 0 {
		fail("READAHEAD_BLOCKS must not be negative")
	}

	if rawMB := get("CACHE_MAX_MB", ""); rawMB != "" {
		mb := getInt("CACHE_MAX_MB", 2048, fail)
		if mb < 0 {
			fail("CACHE_MAX_MB must not be negative")
		}
		c.CacheBytes = int64(mb) << 20
	} else if rawGB := get("CACHE_MAX_GB", ""); rawGB != "" {
		gb := getInt("CACHE_MAX_GB", 2, fail)
		if gb < 0 {
			fail("CACHE_MAX_GB must not be negative")
		}
		c.CacheBytes = int64(gb) << 30
	} else {
		c.CacheBytes = 2048 << 20 // 2 GiB default
	}

	ramMB := getInt("RAM_CACHE_MB", 128, fail)
	if ramMB < 0 {
		fail("RAM_CACHE_MB must not be negative")
	}
	c.RAMCacheBytes = int64(ramMB) << 20

	c.EdgeCacheSeconds = getInt("EDGE_CACHE_SECONDS", 0, fail)
	if c.EdgeCacheSeconds < 0 || c.EdgeCacheSeconds > 86400 {
		fail("EDGE_CACHE_SECONDS must be between 0 and 86400")
	}

	c.MaxActiveStreams = getInt("MAX_ACTIVE_STREAMS", 0, fail)
	if c.MaxActiveStreams < 0 {
		fail("MAX_ACTIVE_STREAMS must not be negative")
	}

	c.RelaySharedSecret = getSecret("RELAY_SHARED_SECRET")
	switch strings.ToLower(get("RELAY_REQUIRE_SECRET", "")) {
	case "1", "true", "yes", "on":
		c.RelayRequireSecret = true
	}
	if c.RelayRequireSecret && c.RelaySharedSecret == "" {
		fail("RELAY_SHARED_SECRET is required when RELAY_REQUIRE_SECRET is enabled")
	}

	if c.DefaultLanguage != "fa" && c.DefaultLanguage != "en" {
		fail("DEFAULT_LANGUAGE must be 'fa' or 'en'")
	}

	if rawChan := get("TELEGRAM_CHANNEL_ID", ""); rawChan != "" {
		chID, chErr := NormalizeChannelID(rawChan)
		if chErr != nil {
			fail("TELEGRAM_CHANNEL_ID: %v", chErr)
		}
		c.InitialChannelID = chID
	}

	return c, errors.Join(errs...)
}

// ValidateServe checks fields required when running the HTTP server + bot daemon.
func (c Config) ValidateServe() error {
	if c.PublicBaseURL == "" {
		return errors.New("PUBLIC_BASE_URL is required (e.g. https://stream.example.com)")
	}
	if c.ListenAddr == "" {
		return errors.New("LISTEN_ADDR is required")
	}
	return nil
}

// BasePath returns the normalized URL path prefix of PublicBaseURL ("" or "/prefix").
func (c Config) BasePath() string {
	if c.PublicBaseURL == "" {
		return ""
	}
	u, err := url.Parse(c.PublicBaseURL)
	if err != nil {
		return ""
	}
	p := strings.TrimRight(u.Path, "/")
	if p == "" || p == "/" {
		return ""
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

// Secrets returns all configured sensitive values so callers can scrub them from logs and errors.
func (c Config) Secrets() []string {
	out := make([]string, 0, 3+len(c.StreamBotTokens))
	if c.APIHash != "" {
		out = append(out, c.APIHash)
	}
	if c.ManagerBotToken != "" {
		out = append(out, c.ManagerBotToken)
	}
	if c.RelaySharedSecret != "" {
		out = append(out, c.RelaySharedSecret)
	}
	for _, t := range c.StreamBotTokens {
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

// RedactSecrets replaces every occurrence of any secret with [REDACTED].
func RedactSecrets(s string, secrets ...string) string {
	for _, sec := range secrets {
		if sec != "" {
			s = strings.ReplaceAll(s, sec, "[REDACTED]")
		}
	}
	return s
}

// NormalizeDigits converts Persian (۰-۹) and Arabic-Indic (٠-٩) numerals to ASCII digits.
func NormalizeDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= '۰' && r <= '۹':
			b.WriteByte(byte('0' + (r - '۰')))
		case r >= '٠' && r <= '٩':
			b.WriteByte(byte('0' + (r - '٠')))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var (
	rePrivateLink = regexp.MustCompile(`(?i)^(?:https?://)?(?:t\.me|telegram\.me|telegram\.dog)/c/(\d+)(?:/(\d+))?(?:/(\d+))?(?:[/?#].*)?$`)
	rePublicLink  = regexp.MustCompile(`(?i)^(?:https?://)?(?:t\.me|telegram\.me|telegram\.dog)/([a-zA-Z][a-zA-Z0-9_]{3,})(?:/(\d+))?(?:[/?#].*)?$`)
)

// NormalizeChannelID accepts a private channel message link (t.me/c/<id>/...),
// a full Bot API channel ID (-100<id>), or a bare positive MTProto channel ID (<id>),
// and returns the bare positive MTProto channel ID.
func NormalizeChannelID(raw string) (int64, error) {
	s := strings.TrimSpace(NormalizeDigits(raw))
	if s == "" {
		return 0, errors.New("channel ID is required")
	}
	if m := rePrivateLink.FindStringSubmatch(s); m != nil {
		id, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || id <= 0 {
			return 0, errors.New("invalid channel ID in link")
		}
		return id, nil
	}
	if rePublicLink.MatchString(s) {
		return 0, ErrPublicLinkNotSupported
	}
	if strings.HasPrefix(s, "-100") {
		s = strings.TrimPrefix(s, "-100")
	} else if strings.HasPrefix(s, "-") {
		return 0, errors.New("channel ID must use -100 prefix, bare positive ID, or t.me/c/<id>/<msg> link")
	}
	id, err := strconv.ParseInt(s, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("channel ID must be a positive number, -100..., or t.me/c/<id>/<msg>")
	}
	return id, nil
}

// FormatChannelID returns the Bot API style -100<bareID> representation for display.
func FormatChannelID(bareID int64) string {
	if bareID <= 0 {
		return ""
	}
	return "-100" + strconv.FormatInt(bareID, 10)
}

// ParseMessageRef parses user input pointing to a private channel message:
//   - https://t.me/c/<channel>/<msg> (or with topic: t.me/c/<channel>/<topic>/<msg>)
//   - <channel_id> <msg_id> (e.g. "-1001234567890 42")
//   - <msg_id> (plain positive integer when a default channel is already configured)
func ParseMessageRef(raw string) (MessageRef, error) {
	s := strings.TrimSpace(NormalizeDigits(raw))
	if s == "" {
		return MessageRef{}, ErrInvalidMessageRef
	}

	if m := rePrivateLink.FindStringSubmatch(s); m != nil {
		chID, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil || chID <= 0 {
			return MessageRef{}, ErrInvalidMessageRef
		}
		// m[2] is message ID in /c/<ch>/<msg>, or topic ID in /c/<ch>/<topic>/<msg>.
		msgStr := m[3]
		if msgStr == "" {
			msgStr = m[2]
		}
		if msgStr == "" {
			return MessageRef{}, ErrInvalidMessageRef
		}
		msgID, err := strconv.Atoi(msgStr)
		if err != nil || msgID <= 0 {
			return MessageRef{}, ErrInvalidMessageRef
		}
		return MessageRef{ChannelID: chID, MessageID: msgID, HasChannel: true}, nil
	}

	if rePublicLink.MatchString(s) {
		return MessageRef{}, ErrPublicLinkNotSupported
	}

	// Reject any other URLs clearly.
	if strings.Contains(s, "://") || strings.Contains(strings.ToLower(s), "t.me/") {
		return MessageRef{}, ErrInvalidMessageRef
	}

	fields := strings.Fields(s)
	if len(fields) == 2 {
		chID, err1 := NormalizeChannelID(fields[0])
		msgID, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil || msgID <= 0 {
			return MessageRef{}, ErrInvalidMessageRef
		}
		return MessageRef{ChannelID: chID, MessageID: msgID, HasChannel: true}, nil
	}
	if len(fields) == 1 {
		msgID, err := strconv.Atoi(fields[0])
		if err != nil || msgID <= 0 {
			return MessageRef{}, ErrInvalidMessageRef
		}
		return MessageRef{MessageID: msgID, HasChannel: false}, nil
	}
	return MessageRef{}, ErrInvalidMessageRef
}

// BotID extracts the numeric bot ID prefix from a BotFather token without leaking the secret.
func BotID(token string) (int64, error) {
	head, secret, ok := strings.Cut(strings.TrimSpace(token), ":")
	if !ok || strings.TrimSpace(secret) == "" {
		return 0, errors.New("token must have <id>:<secret> format")
	}
	id, err := strconv.ParseInt(head, 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("token does not start with a valid numeric bot ID")
	}
	return id, nil
}

// ParseTokens parses comma- or newline-separated bot tokens and deduplicates by bot ID.
func ParseTokens(s string) ([]string, error) {
	var out []string
	seen := map[int64]bool{}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' || r == ';' })
	for i, raw := range parts {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		id, err := BotID(t)
		if err != nil {
			return nil, fmt.Errorf("entry %d: %v", i+1, err)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("at least one stream bot token is required")
	}
	return out, nil
}

// ParseAllowedUserIDs parses comma- or space-separated strictly numeric Telegram user IDs.
func ParseAllowedUserIDs(s string) ([]int64, error) {
	s = NormalizeDigits(s)
	var out []int64
	seen := map[int64]bool{}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' || r == '\n' || r == ';' })
	for i, raw := range parts {
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return nil, fmt.Errorf("entry %d must be a positive numeric Telegram user ID", i+1)
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	if len(out) == 0 {
		return nil, errors.New("at least one numeric user ID is required")
	}
	return out, nil
}

// CheckEnvFilePermissions reports whether path is readable by group or others.
func CheckEnvFilePermissions(path string) (insecure bool, mode os.FileMode, err error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, 0, err
	}
	mode = info.Mode().Perm()
	return mode&0o077 != 0, mode, nil
}

// WriteEnvFile atomically writes a restricted (0600) configuration file.
func WriteEnvFile(path string, orderedKeys []string, values map[string]string) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config directory: %w", err)
	}
	var b strings.Builder
	b.WriteString("# Space Stream Bot configuration (restricted permissions 0600; never commit to Git)\n")
	for _, k := range orderedKeys {
		v := strings.TrimSpace(values[k])
		v = strings.ReplaceAll(v, "\n", "")
		v = strings.ReplaceAll(v, "\r", "")
		b.WriteString(k)
		b.WriteByte('=')
		b.WriteString(quoteEnvValue(v))
		b.WriteByte('\n')
	}

	tmp, err := os.CreateTemp(dir, ".space-env-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if _, err := tmp.WriteString(b.String()); err != nil {
		tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

func quoteEnvValue(v string) string {
	if v == "" {
		return ""
	}
	if strings.ContainsAny(v, " \t#\"'\\$") {
		escaped := strings.ReplaceAll(v, `\`, `\\`)
		escaped = strings.ReplaceAll(escaped, `"`, `\"`)
		return `"` + escaped + `"`
	}
	return v
}
