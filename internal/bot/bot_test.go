package bot

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"space-stream-bot/internal/blockstore"
	"space-stream-bot/internal/config"
	"space-stream-bot/internal/gateway"
	"space-stream-bot/internal/media"
	"space-stream-bot/internal/store"
	"space-stream-bot/internal/tgpool"
)

type recordedAPI struct {
	mu      sync.Mutex
	sent    []SendMessageRequest
	edited  []EditMessageRequest
	deleted []int
	answers []string
}

func (a *recordedAPI) GetMe(context.Context) (User, error) {
	return User{ID: 999, IsBot: true, Username: "space_test_bot"}, nil
}
func (a *recordedAPI) GetUpdates(context.Context, int64, int) ([]Update, error) { return nil, nil }
func (a *recordedAPI) SendMessage(_ context.Context, req SendMessageRequest) (Message, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.sent = append(a.sent, req)
	return Message{MessageID: len(a.sent), Chat: Chat{ID: req.ChatID, Type: "private"}, Text: req.Text}, nil
}
func (a *recordedAPI) EditMessageText(_ context.Context, req EditMessageRequest) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.edited = append(a.edited, req)
	return nil
}
func (a *recordedAPI) DeleteMessage(_ context.Context, _ int64, msgID int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.deleted = append(a.deleted, msgID)
	return nil
}
func (a *recordedAPI) AnswerCallbackQuery(_ context.Context, _, text string, _ bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.answers = append(a.answers, text)
	return nil
}
func (a *recordedAPI) SetMyCommands(context.Context, []BotCommand) error { return nil }

func (a *recordedAPI) lastSent() SendMessageRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.sent[len(a.sent)-1]
}
func (a *recordedAPI) lastEdited() EditMessageRequest {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.edited[len(a.edited)-1]
}
func (a *recordedAPI) counts() (sent, edited, answers int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.sent), len(a.edited), len(a.answers)
}

type fakeInspector struct {
	mu           sync.Mutex
	inspectCalls int
	conc         int
	statuses     []tgpool.BotStatus
	stats        []tgpool.BotStats
	addBotFn     func(ctx context.Context, token string, dynamic bool) (tgpool.BotStatus, error)
	removeBotFn  func(botID int64) error
	checkChanFn  func(ctx context.Context, channelID int64) ([]tgpool.BotChannelCheck, error)
	verifyFn     func(channelID int64, msgID int) (tgpool.ChannelVerifyResult, error)
	inspectFn    func(channelID int64, msgID int) (media.Message, error)
}

func (f *fakeInspector) VerifyChannelAndMessage(_ context.Context, ch int64, msg int) (tgpool.ChannelVerifyResult, error) {
	f.mu.Lock()
	f.inspectCalls++
	fn := f.verifyFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ch, msg)
	}
	return tgpool.ChannelVerifyResult{
		ChannelID:      ch,
		ChannelTitle:   "Space Private Archive",
		Message:        media.Message{ID: msg, ChannelID: ch, Exists: true},
		ReadyBots:      2,
		AccessibleBots: 2,
	}, nil
}

func (f *fakeInspector) InspectMessage(_ context.Context, ch int64, msg int) (media.Message, error) {
	f.mu.Lock()
	f.inspectCalls++
	fn := f.inspectFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ch, msg)
	}
	return media.Message{ID: msg, ChannelID: ch, Exists: false}, nil
}

func (f *fakeInspector) ReadyCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.statuses) > 0 {
		n := 0
		for _, s := range f.statuses {
			if s.Ready {
				n++
			}
		}
		return n
	}
	return 2
}
func (f *fakeInspector) Statuses() []tgpool.BotStatus {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.statuses) > 0 {
		out := make([]tgpool.BotStatus, len(f.statuses))
		copy(out, f.statuses)
		return out
	}
	return []tgpool.BotStatus{{ID: 1, Username: "stream1_bot", Ready: true}, {ID: 2, Username: "stream2_bot", Ready: true}}
}
func (f *fakeInspector) Stats() []tgpool.BotStats {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.stats) > 0 {
		out := make([]tgpool.BotStats, len(f.stats))
		copy(out, f.stats)
		return out
	}
	return []tgpool.BotStats{
		{ID: 1, Reads: 12, ReadBytes: 12 << 20, Floods: 0},
		{ID: 2, Reads: 8, ReadBytes: 8 << 20, Floods: 1},
	}
}
func (f *fakeInspector) AddBot(ctx context.Context, token string, dynamic bool) (tgpool.BotStatus, error) {
	f.mu.Lock()
	fn := f.addBotFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, token, dynamic)
	}
	id, err := config.BotID(token)
	if err != nil {
		return tgpool.BotStatus{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, s := range f.statuses {
		if s.ID == id {
			return tgpool.BotStatus{}, tgpool.ErrBotAlreadyExists
		}
	}
	st := tgpool.BotStatus{ID: id, Username: "added_bot", Ready: true, Dynamic: dynamic}
	f.statuses = append(f.statuses, st)
	return st, nil
}
func (f *fakeInspector) RemoveBot(botID int64) error {
	f.mu.Lock()
	fn := f.removeBotFn
	f.mu.Unlock()
	if fn != nil {
		return fn(botID)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, s := range f.statuses {
		if s.ID == botID {
			if !s.Dynamic {
				return tgpool.ErrBotProtected
			}
			f.statuses = append(f.statuses[:i], f.statuses[i+1:]...)
			return nil
		}
	}
	return tgpool.ErrBotNotFound
}
func (f *fakeInspector) CheckChannelAccess(ctx context.Context, channelID int64) ([]tgpool.BotChannelCheck, error) {
	f.mu.Lock()
	fn := f.checkChanFn
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, channelID)
	}
	var out []tgpool.BotChannelCheck
	for _, s := range f.Statuses() {
		out = append(out, tgpool.BotChannelCheck{ID: s.ID, Username: s.Username, Ready: s.Ready, Dynamic: s.Dynamic, Accessible: s.Ready})
	}
	return out, nil
}
func (f *fakeInspector) Concurrency() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.conc <= 0 {
		return 2
	}
	return f.conc
}
func (f *fakeInspector) SetConcurrency(n int) error {
	if n < 1 || n > 16 {
		return errors.New("invalid concurrency")
	}
	f.mu.Lock()
	f.conc = n
	f.mu.Unlock()
	return nil
}

type fakeCache struct {
	used      int64
	maxBytes  int64
	ramUsed   int64
	ramMax    int64
	count     int
	ramBlocks int
	hits      int64
	ramHits   int64
	diskHits  int64
	misses    int64
	evictions int64
	availDisk int64
	totalDisk int64
	cleared   bool
}

func (c *fakeCache) Used() int64     { return c.used }
func (c *fakeCache) MaxBytes() int64 { return c.maxBytes }
func (c *fakeCache) Count() int      { return c.count }
func (c *fakeCache) Stats() blockstore.Stats {
	return blockstore.Stats{
		DiskUsed:   c.used,
		DiskMax:    c.maxBytes,
		DiskBlocks: c.count,
		RAMUsed:    c.ramUsed,
		RAMMax:     c.ramMax,
		RAMBlocks:  c.ramBlocks,
		Hits:       c.hits,
		RAMHits:    c.ramHits,
		DiskHits:   c.diskHits,
		Misses:     c.misses,
		Evictions:  c.evictions,
	}
}
func (c *fakeCache) SetMaxBytes(n int64) error    { c.maxBytes = n; return nil }
func (c *fakeCache) SetRAMMaxBytes(n int64) error { c.ramMax = n; return nil }
func (c *fakeCache) DiskSpace() (int64, int64, error) {
	if c.totalDisk <= 0 {
		return 20 << 30, 50 << 30, nil
	}
	return c.availDisk, c.totalDisk, nil
}
func (c *fakeCache) Clear() error {
	c.used = 0
	c.ramUsed = 0
	c.count = 0
	c.ramBlocks = 0
	c.cleared = true
	return nil
}

type fakeGateway struct {
	metrics   gateway.MetricsSnapshot
	readahead int
	edgeSec   int
	limit     int
}

func (g *fakeGateway) Metrics() gateway.MetricsSnapshot { return g.metrics }
func (g *fakeGateway) Readahead() int                   { return g.readahead }
func (g *fakeGateway) SetReadahead(n int)               { g.readahead = n }
func (g *fakeGateway) EdgeCacheSeconds() int            { return g.edgeSec }
func (g *fakeGateway) SetEdgeCacheSeconds(sec int)      { g.edgeSec = sec }
func (g *fakeGateway) MaxActiveStreams() int            { return g.limit }
func (g *fakeGateway) SetMaxActiveStreams(n int)        { g.limit = n }

func TestParseCustomDuration(t *testing.T) {
	valid := []struct {
		in   string
		want time.Duration
	}{
		{"30s", 30 * time.Second},
		{"15m", 15 * time.Minute},
		{"3h", 3 * time.Hour},
		{"1h30m", 90 * time.Minute},
		{"2d", 48 * time.Hour},
		{"1d 12h", 36 * time.Hour},
		{"۴۵ دقیقه", 45 * time.Minute},
		{"۱ ساعت و ۳۰ دقیقه", 90 * time.Minute},
		{"۲ روز", 48 * time.Hour},
		{"۱۰ ثانیه", 10 * time.Second},
	}
	for _, tc := range valid {
		got, err := ParseCustomDuration(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ParseCustomDuration(%q) = %v, %v; want %v", tc.in, got, err, tc.want)
		}
	}

	invalid := []struct {
		in      string
		wantErr error
	}{
		{"", ErrDurationEmpty},
		{"30", ErrDurationInvalid},
		{"-5m", ErrDurationInvalid},
		{"0m", ErrDurationInvalid},
		{"2s", ErrDurationTooShort},
		{"400d", ErrDurationTooLong},
		{"abc", ErrDurationInvalid},
		{"10x", ErrDurationInvalid},
		{"1h garbage", ErrDurationInvalid},
	}
	for _, tc := range invalid {
		got, err := ParseCustomDuration(tc.in)
		if !errors.Is(err, tc.wantErr) {
			t.Errorf("ParseCustomDuration(%q) = %v, %v; want %v", tc.in, got, err, tc.wantErr)
		}
	}
}

func TestAccessControlPrivateChatAndNumericIDsOnly(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "space-stream.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	api := &recordedAPI{}
	insp := &fakeInspector{}
	mgr := NewManager(api, st, insp, Options{
		AllowedUserIDs:  []int64{1001},
		PublicBaseURL:   "https://stream.example.com",
		DefaultLanguage: "en",
		Log:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	ctx := context.Background()

	// 1. Allowed user in a group/supergroup/channel must be completely ignored.
	for _, chatType := range []string{"group", "supergroup", "channel"} {
		mgr.HandleUpdate(ctx, Update{
			Message: &Message{
				MessageID: 1,
				From:      &User{ID: 1001},
				Chat:      Chat{ID: -100999, Type: chatType},
				Text:      "/start",
			},
		})
		mgr.HandleUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      "cb-group",
				From:    User{ID: 1001},
				Message: &Message{MessageID: 1, Chat: Chat{ID: -100999, Type: chatType}},
				Data:    "menu:home",
			},
		})
	}
	if s, e, ans := api.counts(); s != 0 || e != 0 || ans != 0 || insp.inspectCalls != 0 {
		t.Fatalf("non-private chat was processed: sent=%d edited=%d answers=%d inspect=%d", s, e, ans, insp.inspectCalls)
	}

	// 2. Unauthorized user in private chat gets access denied and zero state/MTProto access.
	mgr.HandleUpdate(ctx, Update{
		Message: &Message{
			MessageID: 2,
			From:      &User{ID: 9999},
			Chat:      Chat{ID: 9999, Type: "private"},
			Text:      "/channel https://t.me/c/555/10",
		},
	})
	if !strings.Contains(api.lastSent().Text, "restricted to authorized admins") || insp.inspectCalls != 0 {
		t.Fatalf("unauthorized message leaked or inspected: %+v", api.lastSent())
	}
	mgr.HandleUpdate(ctx, Update{
		CallbackQuery: &CallbackQuery{
			ID:      "cb-unauth",
			From:    User{ID: 9999},
			Message: &Message{MessageID: 2, Chat: Chat{ID: 9999, Type: "private"}},
			Data:    "lang:fa",
		},
	})
	if lang, _ := st.Language(ctx, "en"); lang != "en" {
		t.Fatalf("unauthorized callback mutated language to %q", lang)
	}

	// 3. Bot sender with allowed ID is rejected.
	mgr.HandleUpdate(ctx, Update{
		Message: &Message{
			MessageID: 3,
			From:      &User{ID: 1001, IsBot: true},
			Chat:      Chat{ID: 1001, Type: "private"},
			Text:      "/start",
		},
	})
	if !strings.Contains(api.lastSent().Text, "restricted to authorized admins") {
		t.Fatal("bot account was not rejected")
	}
}

func TestFullBotFlowChannelVerifyFourExpiriesRevokeAndRestart(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "space-stream.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	api := &recordedAPI{}
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

	insp := &fakeInspector{
		inspectFn: func(ch int64, msgID int) (media.Message, error) {
			switch msgID {
			case 10: // MKV uploaded as Document
				return media.Message{
					ID: 10, ChannelID: ch, Exists: true, HasMedia: true, IsVideo: true,
					File: &media.File{
						ChannelID: ch, MessageID: 10, DocID: 10010, Size: 50 << 20,
						MIME: "video/x-matroska", FileName: "Movie.1080p.mkv", Ext: ".mkv",
						Date: t0.Add(-24 * time.Hour),
					},
				}, nil
			case 11: // MP4 uploaded as Document by a bot
				return media.Message{
					ID: 11, ChannelID: ch, Exists: true, HasMedia: true, IsVideo: true,
					File: &media.File{
						ChannelID: ch, MessageID: 11, DocID: 10011, Size: 20 << 20,
						MIME: "video/mp4", FileName: "Clip.mp4", Ext: ".mp4",
						Date: t0,
					},
				}, nil
			case 12: // Non-video file (PDF/text)
				return media.Message{ID: 12, ChannelID: ch, Exists: true, HasMedia: true, IsVideo: false}, nil
			case 13: // Deleted message
				return media.Message{ID: 13, ChannelID: ch, Exists: false}, nil
			default:
				return media.Message{}, errors.New("telegram network error")
			}
		},
	}

	mgr := NewManager(api, st, insp, Options{
		AllowedUserIDs:  []int64{42},
		PublicBaseURL:   "https://stream.example.com/space",
		DefaultLanguage: "fa",
		Now:             func() time.Time { return t0 },
		Log:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	ctx := context.Background()
	privMsg := func(text string) {
		mgr.HandleUpdate(ctx, Update{
			Message: &Message{MessageID: 1, From: &User{ID: 42}, Chat: Chat{ID: 42, Type: "private"}, Text: text},
		})
	}
	privCB := func(data string) {
		mgr.HandleUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      "cb-" + data,
				From:    User{ID: 42},
				Message: &Message{MessageID: 100, Chat: Chat{ID: 42, Type: "private"}},
				Data:    data,
			},
		})
	}

	// Switch language to English and verify persistence.
	privCB("lang:en")
	if !strings.Contains(api.lastEdited().Text, "English") {
		t.Fatalf("unexpected lang confirmation: %s", api.lastEdited().Text)
	}

	// Channel verification failure must NOT save channel.
	insp.verifyFn = func(int64, int) (tgpool.ChannelVerifyResult, error) {
		return tgpool.ChannelVerifyResult{}, tgpool.ErrChannelAccess
	}
	privMsg("/channel https://t.me/c/777888/5")
	if _, ok, _ := st.Channel(ctx); ok {
		t.Fatal("inaccessible channel was saved")
	}

	// Channel verification success saves normalized channel.
	insp.verifyFn = nil
	privMsg("/channel https://t.me/c/777888/10")
	ch, ok, _ := st.Channel(ctx)
	if !ok || ch.ID != 777888 || ch.Title != "Space Private Archive" {
		t.Fatalf("saved channel = %+v, ok=%v", ch, ok)
	}

	// Clear error cases before link issuance:
	privMsg("https://t.me/c/999999/10")
	if !strings.Contains(api.lastSent().Text, "outside the configured private channel") {
		t.Fatalf("expected outside-channel error, got: %s", api.lastSent().Text)
	}
	privMsg("13")
	if !strings.Contains(api.lastSent().Text, "not found or has been deleted") {
		t.Fatalf("expected deleted error, got: %s", api.lastSent().Text)
	}
	privMsg("12")
	if !strings.Contains(api.lastSent().Text, "does not contain a video") {
		t.Fatalf("expected non-video error, got: %s", api.lastSent().Text)
	}
	privMsg("999")
	if !strings.Contains(api.lastSent().Text, "Telegram request failed") {
		t.Fatalf("expected telegram error, got: %s", api.lastSent().Text)
	}

	extractNonce := func(kb *InlineKeyboardMarkup) string {
		if kb == nil || len(kb.InlineKeyboard) == 0 {
			t.Fatal("missing expiry keyboard")
		}
		parts := strings.Split(kb.InlineKeyboard[0][0].CallbackData, ":")
		if len(parts) != 3 || parts[0] != "exp" {
			t.Fatalf("unexpected callback data: %q", kb.InlineKeyboard[0][0].CallbackData)
		}
		return parts[1]
	}

	// Issue 1h link via full t.me/c link (MKV Document).
	privMsg("https://t.me/c/777888/10")
	nonce1 := extractNonce(api.lastSent().ReplyMarkup)
	privCB("exp:" + nonce1 + ":1h")
	issued1 := api.lastEdited().Text
	if !strings.Contains(issued1, "https://stream.example.com/space/stream/") ||
		!strings.Contains(issued1, ".mkv") ||
		!strings.Contains(issued1, "Anyone with this link can stream this file") {
		t.Fatalf("unexpected 1h link message: %s", issued1)
	}

	// Issue 2h link via message ID only.
	privMsg("10")
	nonce2 := extractNonce(api.lastSent().ReplyMarkup)
	privCB("exp:" + nonce2 + ":2h")

	// Issue Custom duration link (MP4 Document) — test invalid then valid input.
	privMsg("11")
	nonce3 := extractNonce(api.lastSent().ReplyMarkup)
	privCB("exp:" + nonce3 + ":custom")
	privMsg("45")
	if !strings.Contains(api.lastSent().Text, "Invalid duration") {
		t.Fatalf("expected invalid custom duration warning, got: %s", api.lastSent().Text)
	}
	privMsg("45m")
	if !strings.Contains(api.lastSent().Text, ".mp4") {
		t.Fatalf("expected issued mp4 link, got: %s", api.lastSent().Text)
	}

	// Issue No Expiry link and verify SQL NULL.
	privMsg("11")
	nonce4 := extractNonce(api.lastSent().ReplyMarkup)
	privCB("exp:" + nonce4 + ":never")
	if !strings.Contains(api.lastEdited().Text, "No expiry") {
		t.Fatalf("expected No expiry text, got: %s", api.lastEdited().Text)
	}

	active, total, err := st.ListActiveLinks(ctx, t0, 10, 0)
	if err != nil || total != 4 {
		t.Fatalf("active links = %d, err=%v; want 4", total, err)
	}
	var neverID string
	for _, l := range active {
		if l.ExpiryType == store.ExpiryNever {
			neverID = l.ID
		}
	}
	if isNull, err := st.RawExpiresAtIsNull(ctx, neverID); err != nil || !isNull {
		t.Fatalf("never link expires_at IS NULL = %v, %v", isNull, err)
	}

	privMsg("/links")
	if !strings.Contains(api.lastSent().Text, "4 total") {
		t.Fatalf("expected 4 active links in /links output: %s", api.lastSent().Text)
	}
	revokeTarget := active[0].ID
	privCB("rev:" + revokeTarget + ":p0")
	if _, totalAfter, _ := st.ListActiveLinks(ctx, t0, 10, 0); totalAfter != 3 {
		t.Fatalf("after revoking 1 link, active count = %d, want 3", totalAfter)
	}

	// Simulate restart: close and reopen SQLite, create fresh Manager -> language + channel + link states preserved!
	_ = st.Close()
	st2, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	mgr2 := NewManager(api, st2, insp, Options{
		AllowedUserIDs:  []int64{42},
		PublicBaseURL:   "https://stream.example.com/space",
		DefaultLanguage: "fa",
		Now:             func() time.Time { return t0 },
		Log:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if gotLang := mgr2.currentLang(ctx); gotLang != "en" {
		t.Fatalf("language lost across restart: got %q, want en", gotLang)
	}
	if gotCh, ok := mgr2.currentChannel(ctx); !ok || gotCh.ID != 777888 {
		t.Fatalf("channel lost across restart: %+v, ok=%v", gotCh, ok)
	}
	if _, err := st2.ResolveActiveLink(ctx, revokeTarget, t0); !errors.Is(err, store.ErrLinkRevoked) {
		t.Fatalf("revoked link state lost across restart: %v", err)
	}
}

func TestSettingsRelayDomainAdminsStatusCacheClearRevokeAllAndForwards(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "space-stream.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	now := t0
	ctx := context.Background()

	if err := st.SetChannel(ctx, store.ChannelConfig{ID: 777888, Title: "Space Vault"}); err != nil {
		t.Fatal(err)
	}

	api := &recordedAPI{}
	cache := &fakeCache{used: 12 << 20, maxBytes: 512 << 20, count: 12}
	insp := &fakeInspector{
		inspectFn: func(ch int64, msgID int) (media.Message, error) {
			return media.Message{
				ID: msgID, ChannelID: ch, Exists: true, HasMedia: true, IsVideo: true,
				File: &media.File{
					ChannelID: ch, MessageID: msgID, DocID: int64(500 + msgID), Size: 10 << 20,
					MIME: "video/x-matroska", FileName: "Forwarded.mkv", Ext: ".mkv", Date: t0,
				},
			}, nil
		},
	}

	mgr := NewManager(api, st, insp, Options{
		AllowedUserIDs:  []int64{42},
		PublicBaseURL:   "https://origin.example.com/space",
		DefaultLanguage: "en",
		Cache:           cache,
		Now:             func() time.Time { return now },
		Log:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	privMsg := func(uid int64, text string) {
		mgr.HandleUpdate(ctx, Update{
			Message: &Message{MessageID: 1, From: &User{ID: uid}, Chat: Chat{ID: uid, Type: "private"}, Text: text},
		})
	}
	privCB := func(uid int64, data string) {
		mgr.HandleUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      "cb-" + data,
				From:    User{ID: uid},
				Message: &Message{MessageID: 200, Chat: Chat{ID: uid, Type: "private"}},
				Data:    data,
			},
		})
	}

	// 1. Settings screen & relay domain override + reset.
	privMsg(42, "/settings")
	if !strings.Contains(api.lastSent().Text, "https://origin.example.com/space") {
		t.Fatalf("settings did not show origin base URL: %s", api.lastSent().Text)
	}
	privCB(42, "menu:domain")
	privCB(42, "domain:set")
	privMsg(42, "not-a-url")
	if !strings.Contains(api.lastSent().Text, "Invalid URL") {
		t.Fatalf("expected invalid URL warning: %s", api.lastSent().Text)
	}
	privMsg(42, "https://iran-relay.example.ir/")
	if !strings.Contains(api.lastSent().Text, "https://iran-relay.example.ir") {
		t.Fatalf("expected updated domain confirmation: %s", api.lastSent().Text)
	}

	// Forwarded video post from allowed channel uses the new Iran relay domain!
	mgr.HandleUpdate(ctx, Update{
		Message: &Message{
			MessageID: 5,
			From:      &User{ID: 42},
			Chat:      Chat{ID: 42, Type: "private"},
			ForwardOrigin: &MessageOrigin{
				Type:      "channel",
				Chat:      &Chat{ID: -100777888, Type: "channel"},
				MessageID: 55,
			},
		},
	})
	kb := api.lastSent().ReplyMarkup
	if kb == nil || len(kb.InlineKeyboard) == 0 {
		t.Fatal("expected expiry keyboard on forwarded channel video")
	}
	nonce := strings.Split(kb.InlineKeyboard[0][0].CallbackData, ":")[1]
	privCB(42, "exp:"+nonce+":never")
	if !strings.Contains(api.lastEdited().Text, "https://iran-relay.example.ir/stream/") {
		t.Fatalf("issued link did not use relay URL: %s", api.lastEdited().Text)
	}

	// Forwarded post from unauthorized outside channel must be rejected!
	mgr.HandleUpdate(ctx, Update{
		Message: &Message{
			MessageID:            6,
			From:                 &User{ID: 42},
			Chat:                 Chat{ID: 42, Type: "private"},
			ForwardFromChat:      &Chat{ID: -100999999, Type: "channel"},
			ForwardFromMessageID: 12,
		},
	})
	if !strings.Contains(api.lastSent().Text, "outside the configured private channel") {
		t.Fatalf("expected outside-channel rejection for forwarded post, got: %s", api.lastSent().Text)
	}

	// Reset domain back to server default.
	privCB(42, "domain:reset")
	if mgr.currentBaseURL(ctx) != "https://origin.example.com/space" {
		t.Fatalf("domain reset failed: %s", mgr.currentBaseURL(ctx))
	}

	// 2. Dynamic admins add/authorize/protect primary/remove.
	privCB(42, "menu:admins")
	privCB(42, "admins:add")
	privMsg(42, "abc")
	if !strings.Contains(api.lastSent().Text, "positive number") {
		t.Fatalf("expected numeric ID error: %s", api.lastSent().Text)
	}
	privMsg(42, "888001")
	if !strings.Contains(api.lastSent().Text, "888001") {
		t.Fatalf("expected admin added text: %s", api.lastSent().Text)
	}
	// Newly added admin 888001 immediately works!
	privMsg(888001, "/start")
	if strings.Contains(api.lastSent().Text, "restricted") {
		t.Fatalf("newly added admin was denied: %s", api.lastSent().Text)
	}
	// Primary admin 42 cannot be removed.
	privCB(42, "admins:del:42")
	if !mgr.isAllowedUser(ctx, &User{ID: 42}) {
		t.Fatal("primary admin 42 was removed")
	}
	// Remove extra admin 888001 -> immediately denied!
	privCB(42, "admins:del:888001")
	privMsg(888001, "/start")
	if !strings.Contains(api.lastSent().Text, "restricted") {
		t.Fatalf("removed admin still had access: %s", api.lastSent().Text)
	}

	// 3. Status screen + 2-step cache clear.
	now = t0.Add(2*time.Hour + 15*time.Minute)
	privMsg(42, "/status")
	statusTxt := api.lastSent().Text
	if !strings.Contains(statusTxt, "2h 15m") || !strings.Contains(statusTxt, "@stream1_bot") || !strings.Contains(statusTxt, "12.00 MiB / 512.00 MiB") {
		t.Fatalf("unexpected /status text:\n%s", statusTxt)
	}
	privCB(42, "cache:askclear")
	if !strings.Contains(api.lastEdited().Text, "Clear all cached video blocks") {
		t.Fatalf("expected cache clear confirm: %s", api.lastEdited().Text)
	}
	privCB(42, "cache:clear")
	if !cache.cleared || cache.Count() != 0 {
		t.Fatal("cache was not cleared")
	}

	// 4. 2-step Revoke All active links.
	privCB(42, "revall:ask")
	if !strings.Contains(api.lastEdited().Text, "Revoke all") {
		t.Fatalf("expected revoke-all confirmation: %s", api.lastEdited().Text)
	}
	privCB(42, "revall:confirm")
	if !strings.Contains(api.lastEdited().Text, "Revoked 1 active links") {
		t.Fatalf("unexpected revoke-all result: %s", api.lastEdited().Text)
	}
	if _, total, _ := st.ListActiveLinks(ctx, now, 10, 0); total != 0 {
		t.Fatalf("expected 0 active links after revall, got %d", total)
	}

	_ = st.Close()
}

func TestBotAPIClientRedactsTokenAndHandlesConflictAndRateLimit(t *testing.T) {
	const secretToken = "123456:VERY_SECRET_BOT_TOKEN_XYZ"

	var mode string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode {
		case "conflict":
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error_code": 409, "description": "Conflict"})
		case "429":
			w.WriteHeader(http.StatusTooManyRequests)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok": false, "error_code": 429, "description": "Too Many Requests",
				"parameters": map[string]any{"retry_after": 7},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{
				"ok":     true,
				"result": map[string]any{"id": 123456, "is_bot": true, "username": "testbot"},
			})
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, secretToken, srv.Client())
	me, err := c.GetMe(context.Background())
	if err != nil || me.Username != "testbot" {
		t.Fatalf("GetMe = %+v, %v", me, err)
	}

	mode = "conflict"
	if _, err := c.GetUpdates(context.Background(), 0, 1); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected ErrConflict, got %v", err)
	}

	mode = "429"
	_, err = c.GetUpdates(context.Background(), 0, 1)
	var ra *RetryAfterError
	if !errors.As(err, &ra) || ra.After != 7*time.Second {
		t.Fatalf("expected RetryAfterError(7s), got %v", err)
	}

	// Closed server error must NOT leak the bot token from the request URL!
	srv.Close()
	_, err = c.GetMe(context.Background())
	if err == nil {
		t.Fatal("expected network error")
	}
	if strings.Contains(err.Error(), secretToken) {
		t.Fatalf("HTTP client error leaked secret bot token: %v", err)
	}
}

func TestBotsCacheResizeEdgeLimitAndLiveStatusPanel(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "space-stream.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.SetEncryptionKey(store.DeriveSecretKey("api-hash", "mgr-tok"))

	ctx := context.Background()
	t0 := time.Date(2026, 12, 6, 13, 0, 0, 0, time.UTC)
	if err := st.SetChannel(ctx, store.ChannelConfig{ID: 777888, Title: "VIP Movies"}); err != nil {
		t.Fatal(err)
	}

	api := &recordedAPI{}
	cache := &fakeCache{
		used:      256 << 20,
		maxBytes:  2 << 30,
		ramUsed:   32 << 20,
		ramMax:    128 << 20,
		count:     256,
		ramBlocks: 32,
		hits:      90,
		ramHits:   60,
		diskHits:  30,
		misses:    10,
		evictions: 4,
		availDisk: 10 << 30,
		totalDisk: 50 << 30,
	}
	gw := &fakeGateway{
		metrics: gateway.MetricsSnapshot{
			ActiveStreams: 42,
			PeakStreams:   75,
			BytesServed:   4 << 30,
			BytesPerSec:   12_500_000, // 100.0 Mbps
		},
		readahead: 4,
	}
	insp := &fakeInspector{
		statuses: []tgpool.BotStatus{{ID: 1, Username: "primary_bot", Ready: true, Dynamic: false}},
		stats:    []tgpool.BotStats{{ID: 1, Reads: 20, ReadBytes: 20 << 20, Running: 1}},
	}
	insp.checkChanFn = func(_ context.Context, _ int64) ([]tgpool.BotChannelCheck, error) {
		statuses := insp.Statuses()
		out := make([]tgpool.BotChannelCheck, 0, len(statuses))
		for _, s := range statuses {
			out = append(out, tgpool.BotChannelCheck{
				ID:         s.ID,
				Username:   s.Username,
				Ready:      s.Ready,
				Dynamic:    s.Dynamic,
				Accessible: s.ID == 1, // newly added bot not admin yet
			})
		}
		return out, nil
	}

	mgr := NewManager(api, st, insp, Options{
		AllowedUserIDs:  []int64{42},
		PublicBaseURL:   "https://stream.example.com",
		DefaultLanguage: "en",
		Cache:           cache,
		Gateway:         gw,
		Now:             func() time.Time { return t0 },
		Log:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	privMsg := func(msgID int, text string) {
		mgr.HandleUpdate(ctx, Update{
			Message: &Message{MessageID: msgID, From: &User{ID: 42}, Chat: Chat{ID: 42, Type: "private"}, Text: text},
		})
	}
	privCB := func(data string) {
		mgr.HandleUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      "cb-" + data,
				From:    User{ID: 42},
				Message: &Message{MessageID: 300, Chat: Chat{ID: 42, Type: "private"}},
				Data:    data,
			},
		})
	}

	// 1. /bots panel: hot-add two stream bots -> token message deleted, secrets never echoed, channel admin tip shown.
	privMsg(10, "/bots")
	if !strings.Contains(api.lastSent().Text, "@primary_bot") {
		t.Fatalf("unexpected /bots output: %s", api.lastSent().Text)
	}
	privCB("bots:add")
	const secTok1 = "222:SUPER_SECRET_BOT_1"
	const secTok2 = "333:SUPER_SECRET_BOT_2"
	privMsg(555, secTok1+"\n"+secTok2)

	if len(api.deleted) == 0 || api.deleted[0] != 555 {
		t.Fatalf("expected token message 555 to be deleted immediately, deleted=%v", api.deleted)
	}
	for _, s := range api.sent {
		if strings.Contains(s.Text, "SUPER_SECRET_BOT") {
			t.Fatalf("bot reply leaked token secret: %s", s.Text)
		}
	}
	if !strings.Contains(api.lastSent().Text, "Admin") {
		t.Fatalf("expected channel admin reminder on new bot: %s", api.lastSent().Text)
	}
	storedBots, err := st.ListStreamBots(ctx)
	if err != nil || len(storedBots) != 2 {
		t.Fatalf("storedBots = %+v, err=%v", storedBots, err)
	}

	// Changing bot concurrency & removing dynamic bot works while config bot is protected.
	privCB("bots:setconc:6")
	if insp.Concurrency() != 6 {
		t.Fatalf("Concurrency = %d, want 6", insp.Concurrency())
	}
	if gotConc, _ := st.BotConcurrency(ctx, 2); gotConc != 6 {
		t.Fatalf("persisted concurrency = %d, want 6", gotConc)
	}
	privCB("bots:del:1") // primary bot protected
	if len(insp.Statuses()) != 3 {
		t.Fatalf("primary bot should stay protected: len=%d", len(insp.Statuses()))
	}
	privCB("bots:del:222")
	if len(insp.Statuses()) != 2 {
		t.Fatalf("dynamic bot 222 was not removed: len=%d", len(insp.Statuses()))
	}
	remainingBots, _ := st.ListStreamBots(ctx)
	if len(remainingBots) != 1 || remainingBots[0].BotID != 333 {
		t.Fatalf("unexpected remaining DB bots: %+v", remainingBots)
	}

	// 2. /cache panel: resize disk cache (reject oversized > free space, accept 5GB), RAM cache, readahead.
	privMsg(11, "/cache")
	if !strings.Contains(api.lastSent().Text, "90%") {
		t.Fatalf("expected hit ratio in /cache screen: %s", api.lastSent().Text)
	}
	privCB("cache:diskcustom")
	privMsg(12, "50GB") // exceeds avail 10GB -> rejected cleanly!
	if !strings.Contains(api.lastSent().Text, "Not enough free disk space") {
		t.Fatalf("expected free space safety error, got: %s", api.lastSent().Text)
	}
	privMsg(13, "5GB")
	if cache.MaxBytes() != 5<<30 {
		t.Fatalf("disk cache not resized to 5GB: %d", cache.MaxBytes())
	}
	if persisted, _ := st.CacheMaxBytes(ctx, 0); persisted != 5<<30 {
		t.Fatalf("disk cache cap not persisted: %d", persisted)
	}

	privCB("cache:setram:512")
	if cache.Stats().RAMMax != 512<<20 || gw.Readahead() != 4 {
		t.Fatalf("RAM cache set failed: %+v", cache.Stats())
	}
	privCB("cache:setra:8")
	if gw.Readahead() != 8 {
		t.Fatalf("readahead not updated to 8: %d", gw.Readahead())
	}

	// 3. Settings Edge cache + Viewer limit + /start + /status live telemetry.
	privCB("edge:set:3600")
	if gw.EdgeCacheSeconds() != 3600 {
		t.Fatalf("edge cache not updated: %d", gw.EdgeCacheSeconds())
	}
	privCB("limit:custom")
	privMsg(14, "250")
	if gw.MaxActiveStreams() != 250 {
		t.Fatalf("stream limit not updated: %d", gw.MaxActiveStreams())
	}

	privMsg(15, "/start")
	if !strings.Contains(api.lastSent().Text, "42 (100.0 Mbps)") {
		t.Fatalf("/start missing live viewer metrics: %s", api.lastSent().Text)
	}
	privMsg(16, "/status")
	statusTxt := api.lastSent().Text
	if !strings.Contains(statusTxt, "42 active (peak 75, cap 250)") || !strings.Contains(statusTxt, "100.0 Mbps") {
		t.Fatalf("/status missing live gateway metrics:\n%s", statusTxt)
	}
}

func TestRelaysFleetHealthCheckRoundRobinAndAllPanelsBilingual(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "space-stream.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.SetEncryptionKey(store.DeriveSecretKey("hash", "mgr"))

	ctx := context.Background()
	t0 := time.Date(2026, 12, 6, 13, 30, 0, 0, time.UTC)
	if err := st.SetChannel(ctx, store.ChannelConfig{ID: 777888, Title: "VIP Archive"}); err != nil {
		t.Fatal(err)
	}

	// Real local HTTP origin + 2 healthy relays + 1 failing relay.
	healthyHandler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.NotFound(w, r)
	})
	originSrv := httptest.NewServer(healthyHandler)
	defer originSrv.Close()
	relay1Srv := httptest.NewServer(healthyHandler)
	defer relay1Srv.Close()
	relay2Srv := httptest.NewServer(healthyHandler)
	defer relay2Srv.Close()
	deadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer deadSrv.Close()

	api := &recordedAPI{}
	cache := &fakeCache{used: 128 << 20, maxBytes: 2 << 30, ramUsed: 16 << 20, ramMax: 128 << 20, count: 128, ramBlocks: 16}
	gw := &fakeGateway{metrics: gateway.MetricsSnapshot{ActiveStreams: 10, PeakStreams: 20}, readahead: 4}
	insp := &fakeInspector{
		inspectFn: func(ch int64, msgID int) (media.Message, error) {
			return media.Message{
				ID: msgID, ChannelID: ch, Exists: true, HasMedia: true, IsVideo: true,
				File: &media.File{
					ChannelID: ch, MessageID: msgID, DocID: int64(800 + msgID), Size: 20 << 20,
					MIME: "video/mp4", FileName: "Episode.mp4", Ext: ".mp4", Date: t0,
				},
			}, nil
		},
	}

	mgr := NewManager(api, st, insp, Options{
		AllowedUserIDs:  []int64{42},
		PublicBaseURL:   originSrv.URL,
		DefaultLanguage: "fa",
		Cache:           cache,
		Gateway:         gw,
		Now:             func() time.Time { return t0 },
		Log:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	privMsg := func(id int, text string) {
		mgr.HandleUpdate(ctx, Update{
			Message: &Message{MessageID: id, From: &User{ID: 42}, Chat: Chat{ID: 42, Type: "private"}, Text: text},
		})
	}
	privCB := func(data string) {
		mgr.HandleUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{
				ID:      "cb-" + data,
				From:    User{ID: 42},
				Message: &Message{MessageID: 400, Chat: Chat{ID: 42, Type: "private"}},
				Data:    data,
			},
		})
	}

	// 1. Bilingual sweep across every menu in Persian (fa) first.
	for _, cmd := range []string{"/start", "/bots", "/cache", "/relays", "/settings", "/status", "/help"} {
		privMsg(1, cmd)
	}
	if !strings.Contains(api.lastSent().Text, "/relays") && !strings.Contains(api.lastSent().Text, "راهنما") {
		t.Fatalf("unexpected fa /help: %s", api.lastSent().Text)
	}

	// Switch to English & sweep every panel.
	privCB("lang:en")
	for _, cmd := range []string{"/start", "/bots", "/cache", "/relays", "/settings", "/status", "/help"} {
		privMsg(2, cmd)
	}

	// 2. Add 2 healthy relays + 1 failing relay via /relays panel.
	privCB("relays:add")
	privMsg(10, "Tehran-1 "+relay1Srv.URL)
	if !strings.Contains(api.lastSent().Text, "online") {
		t.Fatalf("expected live probe online for relay1: %s", api.lastSent().Text)
	}
	privCB("relays:add")
	privMsg(11, relay2Srv.URL+" Shiraz-2")
	if !strings.Contains(api.lastSent().Text, "Shiraz-2") || !strings.Contains(api.lastSent().Text, "online") {
		t.Fatalf("expected named Shiraz-2 online: %s", api.lastSent().Text)
	}
	privCB("relays:add")
	privMsg(12, "DeadNode "+deadSrv.URL)
	if !strings.Contains(api.lastSent().Text, "offline") {
		t.Fatalf("expected offline probe for dead relay: %s", api.lastSent().Text)
	}

	// Health check all relays -> Origin + Tehran-1 + Shiraz-2 online, DeadNode offline.
	privCB("relays:check")
	checkTxt := api.lastEdited().Text
	if !strings.Contains(checkTxt, "Tehran-1") || !strings.Contains(checkTxt, "Shiraz-2") || !strings.Contains(checkTxt, "DeadNode") || !strings.Contains(checkTxt, "offline") {
		t.Fatalf("unexpected fleet health check output:\n%s", checkTxt)
	}

	// Disable DeadNode (ID 3) and switch distribution to Round-Robin.
	privCB("relays:toggle:3")
	privCB("relays:togglemode")

	issueNextURL := func(msgID int) string {
		privMsg(100+msgID, "50")
		kb := api.lastSent().ReplyMarkup
		nonce := strings.Split(kb.InlineKeyboard[0][0].CallbackData, ":")[1]
		privCB("exp:" + nonce + ":1h")
		return api.lastEdited().Text
	}
	u1 := issueNextURL(1)
	u2 := issueNextURL(2)
	u3 := issueNextURL(3)
	if !strings.Contains(u1, relay1Srv.URL+"/stream/") || !strings.Contains(u2, relay2Srv.URL+"/stream/") || !strings.Contains(u3, relay1Srv.URL+"/stream/") {
		t.Fatalf("round-robin distribution failed:\nu1=%s\nu2=%s\nu3=%s", u1, u2, u3)
	}

	// Select relay2 as active Single mode -> next link uses relay2Srv.URL.
	privCB("relays:use:2")
	u4 := issueNextURL(4)
	if !strings.Contains(u4, relay2Srv.URL+"/stream/") {
		t.Fatalf("single relay selection failed: %s", u4)
	}

	// Remove DeadNode (ID 3).
	privCB("relays:del:3")
	relaysLeft, _ := st.ListRelays(ctx)
	if len(relaysLeft) != 2 {
		t.Fatalf("expected 2 relays after deletion, got %d", len(relaysLeft))
	}
}

func TestStripHTMLCustomEmoji(t *testing.T) {
	in := `<tg-emoji emoji-id="5260293700088511294">⛔️</tg-emoji> <b>دسترسی</b> <i>فقط</i> <code>/start</code>`
	got := stripHTML(in)
	want := "⛔️ دسترسی فقط /start"
	if got != want {
		t.Fatalf("stripHTML(%q) = %q, want %q", in, got, want)
	}

	ctx := context.Background()
	st, err := store.Open(filepath.Join(t.TempDir(), "bot.db"))
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	defer st.Close()

	now := time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	if _, err := st.CreateLink(ctx, store.CreateLinkParams{
		File: media.File{
			ChannelID: 100,
			MessageID: 5,
			DocID:     999,
			Size:      1024,
			FileName:  "movie.mkv",
			MIME:      "video/x-matroska",
		},
		ExpiryType: store.ExpiryNever,
		CreatedBy:  1,
		Now:        now,
	}); err != nil {
		t.Fatalf("create link: %v", err)
	}

	api := &recordedAPI{}
	mgr := NewManager(api, st, &fakeInspector{}, Options{
		AllowedUserIDs:  []int64{1},
		PublicBaseURL:   "https://stream.example.com",
		DefaultLanguage: "fa",
		Now:             func() time.Time { return now },
	})

	mgr.answerCallback(ctx, "cb1", catalogTexts["fa"].unauthorized, true)
	if len(api.answers) != 1 || strings.Contains(api.answers[0], "<") || !strings.Contains(api.answers[0], "⛔️") {
		t.Fatalf("expected stripped fallback toast, got %+v", api.answers)
	}

	mgr.sendActiveLinks(ctx, 1, 0, "fa", 0)
	sent := api.lastSent()
	if sent.ReplyMarkup == nil || len(sent.ReplyMarkup.InlineKeyboard) == 0 {
		t.Fatalf("expected inline keyboard from sendActiveLinks")
	}
	firstBtn := sent.ReplyMarkup.InlineKeyboard[0][0]
	if firstBtn.IconCustomEmojiID != emojiTrash {
		t.Fatalf("expected IconCustomEmojiID=%q, got %q", emojiTrash, firstBtn.IconCustomEmojiID)
	}
}

func assertValidTelegramHTML(t *testing.T, label, s string) {
	t.Helper()
	var stack []string
	i := 0
	for i < len(s) {
		if s[i] != '<' {
			i++
			continue
		}
		end := strings.IndexByte(s[i:], '>')
		if end < 0 {
			t.Fatalf("%s: unclosed '<' in %q", label, s)
		}
		raw := s[i+1 : i+end]
		i += end + 1
		if strings.HasPrefix(raw, "/") {
			tag := strings.TrimSpace(raw[1:])
			if len(stack) == 0 || stack[len(stack)-1] != tag {
				t.Fatalf("%s: unexpected </%s> with stack=%v in:\n%s", label, tag, stack, s)
			}
			stack = stack[:len(stack)-1]
			continue
		}
		tag := raw
		if sp := strings.IndexByte(raw, ' '); sp >= 0 {
			tag = raw[:sp]
		}
		switch tag {
		case "b", "i", "code", "pre", "a", "tg-emoji":
		default:
			t.Fatalf("%s: unsupported Telegram HTML tag <%s> in:\n%s", label, tag, s)
		}
		for _, open := range stack {
			if open == tag {
				t.Fatalf("%s: nested <%s> inside stack=%v in:\n%s", label, tag, stack, s)
			}
		}
		stack = append(stack, tag)
	}
	if len(stack) != 0 {
		t.Fatalf("%s: unclosed tags %v in:\n%s", label, stack, s)
	}
}

func TestEnglishAndPersianAllPanelsHTMLAndRichFormatting(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "space-stream.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	st.SetEncryptionKey(store.DeriveSecretKey("api-hash", "mgr-tok"))

	ctx := context.Background()
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	if err := st.SetChannel(ctx, store.ChannelConfig{ID: 777888, Title: "VIP Movies"}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.CreateLink(ctx, store.CreateLinkParams{
		File:       media.File{ChannelID: 777888, MessageID: 55, DocID: 901, Size: 64 << 20, FileName: "Sample.mkv", MIME: "video/x-matroska"},
		ExpiryType: store.Expiry1H,
		CreatedBy:  42,
		Now:        now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.AddRelay(ctx, "Tehran-1", "https://ir1.example.ir", now); err != nil {
		t.Fatal(err)
	}
	ak, _, err := st.CreateAPIKey(ctx, store.CreateAPIKeyParams{Name: "AutoUploader", CreatedBy: 42, Now: now})
	if err != nil {
		t.Fatal(err)
	}

	api := &recordedAPI{}
	cache := &fakeCache{used: 128 << 20, maxBytes: 2 << 30, ramUsed: 16 << 20, ramMax: 128 << 20, count: 128, ramBlocks: 16, hits: 90, ramHits: 60, diskHits: 30, misses: 10, availDisk: 10 << 30, totalDisk: 50 << 30}
	gw := &fakeGateway{metrics: gateway.MetricsSnapshot{ActiveStreams: 4, PeakStreams: 9, BytesServed: 50 << 20, BytesPerSec: 2_500_000}, readahead: 4}
	insp := &fakeInspector{
		statuses: []tgpool.BotStatus{{ID: 1, Username: "stream1_bot", Ready: true}, {ID: 2, Username: "dyn_bot", Ready: false, Dynamic: true}},
		stats:    []tgpool.BotStats{{ID: 1, Reads: 5, ReadBytes: 5 << 20}},
	}
	mgr := NewManager(api, st, insp, Options{
		AllowedUserIDs:  []int64{42},
		PublicBaseURL:   "https://origin.example.com/space",
		DefaultLanguage: "en",
		Cache:           cache,
		Gateway:         gw,
		Now:             func() time.Time { return now },
		Log:             slog.New(slog.NewTextHandler(io.Discard, nil)),
	})

	privMsg := func(text string) {
		mgr.HandleUpdate(ctx, Update{
			Message: &Message{MessageID: 10, From: &User{ID: 42}, Chat: Chat{ID: 42, Type: "private"}, Text: text},
		})
	}
	privCB := func(data string) {
		mgr.HandleUpdate(ctx, Update{
			CallbackQuery: &CallbackQuery{ID: "cb-" + data, From: User{ID: 42}, Message: &Message{MessageID: 20, Chat: Chat{ID: 42, Type: "private"}}, Data: data},
		})
	}

	// Unauthorized message must also set ParseMode=HTML for custom emoji rendering.
	mgr.HandleUpdate(ctx, Update{
		Message: &Message{MessageID: 1, From: &User{ID: 99999}, Chat: Chat{ID: 99999, Type: "private"}, Text: "/start"},
	})
	unauth := api.lastSent()
	if unauth.ParseMode != "HTML" || !strings.Contains(unauth.Text, "<tg-emoji") {
		t.Fatalf("unauthorized reply should use HTML custom emoji: %+v", unauth)
	}
	assertValidTelegramHTML(t, "en unauthorized", unauth.Text)

	for _, lang := range []string{"en", "fa"} {
		privCB("lang:" + lang)
		startSentBefore := len(api.sent)
		startEditedBefore := len(api.edited)

		for _, cmd := range []string{"/start", "/help", "/links", "/bots", "/cache", "/relays", "/settings", "/status", "/api"} {
			privMsg(cmd)
		}
		for _, cb := range []string{
			"bots:check", "bots:conc", "bots:delmenu",
			"cache:diskmenu", "cache:rammenu", "cache:ramenu",
			"menu:domain", "menu:edge", "menu:limit", "menu:admins",
			"api:endpoint", "api:list:0",
			"apikey:view:" + ak.ID, "apikey:reveal:" + ak.ID, "apikey:freeze:" + ak.ID,
			"apikey:limits:" + ak.ID, "apikey:limwin:" + ak.ID + ":daily", "apikey:askdel:" + ak.ID,
		} {
			privCB(cb)
		}

		for i := startSentBefore; i < len(api.sent); i++ {
			req := api.sent[i]
			if req.ParseMode != "HTML" {
				t.Fatalf("%s sent[%d] missing HTML parse mode: %+v", lang, i, req)
			}
			assertValidTelegramHTML(t, lang+" sent", req.Text)
			if lang == "en" {
				if strings.Contains(req.Text, "\u200f") {
					t.Fatalf("English sent[%d] contains RTL mark \\u200f:\n%s", i, req.Text)
				}
				if !strings.Contains(req.Text, "<tg-emoji") || (!strings.Contains(req.Text, "« ════════════════════════ »") && !strings.Contains(req.Text, "《 ═══════════════════════ 》")) {
					t.Fatalf("English sent[%d] missing custom emoji or framed divider:\n%s", i, req.Text)
				}
			}
		}
		for i := startEditedBefore; i < len(api.edited); i++ {
			req := api.edited[i]
			if req.ParseMode != "HTML" {
				t.Fatalf("%s edited[%d] missing HTML parse mode: %+v", lang, i, req)
			}
			assertValidTelegramHTML(t, lang+" edited", req.Text)
			if lang == "en" {
				if strings.Contains(req.Text, "\u200f") {
					t.Fatalf("English edited[%d] contains RTL mark \\u200f:\n%s", i, req.Text)
				}
				if !strings.Contains(req.Text, "<tg-emoji") {
					t.Fatalf("English edited[%d] missing custom emoji:\n%s", i, req.Text)
				}
				// Multi-section panels (all except confirmation prompt) must include framed dividers.
				if !strings.Contains(req.Text, "Permanently delete API key") &&
					!strings.Contains(req.Text, "« ════════════════════════ »") &&
					!strings.Contains(req.Text, "《 ═══════════════════════ 》") {
					t.Fatalf("English edited[%d] missing framed divider:\n%s", i, req.Text)
				}
			}
		}
	}
}
