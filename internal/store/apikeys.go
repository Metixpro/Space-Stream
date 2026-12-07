package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

var (
	ErrAPIKeyNotFound = errors.New("api key not found")
	ErrAPIKeyInvalid  = errors.New("invalid api key")
	ErrAPIKeyBanned   = errors.New("api key is banned")
	ErrAPIKeyFrozen   = errors.New("api key is temporarily frozen")
)

const (
	keyAPIBaseURL    = "api_base_url"
	keyAPIPrefix     = "api_prefix"
	DefaultAPIPrefix = "/api/v1"
)

// QuotaExceededError describes which window and metric exceeded its configured limit.
type QuotaExceededError struct {
	Window string `json:"window"` // "daily", "weekly", "monthly"
	Metric string `json:"metric"` // "requests", "files", "bytes"
	Used   int64  `json:"used"`
	Limit  int64  `json:"limit"`
}

func (e *QuotaExceededError) Error() string {
	return fmt.Sprintf("%s %s quota exceeded (%d/%d)", e.Window, e.Metric, e.Used, e.Limit)
}

// APIKeyLimits holds per-window caps for requests (rebs), uploaded files, and uploaded bytes.
// A value of 0 means unlimited for that metric/window.
type APIKeyLimits struct {
	DailyRequests   int64 `json:"daily_requests"`
	WeeklyRequests  int64 `json:"weekly_requests"`
	MonthlyRequests int64 `json:"monthly_requests"`

	DailyFiles   int64 `json:"daily_files"`
	WeeklyFiles  int64 `json:"weekly_files"`
	MonthlyFiles int64 `json:"monthly_files"`

	DailyBytes   int64 `json:"daily_bytes"`
	WeeklyBytes  int64 `json:"weekly_bytes"`
	MonthlyBytes int64 `json:"monthly_bytes"`
}

// APIKey represents one API credential managed inside the Telegram bot.
type APIKey struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	KeyPrefix   string       `json:"key_prefix"`
	Banned      bool         `json:"banned"`
	FrozenUntil *time.Time   `json:"frozen_until,omitempty"`
	Limits      APIKeyLimits `json:"limits"`
	CreatedAt   time.Time    `json:"created_at"`
	CreatedBy   int64        `json:"created_by"`
	LastUsedAt  *time.Time   `json:"last_used_at,omitempty"`
}

// IsFrozen reports whether the key is temporarily suspended at now.
func (k APIKey) IsFrozen(now time.Time) bool {
	return k.FrozenUntil != nil && now.UTC().Before(*k.FrozenUntil)
}

// APIUsagePeriod stores usage counters for one time window.
type APIUsagePeriod struct {
	PeriodKey string `json:"period_key"`
	Requests  int64  `json:"requests"`
	Files     int64  `json:"files"`
	Bytes     int64  `json:"bytes"`
}

// APIKeyUsage aggregates daily, weekly, monthly, and all-time usage for an API key.
type APIKeyUsage struct {
	Daily   APIUsagePeriod `json:"daily"`
	Weekly  APIUsagePeriod `json:"weekly"`
	Monthly APIUsagePeriod `json:"monthly"`
	Total   APIUsagePeriod `json:"total"`
}

// APIKeySummary summarizes all API keys and aggregate consumption.
type APIKeySummary struct {
	TotalKeys  int
	ActiveKeys int
	FrozenKeys int
	BannedKeys int
	TotalReqs  int64
	TotalFiles int64
	TotalBytes int64
}

// CreateAPIKeyParams configures a newly issued API key.
type CreateAPIKeyParams struct {
	Name      string
	Limits    APIKeyLimits
	CreatedBy int64
	Now       time.Time
}

// APIBaseURL returns the configured API base URL, falling back to fallback (PUBLIC_BASE_URL).
func (s *Store) APIBaseURL(ctx context.Context, fallback string) (string, error) {
	v, ok, err := s.GetSetting(ctx, keyAPIBaseURL)
	if err != nil {
		return strings.TrimRight(fallback, "/"), err
	}
	if ok && strings.TrimSpace(v) != "" {
		return strings.TrimRight(strings.TrimSpace(v), "/"), nil
	}
	return s.PublicBaseURL(ctx, fallback)
}

// SetAPIBaseURL persists a custom API base URL or resets it when rawURL is empty.
func (s *Store) SetAPIBaseURL(ctx context.Context, rawURL string) error {
	clean := strings.TrimRight(strings.TrimSpace(rawURL), "/")
	if clean == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, keyAPIBaseURL)
		return err
	}
	u, err := url.Parse(clean)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return errors.New("api base URL must be a valid http or https URL")
	}
	return s.SetSetting(ctx, keyAPIBaseURL, clean)
}

// APIPrefix returns the normalized HTTP route prefix for the REST API (default "/api/v1").
func (s *Store) APIPrefix(ctx context.Context) string {
	v, ok, err := s.GetSetting(ctx, keyAPIPrefix)
	if err != nil || !ok {
		return DefaultAPIPrefix
	}
	norm, err := NormalizeAPIPrefix(v)
	if err != nil {
		return DefaultAPIPrefix
	}
	return norm
}

// SetAPIPrefix validates and stores the HTTP route prefix for the REST API.
func (s *Store) SetAPIPrefix(ctx context.Context, raw string) (string, error) {
	norm, err := NormalizeAPIPrefix(raw)
	if err != nil {
		return "", err
	}
	if err := s.SetSetting(ctx, keyAPIPrefix, norm); err != nil {
		return "", err
	}
	return norm, nil
}

// NormalizeAPIPrefix ensures a leading slash, no trailing slash, and no collision with /stream or /healthz.
func NormalizeAPIPrefix(raw string) (string, error) {
	p := strings.TrimSpace(raw)
	if p == "" {
		return DefaultAPIPrefix, nil
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = strings.TrimRight(p, "/")
	if p == "" || p == "/" || strings.ContainsAny(p, " \t\r\n?#") {
		return "", errors.New("invalid API path prefix")
	}
	low := strings.ToLower(p)
	if low == "/stream" || strings.HasPrefix(low, "/stream/") || low == "/healthz" {
		return "", errors.New("API path conflicts with streaming routes")
	}
	return p, nil
}

// CreateAPIKey generates a random ssk_ API key, persists its hash and encrypted secret, and returns the plaintext once.
func (s *Store) CreateAPIKey(ctx context.Context, p CreateAPIKeyParams) (APIKey, string, error) {
	name := strings.TrimSpace(p.Name)
	if name == "" {
		name = "API Key"
	}
	now := p.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}

	var idRaw [8]byte
	if _, err := rand.Read(idRaw[:]); err != nil {
		return APIKey{}, "", err
	}
	id := hex.EncodeToString(idRaw[:])

	var secRaw [24]byte
	if _, err := rand.Read(secRaw[:]); err != nil {
		return APIKey{}, "", err
	}
	plain := "ssk_" + base64.RawURLEncoding.EncodeToString(secRaw[:])
	prefix := plain[:10] + "..." + plain[len(plain)-4:]
	hash := hashAPIKey(plain)

	enc := ""
	if k, err := s.encryptionKey(); err == nil {
		if sealed, encErr := encryptSecret(k, plain); encErr == nil {
			enc = sealed
		}
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO api_keys (
			id, name, key_prefix, key_hash, key_enc, banned, frozen_until,
			daily_req_limit, weekly_req_limit, monthly_req_limit,
			daily_file_limit, weekly_file_limit, monthly_file_limit,
			daily_bytes_limit, weekly_bytes_limit, monthly_bytes_limit,
			created_at, created_by, last_used_at
		) VALUES (?, ?, ?, ?, ?, 0, NULL, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL)
	`,
		id, name, prefix, hash, enc,
		max64(0, p.Limits.DailyRequests), max64(0, p.Limits.WeeklyRequests), max64(0, p.Limits.MonthlyRequests),
		max64(0, p.Limits.DailyFiles), max64(0, p.Limits.WeeklyFiles), max64(0, p.Limits.MonthlyFiles),
		max64(0, p.Limits.DailyBytes), max64(0, p.Limits.WeeklyBytes), max64(0, p.Limits.MonthlyBytes),
		now.Unix(), p.CreatedBy,
	)
	if err != nil {
		return APIKey{}, "", err
	}

	return APIKey{
		ID:        id,
		Name:      name,
		KeyPrefix: prefix,
		Limits:    p.Limits,
		CreatedAt: now,
		CreatedBy: p.CreatedBy,
	}, plain, nil
}

// GetAPIKey fetches an API key record by ID.
func (s *Store) GetAPIKey(ctx context.Context, id string) (APIKey, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, key_prefix, banned, frozen_until,
		       daily_req_limit, weekly_req_limit, monthly_req_limit,
		       daily_file_limit, weekly_file_limit, monthly_file_limit,
		       daily_bytes_limit, weekly_bytes_limit, monthly_bytes_limit,
		       created_at, created_by, last_used_at
		FROM api_keys WHERE id = ?
	`, id)
	k, err := scanAPIKey(row)
	if errors.Is(err, sql.ErrNoRows) {
		return APIKey{}, ErrAPIKeyNotFound
	}
	return k, err
}

// RevealAPIKeySecret decrypts and returns the full ssk_ API key for authorized admins.
func (s *Store) RevealAPIKeySecret(ctx context.Context, id string) (string, error) {
	var enc string
	err := s.db.QueryRowContext(ctx, `SELECT key_enc FROM api_keys WHERE id = ?`, id).Scan(&enc)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrAPIKeyNotFound
	}
	if err != nil {
		return "", err
	}
	if enc == "" {
		return "", errors.New("secret not stored")
	}
	key, err := s.encryptionKey()
	if err != nil {
		return "", err
	}
	return decryptSecret(key, enc)
}

// ListAPIKeys returns all API keys ordered newest first.
func (s *Store) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, key_prefix, banned, frozen_until,
		       daily_req_limit, weekly_req_limit, monthly_req_limit,
		       daily_file_limit, weekly_file_limit, monthly_file_limit,
		       daily_bytes_limit, weekly_bytes_limit, monthly_bytes_limit,
		       created_at, created_by, last_used_at
		FROM api_keys
		ORDER BY created_at DESC, rowid DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []APIKey
	for rows.Next() {
		k, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

// APIKeySummaryStats returns counts of active/frozen/banned keys and aggregate usage.
func (s *Store) APIKeySummaryStats(ctx context.Context, now time.Time) (APIKeySummary, error) {
	keys, err := s.ListAPIKeys(ctx)
	if err != nil {
		return APIKeySummary{}, err
	}
	var sum APIKeySummary
	sum.TotalKeys = len(keys)
	for _, k := range keys {
		switch {
		case k.Banned:
			sum.BannedKeys++
		case k.IsFrozen(now):
			sum.FrozenKeys++
		default:
			sum.ActiveKeys++
		}
	}
	_ = s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(requests), 0), COALESCE(SUM(files), 0), COALESCE(SUM(bytes), 0)
		FROM api_key_usage WHERE period_type = 'total'
	`).Scan(&sum.TotalReqs, &sum.TotalFiles, &sum.TotalBytes)
	return sum, nil
}

// AuthenticateAPIKey verifies a bearer/header secret and checks ban and temporary freeze status.
func (s *Store) AuthenticateAPIKey(ctx context.Context, rawSecret string, now time.Time) (APIKey, error) {
	secret := strings.TrimSpace(rawSecret)
	if !strings.HasPrefix(secret, "ssk_") {
		return APIKey{}, ErrAPIKeyInvalid
	}
	row := s.db.QueryRowContext(ctx, `
		SELECT id, name, key_prefix, banned, frozen_until,
		       daily_req_limit, weekly_req_limit, monthly_req_limit,
		       daily_file_limit, weekly_file_limit, monthly_file_limit,
		       daily_bytes_limit, weekly_bytes_limit, monthly_bytes_limit,
		       created_at, created_by, last_used_at
		FROM api_keys WHERE key_hash = ?
	`, hashAPIKey(secret))
	k, err := scanAPIKey(row)
	if errors.Is(err, sql.ErrNoRows) {
		return APIKey{}, ErrAPIKeyInvalid
	}
	if err != nil {
		return APIKey{}, err
	}
	if k.Banned {
		return k, ErrAPIKeyBanned
	}
	if k.IsFrozen(now) {
		return k, ErrAPIKeyFrozen
	}
	return k, nil
}

// SetAPIKeyBanned toggles permanent ban status on an API key.
func (s *Store) SetAPIKeyBanned(ctx context.Context, id string, banned bool) (bool, error) {
	v := 0
	if banned {
		v = 1
	}
	res, err := s.db.ExecContext(ctx, `UPDATE api_keys SET banned = ? WHERE id = ?`, v, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// SetAPIKeyFrozen sets or clears a temporary expiration timestamp (freeze) on an API key.
func (s *Store) SetAPIKeyFrozen(ctx context.Context, id string, frozenUntil *time.Time) (bool, error) {
	var val sql.NullInt64
	if frozenUntil != nil {
		val = sql.NullInt64{Int64: frozenUntil.UTC().Unix(), Valid: true}
	}
	res, err := s.db.ExecContext(ctx, `UPDATE api_keys SET frozen_until = ? WHERE id = ?`, val, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// UpdateAPIKeyLimits persists daily, weekly, and monthly limits for an API key.
func (s *Store) UpdateAPIKeyLimits(ctx context.Context, id string, l APIKeyLimits) (bool, error) {
	res, err := s.db.ExecContext(ctx, `
		UPDATE api_keys SET
			daily_req_limit = ?, weekly_req_limit = ?, monthly_req_limit = ?,
			daily_file_limit = ?, weekly_file_limit = ?, monthly_file_limit = ?,
			daily_bytes_limit = ?, weekly_bytes_limit = ?, monthly_bytes_limit = ?
		WHERE id = ?
	`,
		max64(0, l.DailyRequests), max64(0, l.WeeklyRequests), max64(0, l.MonthlyRequests),
		max64(0, l.DailyFiles), max64(0, l.WeeklyFiles), max64(0, l.MonthlyFiles),
		max64(0, l.DailyBytes), max64(0, l.WeeklyBytes), max64(0, l.MonthlyBytes),
		id,
	)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeleteAPIKey deletes an API key and its usage counters.
func (s *Store) DeleteAPIKey(ctx context.Context, id string) (bool, error) {
	_, _ = s.db.ExecContext(ctx, `DELETE FROM api_key_usage WHERE key_id = ?`, id)
	res, err := s.db.ExecContext(ctx, `DELETE FROM api_keys WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// GetAPIKeyUsage returns current daily, weekly, monthly, and total usage for keyID at now.
func (s *Store) GetAPIKeyUsage(ctx context.Context, keyID string, now time.Time) (APIKeyUsage, error) {
	dKey, wKey, mKey := periodKeys(now)
	u := APIKeyUsage{
		Daily:   APIUsagePeriod{PeriodKey: dKey},
		Weekly:  APIUsagePeriod{PeriodKey: wKey},
		Monthly: APIUsagePeriod{PeriodKey: mKey},
		Total:   APIUsagePeriod{PeriodKey: "all"},
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT period_type, period_key, requests, files, bytes
		FROM api_key_usage
		WHERE key_id = ? AND (
			(period_type = 'daily' AND period_key = ?) OR
			(period_type = 'weekly' AND period_key = ?) OR
			(period_type = 'monthly' AND period_key = ?) OR
			(period_type = 'total' AND period_key = 'all')
		)
	`, keyID, dKey, wKey, mKey)
	if err != nil {
		return u, err
	}
	defer rows.Close()

	for rows.Next() {
		var pType, pKey string
		var reqs, files, b int64
		if err := rows.Scan(&pType, &pKey, &reqs, &files, &b); err != nil {
			return u, err
		}
		p := APIUsagePeriod{PeriodKey: pKey, Requests: reqs, Files: files, Bytes: b}
		switch pType {
		case "daily":
			u.Daily = p
		case "weekly":
			u.Weekly = p
		case "monthly":
			u.Monthly = p
		case "total":
			u.Total = p
		}
	}
	return u, rows.Err()
}

// RemainingBytesCapacity returns the tightest remaining byte budget across daily/weekly/monthly limits (-1 if unlimited).
func (k APIKey) RemainingBytesCapacity(u APIKeyUsage) int64 {
	rem := int64(-1)
	check := func(limit, used int64) {
		if limit <= 0 {
			return
		}
		r := max64(0, limit-used)
		if rem < 0 || r < rem {
			rem = r
		}
	}
	check(k.Limits.DailyBytes, u.Daily.Bytes)
	check(k.Limits.WeeklyBytes, u.Weekly.Bytes)
	check(k.Limits.MonthlyBytes, u.Monthly.Bytes)
	return rem
}

// CheckAPIQuotaAvailable verifies whether adding (reqDelta, fileDelta, bytesDelta) fits within all active limits.
func (s *Store) CheckAPIQuotaAvailable(ctx context.Context, k APIKey, reqDelta, fileDelta, bytesDelta int64, now time.Time) error {
	u, err := s.GetAPIKeyUsage(ctx, k.ID, now)
	if err != nil {
		return err
	}
	return validateQuota(k.Limits, u, reqDelta, fileDelta, bytesDelta)
}

// ConsumeAPIQuota atomically checks daily/weekly/monthly limits and increments usage counters.
func (s *Store) ConsumeAPIQuota(ctx context.Context, keyID string, reqDelta, fileDelta, bytesDelta int64, now time.Time) (APIKeyUsage, error) {
	ts := now.UTC()
	if ts.IsZero() {
		ts = time.Now().UTC()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return APIKeyUsage{}, err
	}
	defer func() { _ = tx.Rollback() }()

	row := tx.QueryRowContext(ctx, `
		SELECT id, name, key_prefix, banned, frozen_until,
		       daily_req_limit, weekly_req_limit, monthly_req_limit,
		       daily_file_limit, weekly_file_limit, monthly_file_limit,
		       daily_bytes_limit, weekly_bytes_limit, monthly_bytes_limit,
		       created_at, created_by, last_used_at
		FROM api_keys WHERE id = ?
	`, keyID)
	k, err := scanAPIKey(row)
	if errors.Is(err, sql.ErrNoRows) {
		return APIKeyUsage{}, ErrAPIKeyNotFound
	}
	if err != nil {
		return APIKeyUsage{}, err
	}
	if k.Banned {
		return APIKeyUsage{}, ErrAPIKeyBanned
	}
	if k.IsFrozen(ts) {
		return APIKeyUsage{}, ErrAPIKeyFrozen
	}

	dKey, wKey, mKey := periodKeys(ts)
	u := APIKeyUsage{
		Daily:   APIUsagePeriod{PeriodKey: dKey},
		Weekly:  APIUsagePeriod{PeriodKey: wKey},
		Monthly: APIUsagePeriod{PeriodKey: mKey},
		Total:   APIUsagePeriod{PeriodKey: "all"},
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT period_type, period_key, requests, files, bytes
		FROM api_key_usage
		WHERE key_id = ? AND (
			(period_type = 'daily' AND period_key = ?) OR
			(period_type = 'weekly' AND period_key = ?) OR
			(period_type = 'monthly' AND period_key = ?) OR
			(period_type = 'total' AND period_key = 'all')
		)
	`, keyID, dKey, wKey, mKey)
	if err != nil {
		return APIKeyUsage{}, err
	}
	for rows.Next() {
		var pType, pKey string
		var reqs, files, b int64
		if scanErr := rows.Scan(&pType, &pKey, &reqs, &files, &b); scanErr != nil {
			rows.Close()
			return APIKeyUsage{}, scanErr
		}
		p := APIUsagePeriod{PeriodKey: pKey, Requests: reqs, Files: files, Bytes: b}
		switch pType {
		case "daily":
			u.Daily = p
		case "weekly":
			u.Weekly = p
		case "monthly":
			u.Monthly = p
		case "total":
			u.Total = p
		}
	}
	rows.Close()

	if qErr := validateQuota(k.Limits, u, reqDelta, fileDelta, bytesDelta); qErr != nil {
		return u, qErr
	}

	periods := [][2]string{
		{"daily", dKey},
		{"weekly", wKey},
		{"monthly", mKey},
		{"total", "all"},
	}
	for _, pr := range periods {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO api_key_usage (key_id, period_type, period_key, requests, files, bytes)
			VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(key_id, period_type, period_key) DO UPDATE SET
				requests = api_key_usage.requests + excluded.requests,
				files = api_key_usage.files + excluded.files,
				bytes = api_key_usage.bytes + excluded.bytes
		`, keyID, pr[0], pr[1], reqDelta, fileDelta, bytesDelta); err != nil {
			return APIKeyUsage{}, err
		}
	}
	_, _ = tx.ExecContext(ctx, `UPDATE api_keys SET last_used_at = ? WHERE id = ?`, ts.Unix(), keyID)

	if err := tx.Commit(); err != nil {
		return APIKeyUsage{}, err
	}

	u.Daily.Requests += reqDelta
	u.Daily.Files += fileDelta
	u.Daily.Bytes += bytesDelta
	u.Weekly.Requests += reqDelta
	u.Weekly.Files += fileDelta
	u.Weekly.Bytes += bytesDelta
	u.Monthly.Requests += reqDelta
	u.Monthly.Files += fileDelta
	u.Monthly.Bytes += bytesDelta
	u.Total.Requests += reqDelta
	u.Total.Files += fileDelta
	u.Total.Bytes += bytesDelta
	return u, nil
}

func validateQuota(lim APIKeyLimits, u APIKeyUsage, reqDelta, fileDelta, bytesDelta int64) error {
	check := func(window, metric string, used, delta, limit int64) error {
		if limit > 0 && delta > 0 && used+delta > limit {
			return &QuotaExceededError{Window: window, Metric: metric, Used: used, Limit: limit}
		}
		return nil
	}
	if err := check("daily", "requests", u.Daily.Requests, reqDelta, lim.DailyRequests); err != nil {
		return err
	}
	if err := check("weekly", "requests", u.Weekly.Requests, reqDelta, lim.WeeklyRequests); err != nil {
		return err
	}
	if err := check("monthly", "requests", u.Monthly.Requests, reqDelta, lim.MonthlyRequests); err != nil {
		return err
	}
	if err := check("daily", "files", u.Daily.Files, fileDelta, lim.DailyFiles); err != nil {
		return err
	}
	if err := check("weekly", "files", u.Weekly.Files, fileDelta, lim.WeeklyFiles); err != nil {
		return err
	}
	if err := check("monthly", "files", u.Monthly.Files, fileDelta, lim.MonthlyFiles); err != nil {
		return err
	}
	if err := check("daily", "bytes", u.Daily.Bytes, bytesDelta, lim.DailyBytes); err != nil {
		return err
	}
	if err := check("weekly", "bytes", u.Weekly.Bytes, bytesDelta, lim.WeeklyBytes); err != nil {
		return err
	}
	if err := check("monthly", "bytes", u.Monthly.Bytes, bytesDelta, lim.MonthlyBytes); err != nil {
		return err
	}
	return nil
}

func periodKeys(now time.Time) (daily, weekly, monthly string) {
	t := now.UTC()
	daily = t.Format("2006-01-02")
	yr, wk := t.ISOWeek()
	weekly = fmt.Sprintf("%04d-W%02d", yr, wk)
	monthly = t.Format("2006-01")
	return
}

func hashAPIKey(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func scanAPIKey(row scanner) (APIKey, error) {
	var (
		k           APIKey
		bannedInt   int
		frozenAt    sql.NullInt64
		createdUnix int64
		lastUsed    sql.NullInt64
	)
	err := row.Scan(
		&k.ID, &k.Name, &k.KeyPrefix, &bannedInt, &frozenAt,
		&k.Limits.DailyRequests, &k.Limits.WeeklyRequests, &k.Limits.MonthlyRequests,
		&k.Limits.DailyFiles, &k.Limits.WeeklyFiles, &k.Limits.MonthlyFiles,
		&k.Limits.DailyBytes, &k.Limits.WeeklyBytes, &k.Limits.MonthlyBytes,
		&createdUnix, &k.CreatedBy, &lastUsed,
	)
	if err != nil {
		return APIKey{}, err
	}
	k.Banned = bannedInt != 0
	if frozenAt.Valid {
		t := time.Unix(frozenAt.Int64, 0).UTC()
		k.FrozenUntil = &t
	}
	k.CreatedAt = time.Unix(createdUnix, 0).UTC()
	if lastUsed.Valid {
		t := time.Unix(lastUsed.Int64, 0).UTC()
		k.LastUsedAt = &t
	}
	return k, nil
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
