package tgpool

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gotd/td/tgerr"

	"movra-stream-bot/internal/config"
	"movra-stream-bot/internal/media"
)

type fakeWorker struct {
	id          int64
	username    string
	notReady    bool
	err         error
	onGet       func(ctx context.Context, channelID int64, offset int64, limit int) ([]byte, error)
	onInspect   func(ctx context.Context, channelID int64, msgID int) (media.Message, error)
	onCheckChan func(ctx context.Context, channelID int64) (string, error)
	onVerify    func(ctx context.Context, channelID int64, msgID int) (string, media.Message, error)
	calls       atomic.Int64
	invalidated atomic.Int64
	running     atomic.Int64
	peak        atomic.Int64
	delay       time.Duration
	canceledCtx atomic.Bool
}

func (f *fakeWorker) settled() <-chan struct{} {
	ch := make(chan struct{})
	close(ch)
	return ch
}

func (f *fakeWorker) status() BotStatus {
	return BotStatus{ID: f.id, Username: f.username, Ready: !f.notReady, Err: f.err}
}

func (f *fakeWorker) getBlock(ctx context.Context, channelID int64, _ int, _, offset int64, limit int) ([]byte, error) {
	f.calls.Add(1)
	n := f.running.Add(1)
	defer f.running.Add(-1)
	for {
		p := f.peak.Load()
		if n <= p || f.peak.CompareAndSwap(p, n) {
			break
		}
	}
	if f.delay > 0 {
		timer := time.NewTimer(f.delay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return nil, ctx.Err()
		}
	}
	return f.onGet(ctx, channelID, offset, limit)
}

func (f *fakeWorker) inspectMessage(ctx context.Context, channelID int64, msgID int) (media.Message, error) {
	f.calls.Add(1)
	if f.onInspect != nil {
		return f.onInspect(ctx, channelID, msgID)
	}
	return media.Message{ID: msgID, ChannelID: channelID, Exists: true}, nil
}

func (f *fakeWorker) checkChannel(ctx context.Context, channelID int64) (string, error) {
	f.calls.Add(1)
	if f.onCheckChan != nil {
		return f.onCheckChan(ctx, channelID)
	}
	return "Private Channel", nil
}

func (f *fakeWorker) checkChannelMessage(ctx context.Context, channelID int64, msgID int) (string, media.Message, error) {
	f.calls.Add(1)
	if f.onVerify != nil {
		return f.onVerify(ctx, channelID, msgID)
	}
	return "Private Channel", media.Message{ID: msgID, ChannelID: channelID, Exists: true}, nil
}

func (f *fakeWorker) uploadVideo(_ context.Context, channelID int64, _, fileName, mime, caption string) (media.File, error) {
	f.calls.Add(1)
	return media.File{ChannelID: channelID, MessageID: 1, DocID: 1, Size: 1024, MIME: mime, FileName: fileName, Caption: caption}, nil
}

func (f *fakeWorker) invalidate(int64, int) { f.invalidated.Add(1) }

func full(_ context.Context, _ int64, _ int64, limit int) ([]byte, error) {
	return bytes.Repeat([]byte{'x'}, limit), nil
}

func testPool(t *testing.T, concurrency int, w ...worker) *Pool {
	t.Helper()
	oldRead, oldLookup := botReadGap, lookupGap
	botReadGap = 0
	lookupGap = 0
	t.Cleanup(func() {
		botReadGap = oldRead
		lookupGap = oldLookup
	})
	return newPool(w, concurrency, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func testCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestFetchBlockShortLastBlockAndJoinsParts(t *testing.T) {
	const size = media.BlockSize + 500
	w := &fakeWorker{id: 1, onGet: func(_ context.Context, _ int64, offset int64, limit int) ([]byte, error) {
		if offset == media.BlockSize {
			return bytes.Repeat([]byte{'z'}, 500), nil
		}
		if offset == 0 {
			return bytes.Repeat([]byte{'a'}, 4096), nil
		}
		return bytes.Repeat([]byte{'b'}, limit), nil
	}}
	p := testPool(t, 1, w)
	got0, err := p.FetchBlock(testCtx(t), 555, 1, 1, 0, size)
	if err != nil || int64(len(got0)) != media.BlockSize || got0[0] != 'a' || got0[4096] != 'b' {
		t.Fatalf("block 0 len=%d err=%v", len(got0), err)
	}
	got1, err := p.FetchBlock(testCtx(t), 555, 1, 1, 1, size)
	if err != nil || len(got1) != 500 {
		t.Fatalf("block 1 len=%d err=%v", len(got1), err)
	}
}

func TestFloodWaitFileRefRefreshAndChannelAccessErrors(t *testing.T) {
	// Flood wait moves immediately to healthy bot.
	flooded := &fakeWorker{id: 1, onGet: func(context.Context, int64, int64, int) ([]byte, error) {
		return nil, tgerr.New(420, "FLOOD_WAIT_30")
	}}
	healthy := &fakeWorker{id: 2, onGet: full}
	p := testPool(t, 4, flooded, healthy)
	for b := range int64(4) {
		if _, err := p.FetchBlock(testCtx(t), 555, 1, 1, b, 5*media.BlockSize); err != nil {
			t.Fatal(err)
		}
	}
	if flooded.calls.Load() != 1 || healthy.calls.Load() != 4 {
		t.Fatalf("flood failover failed: flooded=%d healthy=%d", flooded.calls.Load(), healthy.calls.Load())
	}

	// FILE_REFERENCE_EXPIRED invalidates (channel, msg) and retries.
	var refCalls atomic.Int64
	refBot := &fakeWorker{id: 3}
	refBot.onGet = func(_ context.Context, _ int64, _ int64, limit int) ([]byte, error) {
		if refCalls.Add(1) == 1 {
			return nil, tgerr.New(400, "FILE_REFERENCE_EXPIRED")
		}
		return bytes.Repeat([]byte{'r'}, limit), nil
	}
	if _, err := testPool(t, 1, refBot).FetchBlock(testCtx(t), 555, 9, 1, 0, media.BlockSize); err != nil {
		t.Fatal(err)
	}
	if refBot.invalidated.Load() != 1 {
		t.Fatalf("expected 1 invalidation, got %d", refBot.invalidated.Load())
	}

	// All bots lacking channel access returns ErrChannelAccess promptly.
	noAccess := &fakeWorker{id: 4, onGet: func(context.Context, int64, int64, int) ([]byte, error) {
		return nil, tgerr.New(400, "CHANNEL_PRIVATE")
	}}
	_, err := testPool(t, 1, noAccess).FetchBlock(testCtx(t), 777, 1, 1, 0, media.BlockSize)
	if !errors.Is(err, ErrChannelAccess) {
		t.Fatalf("err = %v, want ErrChannelAccess", err)
	}

	// ErrMessageGone fails immediately without retrying.
	gone := &fakeWorker{id: 5, onGet: func(context.Context, int64, int64, int) ([]byte, error) {
		return nil, ErrMessageGone
	}}
	_, err = testPool(t, 1, gone).FetchBlock(testCtx(t), 555, 1, 1, 0, media.BlockSize)
	if !errors.Is(err, ErrMessageGone) || gone.calls.Load() != 1 {
		t.Fatalf("ErrMessageGone: err=%v calls=%d", err, gone.calls.Load())
	}
}

func TestVerifyChannelAndMessage(t *testing.T) {
	okBot := &fakeWorker{
		id: 1,
		onVerify: func(_ context.Context, ch int64, msg int) (string, media.Message, error) {
			return "Movra Vault", media.Message{ID: msg, ChannelID: ch, Exists: true, IsVideo: true}, nil
		},
	}
	deniedBot := &fakeWorker{
		id: 2,
		onVerify: func(context.Context, int64, int) (string, media.Message, error) {
			return "", media.Message{}, ErrChannelAccess
		},
	}
	p := testPool(t, 2, deniedBot, okBot)
	res, err := p.VerifyChannelAndMessage(testCtx(t), 555, 42)
	if err != nil {
		t.Fatal(err)
	}
	if res.ChannelTitle != "Movra Vault" || res.ReadyBots != 2 || res.AccessibleBots != 1 {
		t.Fatalf("unexpected verify result: %+v", res)
	}

	missingMsgBot := &fakeWorker{
		id: 3,
		onVerify: func(_ context.Context, ch int64, msg int) (string, media.Message, error) {
			return "Movra Vault", media.Message{ID: msg, ChannelID: ch, Exists: false}, nil
		},
	}
	if _, err := testPool(t, 1, missingMsgBot).VerifyChannelAndMessage(testCtx(t), 555, 999); !errors.Is(err, ErrMessageNotFound) {
		t.Fatalf("missing sample message err = %v, want ErrMessageNotFound", err)
	}

	if _, err := testPool(t, 1, &fakeWorker{id: 4, notReady: true}).VerifyChannelAndMessage(testCtx(t), 555, 1); !errors.Is(err, ErrNoBotsReady) {
		t.Fatalf("no ready bots err = %v, want ErrNoBotsReady", err)
	}
}

func TestConcurrencyCapAndContextCancel(t *testing.T) {
	a := &fakeWorker{id: 1, onGet: full, delay: 5 * time.Millisecond}
	b := &fakeWorker{id: 2, onGet: full, delay: 5 * time.Millisecond}
	p := testPool(t, 2, a, b)

	var wg sync.WaitGroup
	for i := range int64(24) {
		wg.Add(1)
		go func(block int64) {
			defer wg.Done()
			if _, err := p.FetchBlock(testCtx(t), 555, 1, 1, block, 30*media.BlockSize); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if a.peak.Load() > 2 || b.peak.Load() > 2 {
		t.Fatalf("concurrency exceeded cap: a=%d b=%d", a.peak.Load(), b.peak.Load())
	}
	if a.calls.Load() == 0 || b.calls.Load() == 0 {
		t.Fatalf("load not spread: a=%d b=%d", a.calls.Load(), b.calls.Load())
	}

	slow := &fakeWorker{id: 3, onGet: full, delay: 5 * time.Second}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := testPool(t, 1, slow).FetchBlock(ctx, 555, 1, 1, 0, media.BlockSize)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want DeadlineExceeded", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("cancel took too long: %s", time.Since(start))
	}
}

func TestDynamicAddRemoveBotsConcurrencyAndChannelCheck(t *testing.T) {
	cfgBot := &fakeWorker{
		id:       100,
		username: "cfg_bot",
		onGet:    full,
		onCheckChan: func(context.Context, int64) (string, error) {
			return "VIP", nil
		},
	}
	p := testPool(t, 2, cfgBot)
	p.Start(testCtx(t))

	dynWorkers := map[int64]*fakeWorker{}
	p.workerFactory = func(token string) (worker, func(context.Context), error) {
		id, err := config.BotID(token)
		if err != nil {
			return nil, nil, err
		}
		if strings.Contains(token, "badsecret") {
			w := &fakeWorker{id: id, notReady: true, err: errors.New("ACCESS_TOKEN_INVALID: " + token)}
			return w, nil, nil
		}
		w := &fakeWorker{
			id:       id,
			username: "dyn_bot",
			onGet:    full,
			onCheckChan: func(context.Context, int64) (string, error) {
				return "", ErrChannelAccess
			},
		}
		dynWorkers[id] = w
		run := func(ctx context.Context) {
			<-ctx.Done()
			w.canceledCtx.Store(true)
		}
		return w, run, nil
	}

	// Failed connection must roll back and scrub secret from error.
	if _, err := p.AddBot(testCtx(t), "200:badsecret_tok", true); !errors.Is(err, ErrBotConnectFailed) || strings.Contains(err.Error(), "badsecret_tok") {
		t.Fatalf("expected scrubbed ErrBotConnectFailed, got %v", err)
	}
	if len(p.Statuses()) != 1 {
		t.Fatalf("failed AddBot left slot behind: %d", len(p.Statuses()))
	}

	// Duplicate ID matches config bot -> ErrBotAlreadyExists.
	if _, err := p.AddBot(testCtx(t), "100:other", true); !errors.Is(err, ErrBotAlreadyExists) {
		t.Fatalf("duplicate bot err = %v, want ErrBotAlreadyExists", err)
	}

	// Valid dynamic bot succeeds, appears in Statuses & CheckChannelAccess.
	st, err := p.AddBot(testCtx(t), "300:goodsecret", true)
	if err != nil || !st.Ready || !st.Dynamic || st.ID != 300 {
		t.Fatalf("AddBot = %+v, %v", st, err)
	}
	if checks, err := p.CheckChannelAccess(testCtx(t), 555); err != nil || len(checks) != 2 || !checks[0].Accessible || checks[1].Accessible {
		t.Fatalf("CheckChannelAccess = %+v, %v", checks, err)
	}

	// Live concurrency validation & update.
	if err := p.SetConcurrency(0); err == nil {
		t.Fatal("expected error for concurrency=0")
	}
	if err := p.SetConcurrency(6); err != nil || p.Concurrency() != 6 {
		t.Fatalf("SetConcurrency(6) = %d, %v", p.Concurrency(), err)
	}

	// Config bot cannot be removed; dynamic bot cancels cleanly on RemoveBot.
	if err := p.RemoveBot(100); !errors.Is(err, ErrBotProtected) {
		t.Fatalf("RemoveBot(config) = %v, want ErrBotProtected", err)
	}
	if err := p.RemoveBot(999); !errors.Is(err, ErrBotNotFound) {
		t.Fatalf("RemoveBot(missing) = %v, want ErrBotNotFound", err)
	}
	if err := p.RemoveBot(300); err != nil {
		t.Fatalf("RemoveBot(300) = %v", err)
	}
	deadline := time.Now().Add(time.Second)
	for !dynWorkers[300].canceledCtx.Load() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !dynWorkers[300].canceledCtx.Load() || len(p.Statuses()) != 1 {
		t.Fatalf("dynamic bot context not canceled or slot remained: canceled=%v len=%d", dynWorkers[300].canceledCtx.Load(), len(p.Statuses()))
	}
}
