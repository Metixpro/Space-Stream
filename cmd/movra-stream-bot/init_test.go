package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"movra-stream-bot/internal/config"
)

func TestInitWritesRestrictedFileWithoutEchoingSecrets(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, "config.env")

	const (
		secretHash  = "deadbeef_super_secret_hash"
		secretMgr   = "111111:MGR_SECRET_VALUE"
		secretStrm1 = "222222:STRM_SECRET_ONE"
	)

	input := strings.Join([]string{
		"1234567",
		secretHash,
		secretMgr,
		secretStrm1,
		"987654321",
		"https://stream.example.com/movra",
		"127.0.0.1:18098",
		filepath.Join(dir, "data"),
		"512",
		"fa",
	}, "\n") + "\n"

	var out bytes.Buffer
	if err := runInitInteractive(envPath, strings.NewReader(input), &out); err != nil {
		t.Fatalf("runInitInteractive failed: %v", err)
	}
	if strings.Contains(out.String(), secretHash) ||
		strings.Contains(out.String(), secretMgr) ||
		strings.Contains(out.String(), secretStrm1) {
		t.Fatalf("init output echoed a secret:\n%s", out.String())
	}

	insecure, mode, err := config.CheckEnvFilePermissions(envPath)
	if err != nil || insecure || mode != 0o600 {
		t.Fatalf("env file permissions = %04o insecure=%v err=%v; want 0600", mode, insecure, err)
	}

	for _, k := range []string{
		"TELEGRAM_API_ID", "TELEGRAM_API_HASH", "MANAGER_BOT_TOKEN", "STREAM_BOT_TOKENS",
		"ALLOWED_USER_IDS", "PUBLIC_BASE_URL", "LISTEN_ADDR", "DATA_DIR", "CACHE_MAX_MB",
		"CACHE_MAX_GB", "DEFAULT_LANGUAGE", "TELEGRAM_CHANNEL_ID", "BOT_API_BASE_URL",
		"STREAM_BOT_CONCURRENCY", "READAHEAD_BLOCKS",
	} {
		t.Setenv(k, "")
	}
	cfg, err := config.Load(envPath)
	if err != nil {
		t.Fatalf("config.Load on generated file failed: %v", err)
	}
	if cfg.APIID != 1234567 || cfg.PublicBaseURL != "https://stream.example.com/movra" || len(cfg.AllowedUserIDs) != 1 || cfg.AllowedUserIDs[0] != 987654321 {
		t.Fatalf("unexpected loaded config: %+v", cfg)
	}
}
