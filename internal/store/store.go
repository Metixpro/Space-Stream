// Package store persists Movra Stream Bot settings and independent stream links in SQLite.
package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // pure-Go SQLite driver (no CGO required)

	"movra-stream-bot/internal/media"
)

// ExpiryType identifies one of the four link validity modes.
type ExpiryType string

const (
	Expiry1H     ExpiryType = "1h"
	Expiry2H     ExpiryType = "2h"
	ExpiryCustom ExpiryType = "custom"
	ExpiryNever  ExpiryType = "never"
)

var (
	// ErrNotFound means the link ID does not exist.
	ErrNotFound = errors.New("link not found")
	// ErrLinkRevoked means the link was revoked by an owner.
	ErrLinkRevoked = errors.New("link revoked")
	// ErrLinkExpired means the link has passed its expiration timestamp.
	ErrLinkExpired = errors.New("link expired")
	// ErrEncryptionKeyNotSet indicates store encryption has not been initialized.
	ErrEncryptionKeyNotSet = errors.New("store encryption key is not configured")
)

const (
	linkCacheTTL        = 15 * time.Second
	linkCacheMaxEntries = 10000
)

const schema = `
CREATE TABLE IF NOT EXISTS settings (
	key   TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS links (
	id            TEXT PRIMARY KEY,
	channel_id    INTEGER NOT NULL,
	message_id    INTEGER NOT NULL,
	doc_id        INTEGER NOT NULL,
	file_size     INTEGER NOT NULL,
	mime          TEXT NOT NULL,
	file_name     TEXT NOT NULL,
	file_ext      TEXT NOT NULL,
	msg_date_unix INTEGER NOT NULL,
	expiry_type   TEXT NOT NULL CHECK (expiry_type IN ('1h', '2h', 'custom', 'never')),
	expires_at    INTEGER,
	revoked_at    INTEGER,
	created_at    INTEGER NOT NULL,
	created_by    INTEGER NOT NULL,
	CHECK ((expiry_type = 'never' AND expires_at IS NULL) OR (expiry_type <> 'never' AND expires_at IS NOT NULL))
);

CREATE INDEX IF NOT EXISTS idx_links_active ON links(revoked_at, expires_at, created_at DESC);

CREATE TABLE IF NOT EXISTS stream_bots (
	bot_id    INTEGER PRIMARY KEY,
	token_enc TEXT NOT NULL,
	added_by  INTEGER NOT NULL,
	added_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS relays (
	id         INTEGER PRIMARY KEY AUTOINCREMENT,
	name       TEXT NOT NULL,
	base_url   TEXT NOT NULL UNIQUE,
	enabled    INTEGER NOT NULL DEFAULT 1,
	created_at INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS api_keys (
	id                 TEXT PRIMARY KEY,
	name               TEXT NOT NULL,
	key_prefix         TEXT NOT NULL,
	key_hash           TEXT NOT NULL UNIQUE,
	key_enc            TEXT NOT NULL,
	banned             INTEGER NOT NULL DEFAULT 0,
	frozen_until       INTEGER,
	daily_req_limit    INTEGER NOT NULL DEFAULT 0,
	weekly_req_limit   INTEGER NOT NULL DEFAULT 0,
	monthly_req_limit  INTEGER NOT NULL DEFAULT 0,
	daily_file_limit   INTEGER NOT NULL DEFAULT 0,
	weekly_file_limit  INTEGER NOT NULL DEFAULT 0,
	monthly_file_limit INTEGER NOT NULL DEFAULT 0,
	daily_bytes_limit  INTEGER NOT NULL DEFAULT 0,
	weekly_bytes_limit INTEGER NOT NULL DEFAULT 0,
	monthly_bytes_limit INTEGER NOT NULL DEFAULT 0,
	created_at         INTEGER NOT NULL,
	created_by         INTEGER NOT NULL,
	last_used_at       INTEGER
);

CREATE TABLE IF NOT EXISTS api_key_usage (
	key_id      TEXT NOT NULL,
	period_type TEXT NOT NULL,
	period_key  TEXT NOT NULL,
	requests    INTEGER NOT NULL DEFAULT 0,
	files       INTEGER NOT NULL DEFAULT 0,
	bytes       INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (key_id, period_type, period_key)
);
`

const (
	keyLanguage          = "language"
	keyChannelID         = "channel_id"
	keyChannelTitle      = "channel_title"
	keyUpdateOffset      = "update_offset"
	keyPublicBaseURL     = "public_base_url"
	keyExtraAllowedUsers = "extra_allowed_users"
	keyCacheMaxBytes     = "cache_max_bytes"
	keyRAMCacheBytes     = "ram_cache_bytes"
	keyReadaheadBlocks   = "readahead_blocks"
	keyBotConcurrency    = "bot_concurrency"
	keyEdgeCacheSec      = "edge_cache_seconds"
	keyMaxActiveStreams  = "max_active_streams"
	keyRelayMode         = "relay_mode"
)

// RelayMode values control whether links target a single URL or rotate round-robin across enabled relays.
const (
	RelayModeSingle     = "single"
	RelayModeRoundRobin = "roundrobin"
)

// RelayNode describes one registered Iran/Edge relay node persisted in SQLite.
type RelayNode struct {
	ID        int64
	Name      string
	BaseURL   string
	Enabled   bool
	CreatedAt time.Time
}

// StoredStreamBot represents a dynamically added stream bot stored encrypted in SQLite.
type StoredStreamBot struct {
	BotID   int64
	Token   string
	AddedBy int64
	AddedAt time.Time
}

// LinkStats summarizes stored stream link counts at a point in time.
type LinkStats struct {
	Active  int
	Expired int
	Revoked int
	Total   int
}

// ChannelConfig stores the selected private Telegram channel verified via MTProto.
type ChannelConfig struct {
	ID    int64
	Title string
}

// Link maps an independent random stream token to one exact private channel message.
type Link struct {
	ID         string
	ChannelID  int64
	MessageID  int
	DocID      int64
	FileSize   int64
	MIME       string
	FileName   string
	FileExt    string
	MsgDate    time.Time
	ExpiryType ExpiryType
	// ExpiresAt is strictly nil (SQL NULL) when ExpiryType == ExpiryNever.
	ExpiresAt *time.Time
	RevokedAt *time.Time
	CreatedAt time.Time
	CreatedBy int64
}

// MediaFile converts the stored link metadata into a media.File for the HTTP streaming engine.
func (l Link) MediaFile() media.File {
	return media.File{
		ChannelID: l.ChannelID,
		MessageID: l.MessageID,
		DocID:     l.DocID,
		Size:      l.FileSize,
		MIME:      l.MIME,
		FileName:  l.FileName,
		Ext:       l.FileExt,
		Date:      l.MsgDate,
	}
}

// StreamURL builds the direct copyable HTTPS URL for VLC and MX Player.
func (l Link) StreamURL(publicBaseURL string) string {
	base := strings.TrimRight(publicBaseURL, "/")
	ext := l.FileExt
	if ext != "" && !strings.HasPrefix(ext, ".") {
		ext = "." + ext
	}
	return fmt.Sprintf("%s/stream/%s%s", base, l.ID, ext)
}

// CreateLinkParams specifies the verified file and expiry policy for a new stream link.
type CreateLinkParams struct {
	File       media.File
	ExpiryType ExpiryType
	// Duration is required when ExpiryType != ExpiryNever, and must be 0 when ExpiryType == ExpiryNever.
	Duration  time.Duration
	CreatedBy int64
	Now       time.Time
}

type cachedLink struct {
	link      Link
	fetchedAt time.Time
}

// Store wraps the SQLite database for settings, dynamic stream bots, and stream links.
type Store struct {
	db *sql.DB

	keyMu     sync.RWMutex
	encKey    [32]byte
	hasEncKey bool

	linkMu    sync.RWMutex
	linkCache map[string]cachedLink
}

// Open opens or initializes the SQLite database at dbPath with WAL mode and 0600 permissions.
func Open(dbPath string) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(dbPath), 0o700); err != nil {
		return nil, fmt.Errorf("create db directory: %w", err)
	}
	dsn := "file:" + dbPath + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("init schema: %w", err)
	}
	_ = os.Chmod(dbPath, 0o600)
	return &Store{
		db:        db,
		linkCache: make(map[string]cachedLink),
	}, nil
}

// SetEncryptionKey configures the AES-256-GCM key used to encrypt dynamic stream bot tokens.
func (s *Store) SetEncryptionKey(key [32]byte) {
	s.keyMu.Lock()
	s.encKey = key
	s.hasEncKey = true
	s.keyMu.Unlock()
}

func (s *Store) encryptionKey() ([32]byte, error) {
	s.keyMu.RLock()
	defer s.keyMu.RUnlock()
	if !s.hasEncKey {
		return [32]byte{}, ErrEncryptionKeyNotSet
	}
	return s.encKey, nil
}

// Close closes the database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// GetSetting returns a saved setting value and whether it exists.
func (s *Store) GetSetting(ctx context.Context, key string) (string, bool, error) {
	var val string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return val, true, nil
}

// SetSetting persists a key-value setting.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO settings (key, value) VALUES (?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value
	`, key, value)
	return err
}

// Language returns the persisted UI language ("fa" or "en"), falling back to fallback if unset.
func (s *Store) Language(ctx context.Context, fallback string) (string, error) {
	v, ok, err := s.GetSetting(ctx, keyLanguage)
	if err != nil {
		return fallback, err
	}
	if ok && (v == "fa" || v == "en") {
		return v, nil
	}
	if fallback != "fa" && fallback != "en" {
		fallback = "fa"
	}
	return fallback, nil
}

// SetLanguage persists the UI language ("fa" or "en").
func (s *Store) SetLanguage(ctx context.Context, lang string) error {
	if lang != "fa" && lang != "en" {
		return fmt.Errorf("unsupported language %q", lang)
	}
	return s.SetSetting(ctx, keyLanguage, lang)
}

// Channel returns the persisted private channel configuration, if set.
func (s *Store) Channel(ctx context.Context) (ChannelConfig, bool, error) {
	rawID, ok, err := s.GetSetting(ctx, keyChannelID)
	if err != nil || !ok {
		return ChannelConfig{}, false, err
	}
	id, err := strconv.ParseInt(rawID, 10, 64)
	if err != nil || id <= 0 {
		return ChannelConfig{}, false, nil
	}
	title, _, err := s.GetSetting(ctx, keyChannelTitle)
	if err != nil {
		return ChannelConfig{}, false, err
	}
	return ChannelConfig{ID: id, Title: title}, true, nil
}

// SetChannel persists the verified private channel ID and title.
func (s *Store) SetChannel(ctx context.Context, ch ChannelConfig) error {
	if ch.ID <= 0 {
		return errors.New("channel ID must be positive")
	}
	if err := s.SetSetting(ctx, keyChannelID, strconv.FormatInt(ch.ID, 10)); err != nil {
		return err
	}
	return s.SetSetting(ctx, keyChannelTitle, ch.Title)
}

// UpdateOffset returns the persisted Telegram Bot API getUpdates offset.
func (s *Store) UpdateOffset(ctx context.Context) (int64, error) {
	raw, ok, err := s.GetSetting(ctx, keyUpdateOffset)
	if err != nil || !ok {
		return 0, err
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return 0, nil
	}
	return n, nil
}

// SetUpdateOffset persists the Telegram Bot API getUpdates offset.
func (s *Store) SetUpdateOffset(ctx context.Context, offset int64) error {
	return s.SetSetting(ctx, keyUpdateOffset, strconv.FormatInt(offset, 10))
}

// PublicBaseURL returns the persisted override stream base URL, or fallback if unset.
func (s *Store) PublicBaseURL(ctx context.Context, fallback string) (string, error) {
	v, ok, err := s.GetSetting(ctx, keyPublicBaseURL)
	if err != nil {
		return strings.TrimRight(fallback, "/"), err
	}
	if ok && strings.TrimSpace(v) != "" {
		return strings.TrimRight(strings.TrimSpace(v), "/"), nil
	}
	return strings.TrimRight(fallback, "/"), nil
}

// SetPublicBaseURL persists a custom stream base URL override, or clears it when rawURL is empty.
func (s *Store) SetPublicBaseURL(ctx context.Context, rawURL string) error {
	clean := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if clean == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, keyPublicBaseURL)
		return err
	}
	u, err := url.Parse(clean)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("public base URL must be a valid http or https URL")
	}
	return s.SetSetting(ctx, keyPublicBaseURL, clean)
}

// ExtraAllowedUsers returns dynamically added numeric Telegram user IDs in sorted-insertion order.
func (s *Store) ExtraAllowedUsers(ctx context.Context) ([]int64, error) {
	raw, ok, err := s.GetSetting(ctx, keyExtraAllowedUsers)
	if err != nil || !ok || strings.TrimSpace(raw) == "" {
		return nil, err
	}
	var out []int64
	seen := map[int64]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out, nil
}

// AddAllowedUser adds a numeric Telegram user ID to the persisted extra admin list.
// Returns true if added, or false if already present.
func (s *Store) AddAllowedUser(ctx context.Context, id int64) (bool, error) {
	if id <= 0 {
		return false, errors.New("user ID must be a positive number")
	}
	cur, err := s.ExtraAllowedUsers(ctx)
	if err != nil {
		return false, err
	}
	for _, existing := range cur {
		if existing == id {
			return false, nil
		}
	}
	cur = append(cur, id)
	return true, s.saveExtraAllowedUsers(ctx, cur)
}

// RemoveAllowedUser removes a numeric Telegram user ID from the persisted extra admin list.
// Returns true if removed, or false if not present.
func (s *Store) RemoveAllowedUser(ctx context.Context, id int64) (bool, error) {
	cur, err := s.ExtraAllowedUsers(ctx)
	if err != nil {
		return false, err
	}
	filtered := make([]int64, 0, len(cur))
	removed := false
	for _, existing := range cur {
		if existing == id {
			removed = true
			continue
		}
		filtered = append(filtered, existing)
	}
	if !removed {
		return false, nil
	}
	return true, s.saveExtraAllowedUsers(ctx, filtered)
}

func (s *Store) saveExtraAllowedUsers(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		_, err := s.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, keyExtraAllowedUsers)
		return err
	}
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.FormatInt(id, 10)
	}
	return s.SetSetting(ctx, keyExtraAllowedUsers, strings.Join(parts, ","))
}

// CacheMaxBytes returns the persisted disk cache byte cap, or fallback if unset.
func (s *Store) CacheMaxBytes(ctx context.Context, fallback int64) (int64, error) {
	return s.getInt64Setting(ctx, keyCacheMaxBytes, fallback)
}

// SetCacheMaxBytes persists the disk cache byte cap.
func (s *Store) SetCacheMaxBytes(ctx context.Context, v int64) error {
	if v < 0 {
		return errors.New("cache max bytes must not be negative")
	}
	return s.SetSetting(ctx, keyCacheMaxBytes, strconv.FormatInt(v, 10))
}

// RAMCacheBytes returns the persisted L1 RAM cache byte cap, or fallback if unset.
func (s *Store) RAMCacheBytes(ctx context.Context, fallback int64) (int64, error) {
	return s.getInt64Setting(ctx, keyRAMCacheBytes, fallback)
}

// SetRAMCacheBytes persists the L1 RAM cache byte cap.
func (s *Store) SetRAMCacheBytes(ctx context.Context, v int64) error {
	if v < 0 {
		return errors.New("RAM cache bytes must not be negative")
	}
	return s.SetSetting(ctx, keyRAMCacheBytes, strconv.FormatInt(v, 10))
}

// ReadaheadBlocks returns the persisted sequential read-ahead block count, or fallback if unset.
func (s *Store) ReadaheadBlocks(ctx context.Context, fallback int) (int, error) {
	return s.getIntSetting(ctx, keyReadaheadBlocks, fallback)
}

// SetReadaheadBlocks persists the sequential read-ahead block count (0..32).
func (s *Store) SetReadaheadBlocks(ctx context.Context, v int) error {
	if v < 0 || v > 32 {
		return errors.New("readahead blocks must be between 0 and 32")
	}
	return s.SetSetting(ctx, keyReadaheadBlocks, strconv.Itoa(v))
}

// BotConcurrency returns the persisted per-bot concurrency, or fallback if unset.
func (s *Store) BotConcurrency(ctx context.Context, fallback int) (int, error) {
	return s.getIntSetting(ctx, keyBotConcurrency, fallback)
}

// SetBotConcurrency persists per-bot concurrency (1..16).
func (s *Store) SetBotConcurrency(ctx context.Context, v int) error {
	if v < 1 || v > 16 {
		return errors.New("bot concurrency must be between 1 and 16")
	}
	return s.SetSetting(ctx, keyBotConcurrency, strconv.Itoa(v))
}

// EdgeCacheSeconds returns the persisted CDN/Edge Cache-Control max-age in seconds, or fallback if unset.
func (s *Store) EdgeCacheSeconds(ctx context.Context, fallback int) (int, error) {
	return s.getIntSetting(ctx, keyEdgeCacheSec, fallback)
}

// SetEdgeCacheSeconds persists CDN/Edge Cache-Control max-age seconds (0..86400).
func (s *Store) SetEdgeCacheSeconds(ctx context.Context, v int) error {
	if v < 0 || v > 86400 {
		return errors.New("edge cache seconds must be between 0 and 86400")
	}
	return s.SetSetting(ctx, keyEdgeCacheSec, strconv.Itoa(v))
}

// MaxActiveStreams returns the persisted max concurrent viewers cap (0 = unlimited).
func (s *Store) MaxActiveStreams(ctx context.Context, fallback int) (int, error) {
	return s.getIntSetting(ctx, keyMaxActiveStreams, fallback)
}

// SetMaxActiveStreams persists the max concurrent viewers cap (0 = unlimited).
func (s *Store) SetMaxActiveStreams(ctx context.Context, v int) error {
	if v < 0 {
		return errors.New("max active streams must not be negative")
	}
	return s.SetSetting(ctx, keyMaxActiveStreams, strconv.Itoa(v))
}

func (s *Store) getInt64Setting(ctx context.Context, key string, fallback int64) (int64, error) {
	raw, ok, err := s.GetSetting(ctx, key)
	if err != nil || !ok {
		return fallback, err
	}
	v, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return fallback, nil
	}
	return v, nil
}

func (s *Store) getIntSetting(ctx context.Context, key string, fallback int) (int, error) {
	v, err := s.getInt64Setting(ctx, key, int64(fallback))
	return int(v), err
}

// AddStreamBot encrypts and stores a dynamic stream bot token if not already stored.
func (s *Store) AddStreamBot(ctx context.Context, botID int64, token string, addedBy int64, now time.Time) (bool, error) {
	if botID <= 0 || strings.TrimSpace(token) == "" {
		return false, errors.New("invalid stream bot ID or token")
	}
	key, err := s.encryptionKey()
	if err != nil {
		return false, err
	}
	enc, err := encryptSecret(key, strings.TrimSpace(token))
	if err != nil {
		return false, err
	}
	ts := now.UTC()
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO stream_bots (bot_id, token_enc, added_by, added_at)
		VALUES (?, ?, ?, ?)
	`, botID, enc, addedBy, ts.Unix())
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RemoveStreamBot deletes a dynamically added stream bot from SQLite.
func (s *Store) RemoveStreamBot(ctx context.Context, botID int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM stream_bots WHERE bot_id = ?`, botID)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// ListStreamBots returns all persisted dynamic stream bots with decrypted tokens.
func (s *Store) ListStreamBots(ctx context.Context) ([]StoredStreamBot, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT bot_id, token_enc, added_by, added_at
		FROM stream_bots
		ORDER BY added_at ASC, bot_id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type encRow struct {
		botID     int64
		tokenEnc  string
		addedBy   int64
		addedUnix int64
	}
	var rawRows []encRow
	for rows.Next() {
		var r encRow
		if err := rows.Scan(&r.botID, &r.tokenEnc, &r.addedBy, &r.addedUnix); err != nil {
			return nil, err
		}
		rawRows = append(rawRows, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(rawRows) == 0 {
		return nil, nil
	}
	key, err := s.encryptionKey()
	if err != nil {
		return nil, err
	}
	out := make([]StoredStreamBot, 0, len(rawRows))
	for _, r := range rawRows {
		tok, err := decryptSecret(key, r.tokenEnc)
		if err != nil {
			return nil, fmt.Errorf("decrypt stream bot %d: %w", r.botID, err)
		}
		out = append(out, StoredStreamBot{
			BotID:   r.botID,
			Token:   tok,
			AddedBy: r.addedBy,
			AddedAt: time.Unix(r.addedUnix, 0).UTC(),
		})
	}
	return out, nil
}

// RelayMode returns the persisted link distribution mode ("single" or "roundrobin").
func (s *Store) RelayMode(ctx context.Context) (string, error) {
	v, ok, err := s.GetSetting(ctx, keyRelayMode)
	if err != nil {
		return RelayModeSingle, err
	}
	if ok && v == RelayModeRoundRobin {
		return RelayModeRoundRobin, nil
	}
	return RelayModeSingle, nil
}

// SetRelayMode persists the link distribution mode ("single" or "roundrobin").
func (s *Store) SetRelayMode(ctx context.Context, mode string) error {
	if mode != RelayModeSingle && mode != RelayModeRoundRobin {
		return fmt.Errorf("unsupported relay mode %q", mode)
	}
	return s.SetSetting(ctx, keyRelayMode, mode)
}

// AddRelay registers an Edge Relay node if baseURL is not already saved.
func (s *Store) AddRelay(ctx context.Context, name, baseURL string, now time.Time) (RelayNode, bool, error) {
	clean := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	u, err := url.Parse(clean)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return RelayNode{}, false, errors.New("relay base URL must be a valid http or https URL")
	}
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		cleanName = u.Host
	}
	ts := now.UTC()
	if ts.IsZero() {
		ts = time.Now().UTC()
	}

	res, err := s.db.ExecContext(ctx, `
		INSERT OR IGNORE INTO relays (name, base_url, enabled, created_at)
		VALUES (?, ?, 1, ?)
	`, cleanName, clean, ts.Unix())
	if err != nil {
		return RelayNode{}, false, err
	}
	n, _ := res.RowsAffected()

	var (
		rn          RelayNode
		enabledInt  int
		createdUnix int64
	)
	if err := s.db.QueryRowContext(ctx, `
		SELECT id, name, base_url, enabled, created_at FROM relays WHERE base_url = ?
	`, clean).Scan(&rn.ID, &rn.Name, &rn.BaseURL, &enabledInt, &createdUnix); err != nil {
		return RelayNode{}, false, err
	}
	rn.Enabled = enabledInt != 0
	rn.CreatedAt = time.Unix(createdUnix, 0).UTC()
	return rn, n > 0, nil
}

// ListRelays returns all registered Edge Relay nodes ordered by insertion ID.
func (s *Store) ListRelays(ctx context.Context) ([]RelayNode, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, base_url, enabled, created_at FROM relays ORDER BY id ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []RelayNode
	for rows.Next() {
		var (
			rn          RelayNode
			enabledInt  int
			createdUnix int64
		)
		if err := rows.Scan(&rn.ID, &rn.Name, &rn.BaseURL, &enabledInt, &createdUnix); err != nil {
			return nil, err
		}
		rn.Enabled = enabledInt != 0
		rn.CreatedAt = time.Unix(createdUnix, 0).UTC()
		out = append(out, rn)
	}
	return out, rows.Err()
}

// SetRelayEnabled toggles whether a relay node participates in round-robin link distribution.
func (s *Store) SetRelayEnabled(ctx context.Context, id int64, enabled bool) (bool, error) {
	v := 0
	if enabled {
		v = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE relays SET enabled = ? WHERE id = ?`, v, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// RemoveRelay removes a registered Edge Relay node from SQLite.
func (s *Store) RemoveRelay(ctx context.Context, id int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM relays WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// CreateLink generates a cryptographically random independent link ID and persists it.
func (s *Store) CreateLink(ctx context.Context, p CreateLinkParams) (Link, error) {
	if p.File.ChannelID <= 0 || p.File.MessageID <= 0 || p.File.DocID == 0 || p.File.Size <= 0 {
		return Link{}, errors.New("invalid verified video metadata")
	}
	now := p.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var expiresAt *time.Time
	var expiresSQL sql.NullInt64
	switch p.ExpiryType {
	case Expiry1H:
		t := now.Add(time.Hour)
		expiresAt = &t
		expiresSQL = sql.NullInt64{Int64: t.Unix(), Valid: true}
	case Expiry2H:
		t := now.Add(2 * time.Hour)
		expiresAt = &t
		expiresSQL = sql.NullInt64{Int64: t.Unix(), Valid: true}
	case ExpiryCustom:
		if p.Duration <= 0 {
			return Link{}, errors.New("custom expiry duration must be positive")
		}
		t := now.Add(p.Duration)
		expiresAt = &t
		expiresSQL = sql.NullInt64{Int64: t.Unix(), Valid: true}
	case ExpiryNever:
		// Truly no expiration date: expiresAt stays nil and SQL column stores NULL.
		expiresAt = nil
		expiresSQL = sql.NullInt64{Valid: false}
	default:
		return Link{}, fmt.Errorf("invalid expiry type %q", p.ExpiryType)
	}

	id, err := newLinkID()
	if err != nil {
		return Link{}, fmt.Errorf("generate link id: %w", err)
	}

	mime := media.NormalizeVideoMIME(p.File.MIME, p.File.FileName)
	fileName := media.SafeFileName(p.File.FileName, p.File.MessageID, mime)
	ext := p.File.Ext
	if ext == "" {
		ext = media.VideoExtension(fileName, mime)
	}
	msgDate := p.File.Date.UTC()
	if msgDate.IsZero() {
		msgDate = now
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO links (
			id, channel_id, message_id, doc_id, file_size, mime, file_name, file_ext,
			msg_date_unix, expiry_type, expires_at, revoked_at, created_at, created_by
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?, ?)
	`,
		id, p.File.ChannelID, p.File.MessageID, p.File.DocID, p.File.Size,
		mime, fileName, ext, msgDate.Unix(), string(p.ExpiryType),
		expiresSQL, now.Unix(), p.CreatedBy,
	)
	if err != nil {
		return Link{}, err
	}

	return Link{
		ID:         id,
		ChannelID:  p.File.ChannelID,
		MessageID:  p.File.MessageID,
		DocID:      p.File.DocID,
		FileSize:   p.File.Size,
		MIME:       mime,
		FileName:   fileName,
		FileExt:    ext,
		MsgDate:    msgDate,
		ExpiryType: p.ExpiryType,
		ExpiresAt:  expiresAt,
		RevokedAt:  nil,
		CreatedAt:  now,
		CreatedBy:  p.CreatedBy,
	}, nil
}

// GetLink fetches a link regardless of expiry/revocation status.
func (s *Store) GetLink(ctx context.Context, id string) (Link, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, channel_id, message_id, doc_id, file_size, mime, file_name, file_ext,
		       msg_date_unix, expiry_type, expires_at, revoked_at, created_at, created_by
		FROM links WHERE id = ?
	`, id)
	l, err := scanLink(row)
	if errors.Is(err, sql.ErrNoRows) {
		return Link{}, ErrNotFound
	}
	return l, err
}

// ResolveActiveLink returns the link only if it exists, is not revoked, and has not expired at now.
// Uses a short-lived in-memory cache (15s TTL) invalidated immediately on revocation so HTTP
// range bursts do not contend on SQLite's single connection.
func (s *Store) ResolveActiveLink(ctx context.Context, id string, now time.Time) (Link, error) {
	s.linkMu.RLock()
	ce, ok := s.linkCache[id]
	s.linkMu.RUnlock()
	if ok && time.Since(ce.fetchedAt) < linkCacheTTL {
		return checkLinkActive(ce.link, now)
	}

	l, err := s.GetLink(ctx, id)
	if err != nil {
		return Link{}, err
	}

	s.linkMu.Lock()
	if len(s.linkCache) >= linkCacheMaxEntries {
		clear(s.linkCache)
	}
	s.linkCache[id] = cachedLink{link: l, fetchedAt: time.Now()}
	s.linkMu.Unlock()

	return checkLinkActive(l, now)
}

func checkLinkActive(l Link, now time.Time) (Link, error) {
	if l.RevokedAt != nil {
		return Link{}, ErrLinkRevoked
	}
	if l.ExpiresAt != nil && !now.UTC().Before(*l.ExpiresAt) {
		return Link{}, ErrLinkExpired
	}
	return l, nil
}

// ListActiveLinks returns currently active links (not revoked and either never-expiring or expires_at > now),
// ordered newest first, along with the total active count.
func (s *Store) ListActiveLinks(ctx context.Context, now time.Time, limit, offset int) ([]Link, int, error) {
	nowUnix := now.UTC().Unix()
	var total int
	if err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM links
		WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)
	`, nowUnix).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 10
	}
	if offset < 0 {
		offset = 0
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, channel_id, message_id, doc_id, file_size, mime, file_name, file_ext,
		       msg_date_unix, expiry_type, expires_at, revoked_at, created_at, created_by
		FROM links
		WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)
		ORDER BY created_at DESC, rowid DESC
		LIMIT ? OFFSET ?
	`, nowUnix, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var out []Link
	for rows.Next() {
		l, err := scanLink(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, l)
	}
	return out, total, rows.Err()
}

// RevokeLink marks a single link ID as revoked. Other links (even to the same message) are untouched.
// Returns revoked=true if the link transitioned from active to revoked.
func (s *Store) RevokeLink(ctx context.Context, id string, now time.Time) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE links SET revoked_at = ? WHERE id = ? AND revoked_at IS NULL
	`, now.UTC().Unix(), id)
	if err != nil {
		return false, err
	}
	s.linkMu.Lock()
	delete(s.linkCache, id)
	s.linkMu.Unlock()
	n, err := res.RowsAffected()
	return n > 0, err
}

// RevokeAllActiveLinks revokes every currently active link and returns how many were revoked.
func (s *Store) RevokeAllActiveLinks(ctx context.Context, now time.Time) (int64, error) {
	nowUnix := now.UTC().Unix()
	res, err := s.db.ExecContext(ctx, `
		UPDATE links SET revoked_at = ?
		WHERE revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?)
	`, nowUnix, nowUnix)
	if err != nil {
		return 0, err
	}
	s.linkMu.Lock()
	clear(s.linkCache)
	s.linkMu.Unlock()
	return res.RowsAffected()
}

// LinkStats returns active, expired, revoked, and total link counts at now.
func (s *Store) LinkStats(ctx context.Context, now time.Time) (LinkStats, error) {
	nowUnix := now.UTC().Unix()
	var st LinkStats
	err := s.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN revoked_at IS NULL AND (expires_at IS NULL OR expires_at > ?) THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN revoked_at IS NULL AND expires_at IS NOT NULL AND expires_at <= ? THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN revoked_at IS NOT NULL THEN 1 ELSE 0 END), 0),
			COUNT(*)
		FROM links
	`, nowUnix, nowUnix).Scan(&st.Active, &st.Expired, &st.Revoked, &st.Total)
	return st, err
}

// RawExpiresAtIsNull returns whether the SQL column expires_at is literally NULL for id.
// Exposed for verification and tests.
func (s *Store) RawExpiresAtIsNull(ctx context.Context, id string) (bool, error) {
	var v sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT expires_at FROM links WHERE id = ?`, id).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, err
	}
	return !v.Valid, nil
}

type scanner interface {
	Scan(dest ...any) error
}

func scanLink(row scanner) (Link, error) {
	var (
		l           Link
		msgDateUnix int64
		expType     string
		expAt       sql.NullInt64
		revAt       sql.NullInt64
		createdAt   int64
	)
	err := row.Scan(
		&l.ID, &l.ChannelID, &l.MessageID, &l.DocID, &l.FileSize,
		&l.MIME, &l.FileName, &l.FileExt, &msgDateUnix, &expType,
		&expAt, &revAt, &createdAt, &l.CreatedBy,
	)
	if err != nil {
		return Link{}, err
	}
	l.MsgDate = time.Unix(msgDateUnix, 0).UTC()
	l.ExpiryType = ExpiryType(expType)
	if expAt.Valid {
		t := time.Unix(expAt.Int64, 0).UTC()
		l.ExpiresAt = &t
	}
	if revAt.Valid {
		t := time.Unix(revAt.Int64, 0).UTC()
		l.RevokedAt = &t
	}
	l.CreatedAt = time.Unix(createdAt, 0).UTC()
	return l, nil
}

func newLinkID() (string, error) {
	var raw [24]byte // 192 bits of entropy -> 32 URL-safe base64 chars
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), nil
}
