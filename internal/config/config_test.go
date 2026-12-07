package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizeChannelID(t *testing.T) {
	tests := []struct {
		in      string
		want    int64
		wantErr error
		anyErr  bool
	}{
		{"-1001234567890", 1234567890, nil, false},
		{"1234567890", 1234567890, nil, false},
		{"https://t.me/c/2147483649/55", 2147483649, nil, false},
		{"t.me/c/2147483649/3/55?single", 2147483649, nil, false},
		{"-۱۰۰۱۲۳۴۵۶۷۸۹۰", 1234567890, nil, false},
		{"https://t.me/publicchannel/42", 0, ErrPublicLinkNotSupported, true},
		{"-123456", 0, nil, true},
		{"0", 0, nil, true},
		{"", 0, nil, true},
		{"not-a-channel", 0, nil, true},
	}
	for _, tc := range tests {
		got, err := NormalizeChannelID(tc.in)
		if tc.anyErr {
			if err == nil {
				t.Errorf("NormalizeChannelID(%q) = %d, want error", tc.in, got)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("NormalizeChannelID(%q) err = %v, want %v", tc.in, err, tc.wantErr)
			}
			continue
		}
		if err != nil || got != tc.want {
			t.Errorf("NormalizeChannelID(%q) = %d, %v; want %d", tc.in, got, err, tc.want)
		}
	}
}

func TestParseMessageRef(t *testing.T) {
	tests := []struct {
		in       string
		wantChan int64
		wantMsg  int
		hasChan  bool
		wantErr  error
		anyErr   bool
	}{
		{"https://t.me/c/1987654321/42", 1987654321, 42, true, nil, false},
		{"http://t.me/c/1987654321/42?single", 1987654321, 42, true, nil, false},
		{"t.me/c/1987654321/9/42", 1987654321, 42, true, nil, false},
		{"-1001987654321 42", 1987654321, 42, true, nil, false},
		{"1987654321 42", 1987654321, 42, true, nil, false},
		{"42", 0, 42, false, nil, false},
		{"۴۲", 0, 42, false, nil, false},
		{"https://t.me/publicchan/42", 0, 0, false, ErrPublicLinkNotSupported, true},
		{"https://t.me/c/1987654321", 0, 0, false, ErrInvalidMessageRef, true},
		{"https://example.com/video.mp4", 0, 0, false, ErrInvalidMessageRef, true},
		{"0", 0, 0, false, ErrInvalidMessageRef, true},
		{"-5", 0, 0, false, ErrInvalidMessageRef, true},
		{"abc", 0, 0, false, ErrInvalidMessageRef, true},
	}
	for _, tc := range tests {
		got, err := ParseMessageRef(tc.in)
		if tc.anyErr {
			if err == nil {
				t.Errorf("ParseMessageRef(%q) = %+v, want error", tc.in, got)
			}
			if tc.wantErr != nil && !errors.Is(err, tc.wantErr) {
				t.Errorf("ParseMessageRef(%q) err = %v, want %v", tc.in, err, tc.wantErr)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseMessageRef(%q) unexpected err: %v", tc.in, err)
			continue
		}
		if got.ChannelID != tc.wantChan || got.MessageID != tc.wantMsg || got.HasChannel != tc.hasChan {
			t.Errorf("ParseMessageRef(%q) = %+v, want (%d, %d, %v)", tc.in, got, tc.wantChan, tc.wantMsg, tc.hasChan)
		}
	}
}

func TestParseTokensAndAllowedUsersNeverLeakSecrets(t *testing.T) {
	tokens, err := ParseTokens("111:secretA, 222:secretB, 111:secretA")
	if err != nil || len(tokens) != 2 {
		t.Fatalf("ParseTokens = %v, %v", tokens, err)
	}
	_, err = ParseTokens("not-a-valid-secret-token")
	if err == nil {
		t.Fatal("expected error for invalid token")
	}
	if strings.Contains(err.Error(), "not-a-valid-secret-token") {
		t.Errorf("error leaked raw token value: %v", err)
	}

	users, err := ParseAllowedUserIDs("1001, 2002, ۱۰۰۱")
	if err != nil || len(users) != 2 || users[0] != 1001 || users[1] != 2002 {
		t.Fatalf("ParseAllowedUserIDs = %v, %v", users, err)
	}
	if _, err := ParseAllowedUserIDs("@username"); err == nil {
		t.Fatal("username should be rejected; only numeric Telegram IDs allowed")
	}
}

func TestWriteEnvFilePermissionsAndLoad(t *testing.T) {
	dir := t.TempDir()
	envFile := filepath.Join(dir, "config.env")
	keys := []string{
		"TELEGRAM_API_ID",
		"TELEGRAM_API_HASH",
		"MANAGER_BOT_TOKEN",
		"STREAM_BOT_TOKENS",
		"ALLOWED_USER_IDS",
		"PUBLIC_BASE_URL",
		"LISTEN_ADDR",
		"DATA_DIR",
		"CACHE_MAX_MB",
		"DEFAULT_LANGUAGE",
	}
	vals := map[string]string{
		"TELEGRAM_API_ID":   "123456",
		"TELEGRAM_API_HASH": "hash_super_secret",
		"MANAGER_BOT_TOKEN": "10001:mgr_secret",
		"STREAM_BOT_TOKENS": "20002:stream_secret_1,30003:stream_secret_2",
		"ALLOWED_USER_IDS":  "555111,555222",
		"PUBLIC_BASE_URL":   "https://stream.example.com/space-test/",
		"LISTEN_ADDR":       "127.0.0.1:18098",
		"DATA_DIR":          filepath.Join(dir, "data"),
		"CACHE_MAX_MB":      "256",
		"DEFAULT_LANGUAGE":  "fa",
	}
	if err := WriteEnvFile(envFile, keys, vals); err != nil {
		t.Fatal(err)
	}
	insecure, mode, err := CheckEnvFilePermissions(envFile)
	if err != nil {
		t.Fatal(err)
	}
	if insecure || mode != 0o600 {
		t.Fatalf("env file mode = %04o (insecure=%v), want 0600", mode, insecure)
	}

	// Clear relevant env vars for clean isolated Load test.
	for _, k := range append(keys, "CACHE_MAX_GB", "TELEGRAM_CHANNEL_ID", "BOT_API_BASE_URL", "STREAM_BOT_CONCURRENCY", "READAHEAD_BLOCKS") {
		t.Setenv(k, "")
	}
	cfg, err := Load(envFile)
	if err != nil {
		t.Fatalf("Load failed: %v", err)
	}
	if cfg.APIID != 123456 || cfg.BasePath() != "/space-test" || cfg.CacheBytes != 256<<20 || cfg.RAMCacheBytes != 128<<20 || len(cfg.StreamBotTokens) != 2 {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
	redacted := RedactSecrets("err calling https://api.telegram.org/bot10001:mgr_secret/getMe with hash_super_secret", cfg.Secrets()...)
	if strings.Contains(redacted, "mgr_secret") || strings.Contains(redacted, "hash_super_secret") {
		t.Fatalf("RedactSecrets leaked secret: %s", redacted)
	}

	if err := os.Chmod(envFile, 0o644); err != nil {
		t.Fatal(err)
	}
	if insecure, _, _ := CheckEnvFilePermissions(envFile); !insecure {
		t.Error("expected 0644 file to be flagged as insecure")
	}
}

func TestLoadSecretsFromCredentialsDirAndFileVars(t *testing.T) {
	dir := t.TempDir()
	credsDir := filepath.Join(dir, "creds")
	if err := os.MkdirAll(credsDir, 0o700); err != nil {
		t.Fatal(err)
	}

	writeSecret := func(path, val string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(val+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	writeSecret(filepath.Join(credsDir, "TELEGRAM_API_HASH"), "cred_api_hash_value")
	writeSecret(filepath.Join(credsDir, "MANAGER_BOT_TOKEN"), "111001:cred_mgr_secret")
	writeSecret(filepath.Join(credsDir, "STREAM_BOT_TOKENS"), "222002:cred_strm_secret")

	envFile := filepath.Join(dir, "nonsecret.env")
	if err := WriteEnvFile(envFile, []string{
		"TELEGRAM_API_ID",
		"ALLOWED_USER_IDS",
		"PUBLIC_BASE_URL",
		"LISTEN_ADDR",
		"DATA_DIR",
	}, map[string]string{
		"TELEGRAM_API_ID":  "123456",
		"ALLOWED_USER_IDS": "555111222",
		"PUBLIC_BASE_URL":  "https://stream.example.com/space-test",
		"LISTEN_ADDR":      "127.0.0.1:18098",
		"DATA_DIR":         filepath.Join(dir, "data"),
	}); err != nil {
		t.Fatal(err)
	}

	for _, k := range []string{
		"TELEGRAM_API_ID", "TELEGRAM_API_HASH", "MANAGER_BOT_TOKEN", "STREAM_BOT_TOKENS",
		"TELEGRAM_API_HASH_FILE", "MANAGER_BOT_TOKEN_FILE", "STREAM_BOT_TOKENS_FILE",
		"ALLOWED_USER_IDS", "PUBLIC_BASE_URL", "LISTEN_ADDR", "DATA_DIR",
		"CACHE_MAX_MB", "CACHE_MAX_GB", "TELEGRAM_CHANNEL_ID", "BOT_API_BASE_URL",
		"STREAM_BOT_CONCURRENCY", "READAHEAD_BLOCKS", "DEFAULT_LANGUAGE",
	} {
		t.Setenv(k, "")
	}
	t.Setenv("CREDENTIALS_DIRECTORY", credsDir)

	cfg, err := Load(envFile)
	if err != nil {
		t.Fatalf("Load with CREDENTIALS_DIRECTORY failed: %v", err)
	}
	if cfg.APIHash != "cred_api_hash_value" ||
		cfg.ManagerBotToken != "111001:cred_mgr_secret" ||
		len(cfg.StreamBotTokens) != 1 ||
		cfg.StreamBotTokens[0] != "222002:cred_strm_secret" {
		t.Fatalf("unexpected credentials loaded: %+v", cfg)
	}

	// Verify *_FILE overrides CREDENTIALS_DIRECTORY.
	overrideFile := filepath.Join(dir, "override_mgr_token")
	writeSecret(overrideFile, "333003:file_mgr_secret")
	t.Setenv("MANAGER_BOT_TOKEN_FILE", overrideFile)

	cfg2, err := Load(envFile)
	if err != nil {
		t.Fatalf("Load with *_FILE failed: %v", err)
	}
	if cfg2.ManagerBotToken != "333003:file_mgr_secret" {
		t.Fatalf("*_FILE did not override CREDENTIALS_DIRECTORY: got %q", cfg2.ManagerBotToken)
	}

	// Verify missing *_FILE returns an error naming the variable without leaking contents.
	t.Setenv("MANAGER_BOT_TOKEN_FILE", filepath.Join(dir, "does_not_exist"))
	_, err = Load(envFile)
	if err == nil || !strings.Contains(err.Error(), "MANAGER_BOT_TOKEN_FILE") {
		t.Fatalf("expected error naming MANAGER_BOT_TOKEN_FILE, got %v", err)
	}
}
