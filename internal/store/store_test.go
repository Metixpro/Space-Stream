package store

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"space-stream-bot/internal/media"
)

func sampleFile(msgID int, name string) media.File {
	return media.File{
		ChannelID: 1234567890,
		MessageID: msgID,
		DocID:     int64(9000 + msgID),
		Size:      4 * media.BlockSize,
		MIME:      "application/octet-stream",
		FileName:  name,
		Date:      time.Unix(1700000000, 0).UTC(),
	}
}

func TestSettingsPersistAcrossRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "space-stream.db")
	ctx := context.Background()

	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetLanguage(ctx, "en"); err != nil {
		t.Fatal(err)
	}
	if err := st.SetChannel(ctx, ChannelConfig{ID: 1234567890, Title: "Private Movies"}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetUpdateOffset(ctx, 777); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()

	lang, err := reopened.Language(ctx, "fa")
	if err != nil || lang != "en" {
		t.Fatalf("Language after restart = %q, %v; want en", lang, err)
	}
	ch, ok, err := reopened.Channel(ctx)
	if err != nil || !ok || ch.ID != 1234567890 || ch.Title != "Private Movies" {
		t.Fatalf("Channel after restart = %+v, %v, %v", ch, ok, err)
	}
	off, err := reopened.UpdateOffset(ctx)
	if err != nil || off != 777 {
		t.Fatalf("UpdateOffset after restart = %d, %v", off, err)
	}
}

func TestFourExpiryModesIndependentIDsRevocationAndRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "space-stream.db")
	ctx := context.Background()
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	l1h, err := st.CreateLink(ctx, CreateLinkParams{File: sampleFile(10, "Film.mkv"), ExpiryType: Expiry1H, CreatedBy: 101, Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	l2h, err := st.CreateLink(ctx, CreateLinkParams{File: sampleFile(10, "Film.mkv"), ExpiryType: Expiry2H, CreatedBy: 101, Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	lCustom, err := st.CreateLink(ctx, CreateLinkParams{File: sampleFile(11, "Clip.mp4"), ExpiryType: ExpiryCustom, Duration: 10 * time.Second, CreatedBy: 101, Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	lNever, err := st.CreateLink(ctx, CreateLinkParams{File: sampleFile(12, "Archive.mkv"), ExpiryType: ExpiryNever, CreatedBy: 101, Now: t0})
	if err != nil {
		t.Fatal(err)
	}

	// Independent random IDs even for the same channel+message.
	if l1h.ID == l2h.ID {
		t.Fatal("two links for the same message got the same ID")
	}
	// StreamURL must not expose channel ID, message ID, or shared secrets.
	u := l1h.StreamURL("https://stream.example.com/space-test")
	if !strings.HasPrefix(u, "https://stream.example.com/space-test/stream/") || !strings.HasSuffix(u, ".mkv") {
		t.Fatalf("unexpected StreamURL: %s", u)
	}
	if strings.Contains(u, "1234567890") {
		t.Fatalf("StreamURL leaked channel ID: %s", u)
	}

	// Verify exact expiry timestamps and genuine SQL NULL for ExpiryNever.
	if l1h.ExpiresAt == nil || !l1h.ExpiresAt.Equal(t0.Add(time.Hour)) {
		t.Fatalf("1h expires_at = %v", l1h.ExpiresAt)
	}
	if l2h.ExpiresAt == nil || !l2h.ExpiresAt.Equal(t0.Add(2*time.Hour)) {
		t.Fatalf("2h expires_at = %v", l2h.ExpiresAt)
	}
	if lCustom.ExpiresAt == nil || !lCustom.ExpiresAt.Equal(t0.Add(10*time.Second)) {
		t.Fatalf("custom expires_at = %v", lCustom.ExpiresAt)
	}
	if lNever.ExpiresAt != nil {
		t.Fatalf("never-expiring link has non-nil ExpiresAt: %v", lNever.ExpiresAt)
	}
	isNull, err := st.RawExpiresAtIsNull(ctx, lNever.ID)
	if err != nil || !isNull {
		t.Fatalf("never-expiring link SQL expires_at IS NULL = %v, %v; want true", isNull, err)
	}

	// Revoking l1h must not affect l2h (same message) or others.
	revoked, err := st.RevokeLink(ctx, l1h.ID, t0.Add(time.Second))
	if err != nil || !revoked {
		t.Fatalf("RevokeLink = %v, %v", revoked, err)
	}
	if _, err := st.ResolveActiveLink(ctx, l1h.ID, t0.Add(2*time.Second)); !errors.Is(err, ErrLinkRevoked) {
		t.Fatalf("revoked link err = %v, want ErrLinkRevoked", err)
	}
	if _, err := st.ResolveActiveLink(ctx, l2h.ID, t0.Add(2*time.Second)); err != nil {
		t.Fatalf("sibling link affected by revoke: %v", err)
	}

	// Close & reopen SQLite (real restart persistence test).
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()

	// After restart:
	// - l1h stays revoked
	if _, err := reopened.ResolveActiveLink(ctx, l1h.ID, t0.Add(5*time.Second)); !errors.Is(err, ErrLinkRevoked) {
		t.Fatalf("revoked link after restart = %v", err)
	}
	// - lCustom valid at +5s, expired at +10s
	if _, err := reopened.ResolveActiveLink(ctx, lCustom.ID, t0.Add(5*time.Second)); err != nil {
		t.Fatalf("custom link before expiry = %v", err)
	}
	if _, err := reopened.ResolveActiveLink(ctx, lCustom.ID, t0.Add(10*time.Second)); !errors.Is(err, ErrLinkExpired) {
		t.Fatalf("custom link at expiry = %v, want ErrLinkExpired", err)
	}
	// - l2h stays valid at +1h, expired at +2h
	if _, err := reopened.ResolveActiveLink(ctx, l2h.ID, t0.Add(time.Hour)); err != nil {
		t.Fatalf("2h link at +1h = %v", err)
	}
	if _, err := reopened.ResolveActiveLink(ctx, l2h.ID, t0.Add(2*time.Hour)); !errors.Is(err, ErrLinkExpired) {
		t.Fatalf("2h link at +2h = %v, want ErrLinkExpired", err)
	}
	// - lNever stays valid even 100 years later and still has SQL NULL expires_at
	gotNever, err := reopened.ResolveActiveLink(ctx, lNever.ID, t0.AddDate(100, 0, 0))
	if err != nil || gotNever.ExpiresAt != nil {
		t.Fatalf("never link 100y later = %+v, %v", gotNever, err)
	}

	// ListActiveLinks at t0+30s should return only l2h and lNever (l1h revoked, lCustom expired).
	active, total, err := reopened.ListActiveLinks(ctx, t0.Add(30*time.Second), 10, 0)
	if err != nil || total != 2 || len(active) != 2 {
		t.Fatalf("ListActiveLinks = len %d total %d err %v; want 2", len(active), total, err)
	}
}

func TestPublicBaseURLAdminsStatsAndRevokeAll(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "space-stream.db")
	ctx := context.Background()
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	// PublicBaseURL fallback, invalid rejection, valid set, restart persistence, and reset.
	if got, err := st.PublicBaseURL(ctx, "https://default.example.com/"); err != nil || got != "https://default.example.com" {
		t.Fatalf("fallback PublicBaseURL = %q, %v", got, err)
	}
	if err := st.SetPublicBaseURL(ctx, "ftp://bad"); err == nil {
		t.Fatal("expected error for non-http PublicBaseURL")
	}
	if err := st.SetPublicBaseURL(ctx, "https://relay.iran.example.com/space/"); err != nil {
		t.Fatal(err)
	}
	if got, err := st.PublicBaseURL(ctx, "https://default.example.com"); err != nil || got != "https://relay.iran.example.com/space" {
		t.Fatalf("overridden PublicBaseURL = %q, %v", got, err)
	}

	// ExtraAllowedUsers add/dedup/remove/invalid.
	if _, err := st.AddAllowedUser(ctx, 0); err == nil {
		t.Fatal("expected error adding user 0")
	}
	added, err := st.AddAllowedUser(ctx, 2001)
	if err != nil || !added {
		t.Fatalf("AddAllowedUser(2001) = %v, %v", added, err)
	}
	if dup, err := st.AddAllowedUser(ctx, 2001); err != nil || dup {
		t.Fatalf("duplicate AddAllowedUser = %v, %v", dup, err)
	}
	if added2, err := st.AddAllowedUser(ctx, 2002); err != nil || !added2 {
		t.Fatalf("AddAllowedUser(2002) = %v, %v", added2, err)
	}

	// Links for stats & RevokeAllActiveLinks.
	lActive1, err := st.CreateLink(ctx, CreateLinkParams{File: sampleFile(1, "A.mkv"), ExpiryType: ExpiryNever, CreatedBy: 1, Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	lActive2, err := st.CreateLink(ctx, CreateLinkParams{File: sampleFile(2, "B.mp4"), ExpiryType: Expiry1H, CreatedBy: 1, Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	lExpired, err := st.CreateLink(ctx, CreateLinkParams{File: sampleFile(3, "C.mp4"), ExpiryType: ExpiryCustom, Duration: 10 * time.Second, CreatedBy: 1, Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	lRevoked, err := st.CreateLink(ctx, CreateLinkParams{File: sampleFile(4, "D.mkv"), ExpiryType: Expiry2H, CreatedBy: 1, Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = st.RevokeLink(ctx, lRevoked.ID, t0.Add(time.Second))

	// Check stats at t0+20s: 2 active (lActive1, lActive2), 1 expired (lExpired), 1 revoked (lRevoked).
	stats, err := st.LinkStats(ctx, t0.Add(20*time.Second))
	if err != nil || stats != (LinkStats{Active: 2, Expired: 1, Revoked: 1, Total: 4}) {
		t.Fatalf("LinkStats = %+v, err=%v", stats, err)
	}

	// Reopen DB and verify override URL + extra admins + stats persist across restart.
	_ = st.Close()
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()

	if got, err := st2.PublicBaseURL(ctx, "https://default.example.com"); err != nil || got != "https://relay.iran.example.com/space" {
		t.Fatalf("PublicBaseURL after restart = %q, %v", got, err)
	}
	admins, err := st2.ExtraAllowedUsers(ctx)
	if err != nil || len(admins) != 2 || admins[0] != 2001 || admins[1] != 2002 {
		t.Fatalf("ExtraAllowedUsers after restart = %v, %v", admins, err)
	}

	// Remove admin & reset PublicBaseURL.
	if rem, err := st2.RemoveAllowedUser(ctx, 2001); err != nil || !rem {
		t.Fatalf("RemoveAllowedUser = %v, %v", rem, err)
	}
	if err := st2.SetPublicBaseURL(ctx, ""); err != nil {
		t.Fatal(err)
	}
	if got, err := st2.PublicBaseURL(ctx, "https://default.example.com"); err != nil || got != "https://default.example.com" {
		t.Fatalf("reset PublicBaseURL = %q, %v", got, err)
	}

	// Revoke all active links at t0+20s (should revoke only lActive1 & lActive2 = 2 rows).
	n, err := st2.RevokeAllActiveLinks(ctx, t0.Add(20*time.Second))
	if err != nil || n != 2 {
		t.Fatalf("RevokeAllActiveLinks = %d, %v; want 2", n, err)
	}
	if _, err := st2.ResolveActiveLink(ctx, lActive1.ID, t0.Add(25*time.Second)); !errors.Is(err, ErrLinkRevoked) {
		t.Fatalf("lActive1 err = %v", err)
	}
	if _, err := st2.ResolveActiveLink(ctx, lActive2.ID, t0.Add(25*time.Second)); !errors.Is(err, ErrLinkRevoked) {
		t.Fatalf("lActive2 err = %v", err)
	}
	if _, err := st2.ResolveActiveLink(ctx, lExpired.ID, t0.Add(25*time.Second)); !errors.Is(err, ErrLinkExpired) {
		t.Fatalf("lExpired err = %v", err)
	}
}

func TestEncryptedStreamBotsRuntimeSettingsAndLinkCache(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "space-stream.db")
	ctx := context.Background()
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	st, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}

	// Without key set, AddStreamBot must fail cleanly.
	if _, err := st.AddStreamBot(ctx, 111, "111:secretA", 1, t0); !errors.Is(err, ErrEncryptionKeyNotSet) {
		t.Fatalf("expected ErrEncryptionKeyNotSet, got %v", err)
	}

	key := DeriveSecretKey("api-hash-xyz", "mgr-token-123")
	st.SetEncryptionKey(key)

	added, err := st.AddStreamBot(ctx, 111, "111:secretA", 7, t0)
	if err != nil || !added {
		t.Fatalf("AddStreamBot = %v, %v", added, err)
	}
	if dup, err := st.AddStreamBot(ctx, 111, "111:secretA", 7, t0); err != nil || dup {
		t.Fatalf("duplicate AddStreamBot = %v, %v", dup, err)
	}
	if _, err := st.AddStreamBot(ctx, 222, "222:secretB", 7, t0.Add(time.Second)); err != nil {
		t.Fatal(err)
	}

	// Verify raw SQLite column does not store plaintext token.
	rawDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer rawDB.Close()
	var tokenEnc string
	if err := rawDB.QueryRow(`SELECT token_enc FROM stream_bots WHERE bot_id = 111`).Scan(&tokenEnc); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tokenEnc, "secretA") || !strings.HasPrefix(tokenEnc, "v1:") {
		t.Fatalf("stream_bots token_enc not properly encrypted: %q", tokenEnc)
	}

	// Tuning settings persistence & bounds checks.
	if err := st.SetCacheMaxBytes(ctx, 4<<30); err != nil {
		t.Fatal(err)
	}
	if err := st.SetRAMCacheBytes(ctx, 256<<20); err != nil {
		t.Fatal(err)
	}
	if err := st.SetReadaheadBlocks(ctx, 8); err != nil {
		t.Fatal(err)
	}
	if err := st.SetBotConcurrency(ctx, 4); err != nil {
		t.Fatal(err)
	}
	if err := st.SetEdgeCacheSeconds(ctx, 3600); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMaxActiveStreams(ctx, 500); err != nil {
		t.Fatal(err)
	}
	if err := st.SetBotConcurrency(ctx, 99); err == nil {
		t.Fatal("expected error for out-of-range concurrency")
	}
	if err := st.SetEdgeCacheSeconds(ctx, 999999); err == nil {
		t.Fatal("expected error for out-of-range edge cache")
	}

	// Link cache concurrency + immediate revocation invalidation.
	l, err := st.CreateLink(ctx, CreateLinkParams{File: sampleFile(5, "Hot.mkv"), ExpiryType: Expiry1H, CreatedBy: 1, Now: t0})
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				if _, err := st.ResolveActiveLink(ctx, l.ID, t0.Add(time.Minute)); err != nil {
					t.Errorf("concurrent ResolveActiveLink failed: %v", err)
				}
			}
		}()
	}
	wg.Wait()

	if rev, err := st.RevokeLink(ctx, l.ID, t0.Add(2*time.Minute)); err != nil || !rev {
		t.Fatalf("RevokeLink = %v, %v", rev, err)
	}
	if _, err := st.ResolveActiveLink(ctx, l.ID, t0.Add(3*time.Minute)); !errors.Is(err, ErrLinkRevoked) {
		t.Fatalf("cached link not invalidated on revoke: %v", err)
	}

	// Restart SQLite and verify encrypted bots & settings survive.
	_ = st.Close()
	st2, err := Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	st2.SetEncryptionKey(key)

	bots, err := st2.ListStreamBots(ctx)
	if err != nil || len(bots) != 2 || bots[0].Token != "111:secretA" || bots[1].Token != "222:secretB" {
		t.Fatalf("ListStreamBots after restart = %+v, err=%v", bots, err)
	}
	if rem, err := st2.RemoveStreamBot(ctx, 111); err != nil || !rem {
		t.Fatalf("RemoveStreamBot = %v, %v", rem, err)
	}
	bots2, err := st2.ListStreamBots(ctx)
	if err != nil || len(bots2) != 1 || bots2[0].BotID != 222 {
		t.Fatalf("ListStreamBots after remove = %+v, err=%v", bots2, err)
	}

	if v, _ := st2.CacheMaxBytes(ctx, 1); v != 4<<30 {
		t.Fatalf("CacheMaxBytes = %d", v)
	}
	if v, _ := st2.RAMCacheBytes(ctx, 1); v != 256<<20 {
		t.Fatalf("RAMCacheBytes = %d", v)
	}
	if v, _ := st2.ReadaheadBlocks(ctx, 1); v != 8 {
		t.Fatalf("ReadaheadBlocks = %d", v)
	}
	if v, _ := st2.BotConcurrency(ctx, 1); v != 4 {
		t.Fatalf("BotConcurrency = %d", v)
	}
	if v, _ := st2.EdgeCacheSeconds(ctx, 0); v != 3600 {
		t.Fatalf("EdgeCacheSeconds = %d", v)
	}
	if v, _ := st2.MaxActiveStreams(ctx, 0); v != 500 {
		t.Fatalf("MaxActiveStreams = %d", v)
	}

	// Relays fleet CRUD + round-robin mode persistence.
	if mode, err := st2.RelayMode(ctx); err != nil || mode != RelayModeSingle {
		t.Fatalf("default RelayMode = %q, %v", mode, err)
	}
	if _, _, err := st2.AddRelay(ctx, "bad", "not-a-url", t0); err == nil {
		t.Fatal("expected error adding invalid relay URL")
	}
	r1, inserted, err := st2.AddRelay(ctx, "Tehran-1", "https://ir1.example.ir/", t0)
	if err != nil || !inserted || r1.BaseURL != "https://ir1.example.ir" || !r1.Enabled {
		t.Fatalf("AddRelay 1 = %+v, %v, %v", r1, inserted, err)
	}
	_, dupIns, err := st2.AddRelay(ctx, "Dup", "https://ir1.example.ir", t0)
	if err != nil || dupIns {
		t.Fatalf("duplicate AddRelay = %v, %v", dupIns, err)
	}
	r2, inserted2, err := st2.AddRelay(ctx, "", "https://ir2.example.ir/edge/", t0.Add(time.Second))
	if err != nil || !inserted2 || r2.Name != "ir2.example.ir" {
		t.Fatalf("AddRelay 2 = %+v, %v, %v", r2, inserted2, err)
	}
	if err := st2.SetRelayMode(ctx, RelayModeRoundRobin); err != nil {
		t.Fatal(err)
	}
	if ok, err := st2.SetRelayEnabled(ctx, r1.ID, false); err != nil || !ok {
		t.Fatalf("SetRelayEnabled = %v, %v", ok, err)
	}
	list, err := st2.ListRelays(ctx)
	if err != nil || len(list) != 2 || list[0].Enabled || !list[1].Enabled {
		t.Fatalf("ListRelays = %+v, %v", list, err)
	}
	if mode, err := st2.RelayMode(ctx); err != nil || mode != RelayModeRoundRobin {
		t.Fatalf("RelayMode = %q, %v", mode, err)
	}
	if ok, err := st2.RemoveRelay(ctx, r1.ID); err != nil || !ok {
		t.Fatalf("RemoveRelay = %v, %v", ok, err)
	}
}
