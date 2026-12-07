package gateway

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"space-stream-bot/internal/blockstore"
	"space-stream-bot/internal/media"
	"space-stream-bot/internal/store"
	"space-stream-bot/internal/tgpool"
)

type fakeFetcher struct {
	data      []byte
	calls     atomic.Int64
	canceled  atomic.Int64
	failErr   atomic.Pointer[error]
	delay     time.Duration
	onStarted chan int64
	mu        sync.Mutex
	blocks    map[int64]int
}

func (f *fakeFetcher) setFail(err error) {
	if err == nil {
		f.failErr.Store(nil)
		return
	}
	f.failErr.Store(&err)
}

func (f *fakeFetcher) FetchBlock(ctx context.Context, _ int64, _ int, _, block, _ int64) ([]byte, error) {
	f.calls.Add(1)
	f.mu.Lock()
	if f.blocks == nil {
		f.blocks = map[int64]int{}
	}
	f.blocks[block]++
	f.mu.Unlock()
	if f.onStarted != nil {
		select {
		case f.onStarted <- block:
		default:
		}
	}
	if f.delay > 0 {
		timer := time.NewTimer(f.delay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			f.canceled.Add(1)
			return nil, ctx.Err()
		}
	}
	if errPtr := f.failErr.Load(); errPtr != nil {
		return nil, *errPtr
	}
	start := block * media.BlockSize
	end := min(start+media.BlockSize, int64(len(f.data)))
	out := make([]byte, end-start)
	copy(out, f.data[start:end])
	return out, nil
}

type harness struct {
	srv     *httptest.Server
	db      *store.Store
	dbPath  string
	cache   *blockstore.Store
	fetcher *fakeFetcher
	engine  *Engine
	data    []byte
	link    store.Link
	clockMu sync.Mutex
	now     time.Time
}

func newHarness(t *testing.T, size int64, cacheCap int64, readahead int, basePath string) *harness {
	t.Helper()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "space-stream.db")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	cache, err := blockstore.Open(filepath.Join(dir, "cache"), cacheCap)
	if err != nil {
		t.Fatal(err)
	}
	data := make([]byte, size)
	rand.New(rand.NewSource(42)).Read(data)
	fetcher := &fakeFetcher{data: data}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := NewEngine(cache, fetcher, log)

	h := &harness{
		db:      db,
		dbPath:  dbPath,
		cache:   cache,
		fetcher: fetcher,
		engine:  engine,
		data:    data,
		now:     time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC),
	}
	link, err := db.CreateLink(context.Background(), store.CreateLinkParams{
		File: media.File{
			ChannelID: 555,
			MessageID: 10,
			DocID:     77,
			Size:      size,
			MIME:      "application/octet-stream",
			FileName:  "Sample.Movie.mkv",
			Date:      time.Unix(1700000000, 0).UTC(),
		},
		ExpiryType: store.Expiry1H,
		CreatedBy:  101,
		Now:        h.getNow(),
	})
	if err != nil {
		t.Fatal(err)
	}
	h.link = link

	h.srv = httptest.NewServer(Handler(engine, db, Options{
		BasePath:  basePath,
		Readahead: readahead,
		Now:       h.getNow,
	}, log))
	t.Cleanup(h.srv.Close)
	return h
}

func (h *harness) getNow() time.Time {
	h.clockMu.Lock()
	defer h.clockMu.Unlock()
	return h.now
}

func (h *harness) advance(d time.Duration) {
	h.clockMu.Lock()
	h.now = h.now.Add(d)
	h.clockMu.Unlock()
}

func (h *harness) url() string {
	return h.link.StreamURL(h.srv.URL)
}

func (h *harness) do(t *testing.T, method, targetURL, rangeHeader string) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, targetURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, body
}

func TestWholeFileHeadAndRanges(t *testing.T) {
	size := 3*media.BlockSize + 1234
	h := newHarness(t, size, 1<<30, 0, "/space-test")

	// HEAD must return metadata with zero Telegram calls.
	headRes, headBody := h.do(t, http.MethodHead, h.link.StreamURL(h.srv.URL+"/space-test"), "")
	if headRes.StatusCode != http.StatusOK || headRes.ContentLength != size || len(headBody) != 0 {
		t.Fatalf("HEAD status=%d len=%d body=%d", headRes.StatusCode, headRes.ContentLength, len(headBody))
	}
	if headRes.Header.Get("Accept-Ranges") != "bytes" || headRes.Header.Get("Content-Type") != "video/x-matroska" {
		t.Errorf("HEAD headers: Accept-Ranges=%q Content-Type=%q", headRes.Header.Get("Accept-Ranges"), headRes.Header.Get("Content-Type"))
	}
	if headRes.Header.Get("X-Accel-Buffering") != "no" {
		t.Errorf("X-Accel-Buffering = %q, want no", headRes.Header.Get("X-Accel-Buffering"))
	}
	if h.fetcher.calls.Load() != 0 {
		t.Fatalf("HEAD triggered %d Telegram calls", h.fetcher.calls.Load())
	}

	// Range tests: start, middle crossing block boundary, open-ended, suffix, last byte, clamped end.
	cases := []struct {
		name, rng string
		from, to  int64
	}{
		{"start", "bytes=0-1023", 0, 1023},
		{"middle cross-block", fmt.Sprintf("bytes=%d-%d", media.BlockSize-16, media.BlockSize+15), media.BlockSize - 16, media.BlockSize + 15},
		{"open to end", fmt.Sprintf("bytes=%d-", size-4096), size - 4096, size - 1},
		{"suffix", "bytes=-256", size - 256, size - 1},
		{"last byte", fmt.Sprintf("bytes=%d-%d", size-1, size-1), size - 1, size - 1},
		{"clamped end", fmt.Sprintf("bytes=%d-%d", size-10, size+500), size - 10, size - 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res, body := h.do(t, http.MethodGet, h.link.StreamURL(h.srv.URL+"/space-test"), tc.rng)
			if res.StatusCode != http.StatusPartialContent {
				t.Fatalf("status=%d want 206", res.StatusCode)
			}
			wantRange := fmt.Sprintf("bytes %d-%d/%d", tc.from, tc.to, size)
			if got := res.Header.Get("Content-Range"); got != wantRange {
				t.Errorf("Content-Range=%q want %q", got, wantRange)
			}
			if !bytes.Equal(body, h.data[tc.from:tc.to+1]) {
				t.Fatal("returned bytes mismatch")
			}
		})
	}

	// Whole file GET.
	res, body := h.do(t, http.MethodGet, h.url(), "")
	if res.StatusCode != http.StatusOK || !bytes.Equal(body, h.data) {
		t.Fatalf("GET full status=%d len=%d", res.StatusCode, len(body))
	}

	// Invalid / unsatisfiable ranges must return 416 with Content-Range: bytes */size.
	invalidRanges := []string{
		fmt.Sprintf("bytes=%d-", size),
		fmt.Sprintf("bytes=%d-%d", size+10, size+20),
		"bytes=500-100",
		"bytes=abc-def",
		"bytes=-0",
		"items=0-10",
	}
	callsBefore := h.fetcher.calls.Load()
	for _, bad := range invalidRanges {
		res, _ := h.do(t, http.MethodGet, h.url(), bad)
		if res.StatusCode != http.StatusRequestedRangeNotSatisfiable {
			t.Errorf("Range %q -> status %d, want 416", bad, res.StatusCode)
		}
		wantCR := fmt.Sprintf("bytes */%d", size)
		if got := res.Header.Get("Content-Range"); got != wantCR {
			t.Errorf("Range %q -> Content-Range %q, want %q", bad, got, wantCR)
		}
	}
	if h.fetcher.calls.Load() != callsBefore {
		t.Error("invalid range triggered Telegram reads")
	}
}

func TestLegacyRoutesBlockedAndExpiryRevokePersistAcrossRestart(t *testing.T) {
	h := newHarness(t, media.BlockSize, 1<<30, 0, "")

	// Legacy jellyfin-telegram paths and web panel must be gone (404).
	for _, p := range []string{"/", "/panel", "/setup", "/s/anytoken/555/10", "/stream/short", "/stream/" + h.link.ID + ".mp4"} {
		res, _ := h.do(t, http.MethodGet, h.srv.URL+p, "")
		if res.StatusCode != http.StatusNotFound {
			t.Errorf("path %s -> %d, want 404", p, res.StatusCode)
		}
	}

	// Create a short-expiry link and a never-expiring link.
	shortLink, err := h.db.CreateLink(context.Background(), store.CreateLinkParams{
		File:       h.link.MediaFile(),
		ExpiryType: store.ExpiryCustom,
		Duration:   10 * time.Second,
		CreatedBy:  101,
		Now:        h.getNow(),
	})
	if err != nil {
		t.Fatal(err)
	}
	neverLink, err := h.db.CreateLink(context.Background(), store.CreateLinkParams{
		File:       h.link.MediaFile(),
		ExpiryType: store.ExpiryNever,
		CreatedBy:  101,
		Now:        h.getNow(),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Revoke h.link only; sibling links must keep working.
	if _, err := h.db.RevokeLink(context.Background(), h.link.ID, h.getNow()); err != nil {
		t.Fatal(err)
	}

	// Simulate real restart: reopen SQLite database and rebuild HTTP handler.
	if err := h.db.Close(); err != nil {
		t.Fatal(err)
	}
	reopenedDB, err := store.Open(h.dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer reopenedDB.Close()

	restartedSrv := httptest.NewServer(Handler(h.engine, reopenedDB, Options{Now: h.getNow}, slog.New(slog.NewTextHandler(io.Discard, nil))))
	defer restartedSrv.Close()

	// Revoked link stays 410 Gone after restart.
	res, _ := h.do(t, http.MethodGet, h.link.StreamURL(restartedSrv.URL), "bytes=0-10")
	if res.StatusCode != http.StatusGone {
		t.Fatalf("revoked link after restart -> %d, want 410", res.StatusCode)
	}
	// Short-expiry link works before expiry, returns 410 Gone after expiry.
	res, _ = h.do(t, http.MethodGet, shortLink.StreamURL(restartedSrv.URL), "bytes=0-10")
	if res.StatusCode != http.StatusPartialContent {
		t.Fatalf("short link before expiry -> %d, want 206", res.StatusCode)
	}
	h.advance(11 * time.Second)
	res, _ = h.do(t, http.MethodGet, shortLink.StreamURL(restartedSrv.URL), "bytes=0-10")
	if res.StatusCode != http.StatusGone {
		t.Fatalf("short link after expiry -> %d, want 410", res.StatusCode)
	}
	// Never-expiring link still works even years later after restart.
	h.advance(365 * 24 * time.Hour)
	res, _ = h.do(t, http.MethodGet, neverLink.StreamURL(restartedSrv.URL), "bytes=0-10")
	if res.StatusCode != http.StatusPartialContent {
		t.Fatalf("never link after restart + 1y -> %d, want 206", res.StatusCode)
	}
}

func TestCacheCapConcurrencyTelegramErrorsAndDisconnectCancel(t *testing.T) {
	// 1. Strict cache cap (2 MiB cap for 4 MiB file).
	h := newHarness(t, 4*media.BlockSize, 2*media.BlockSize, 0, "")
	res, body := h.do(t, http.MethodGet, h.url(), "")
	if res.StatusCode != http.StatusOK || !bytes.Equal(body, h.data) {
		t.Fatalf("full read under 2 MiB cache cap failed: status=%d", res.StatusCode)
	}
	if h.cache.Used() > 2*media.BlockSize {
		t.Fatalf("cache exceeded cap: used=%d cap=%d", h.cache.Used(), 2*media.BlockSize)
	}

	// 2. Concurrent readers share a single Telegram fetch.
	h2 := newHarness(t, media.BlockSize, 1<<30, 0, "")
	h2.fetcher.delay = 80 * time.Millisecond
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, b := h2.do(t, http.MethodGet, h2.url(), "")
			if r.StatusCode != http.StatusOK || !bytes.Equal(b, h2.data) {
				t.Errorf("concurrent read failed: status=%d", r.StatusCode)
			}
		}()
	}
	wg.Wait()
	if got := h2.fetcher.calls.Load(); got != 1 {
		t.Fatalf("8 concurrent readers made %d Telegram calls, want 1", got)
	}

	// 3. Telegram errors -> clean 502; ErrMessageGone -> 404; recovery works.
	h3 := newHarness(t, media.BlockSize, 1<<30, 0, "")
	h3.fetcher.setFail(errors.New("mtproto timeout"))
	r502, _ := h3.do(t, http.MethodGet, h3.url(), "")
	if r502.StatusCode != http.StatusBadGateway {
		t.Fatalf("telegram outage status = %d, want 502", r502.StatusCode)
	}
	h3.fetcher.setFail(tgpool.ErrMessageGone)
	r404, _ := h3.do(t, http.MethodGet, h3.url(), "")
	if r404.StatusCode != http.StatusNotFound {
		t.Fatalf("deleted telegram file status = %d, want 404", r404.StatusCode)
	}
	h3.fetcher.setFail(nil)
	r200, _ := h3.do(t, http.MethodGet, h3.url(), "")
	if r200.StatusCode != http.StatusOK {
		t.Fatalf("recovery status = %d, want 200", r200.StatusCode)
	}

	// 4. Player disconnect cancels in-flight Telegram fetch immediately.
	h4 := newHarness(t, 6*media.BlockSize, 1<<30, 4, "")
	h4.fetcher.delay = 5 * time.Second
	h4.fetcher.onStarted = make(chan int64, 16)

	reqCtx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, h4.url(), nil)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		resp, err := http.DefaultClient.Do(req)
		if err == nil {
			resp.Body.Close()
		}
		done <- err
	}()

	select {
	case <-h4.fetcher.onStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("fetch did not start")
	}
	// Disconnect player!
	cancel()
	<-done

	deadline := time.Now().Add(2 * time.Second)
	for h4.fetcher.canceled.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if h4.fetcher.canceled.Load() == 0 {
		t.Fatal("in-flight Telegram read was not cancelled after player disconnected")
	}
}

func TestStreamLimitEdgeCacheMetricsAndHighConcurrency(t *testing.T) {
	dir := t.TempDir()
	db, err := store.Open(filepath.Join(dir, "space-stream.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cache, err := blockstore.OpenWithRAM(filepath.Join(dir, "cache"), 1<<30, 8<<20)
	if err != nil {
		t.Fatal(err)
	}

	size := 3 * media.BlockSize
	data := make([]byte, size)
	rand.New(rand.NewSource(99)).Read(data)
	fetcher := &fakeFetcher{data: data, delay: 40 * time.Millisecond}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := NewEngine(cache, fetcher, log)

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	link, err := db.CreateLink(context.Background(), store.CreateLinkParams{
		File: media.File{
			ChannelID: 555,
			MessageID: 88,
			DocID:     888,
			Size:      size,
			MIME:      "video/x-matroska",
			FileName:  "Movie.mkv",
			Ext:       ".mkv",
			Date:      now,
		},
		ExpiryType: store.ExpiryCustom,
		Duration:   10 * time.Minute,
		CreatedBy:  1,
		Now:        now,
	})
	if err != nil {
		t.Fatal(err)
	}

	controls := NewRuntimeControls(2, 0, 1)
	srv := httptest.NewServer(Handler(engine, db, Options{Controls: controls, Now: func() time.Time { return now }}, log))
	defer srv.Close()

	url := link.StreamURL(srv.URL)

	// 1. Default edgeCache=0 -> private, no-store, and MaxActiveStreams=1 rejects concurrent 2nd request with 503 Retry-After: 5.
	var wg sync.WaitGroup
	var okCount, busyCount atomic.Int64
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req, _ := http.NewRequest(http.MethodGet, url, nil)
			req.Header.Set("Range", "bytes=0-1023")
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
			switch resp.StatusCode {
			case http.StatusPartialContent:
				okCount.Add(1)
				if cc := resp.Header.Get("Cache-Control"); cc != "private, no-store" {
					t.Errorf("Cache-Control = %q, want private, no-store", cc)
				}
			case http.StatusServiceUnavailable:
				busyCount.Add(1)
				if ra := resp.Header.Get("Retry-After"); ra != "5" {
					t.Errorf("503 Retry-After = %q, want 5", ra)
				}
			default:
				t.Errorf("unexpected status %d", resp.StatusCode)
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 1 || busyCount.Load() != 1 {
		t.Fatalf("expected 1x206 and 1x503 under limit=1, got ok=%d busy=%d", okCount.Load(), busyCount.Load())
	}

	// 2. Enable edge cache (3600s) -> clamped to link remaining 600s! Also lift limit and stream 64 parallel viewers.
	controls.SetEdgeCacheSeconds(3600)
	controls.SetMaxActiveStreams(0)
	fetcher.delay = 0

	var pwg sync.WaitGroup
	for g := range 64 {
		pwg.Add(1)
		go func(i int) {
			defer pwg.Done()
			req, _ := http.NewRequest(http.MethodGet, url, nil)
			if i%2 == 0 {
				req.Header.Set("Range", "bytes=1048576-2097151")
			}
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Error(err)
				return
			}
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if cc := resp.Header.Get("Cache-Control"); cc != "public, max-age=600, s-maxage=600" {
				t.Errorf("clamped edge Cache-Control = %q, want public, max-age=600, s-maxage=600", cc)
			}
			if i%2 == 0 && !bytes.Equal(body, data[1048576:2097152]) {
				t.Errorf("range mismatch on goroutine %d", i)
			} else if i%2 != 0 && !bytes.Equal(body, data) {
				t.Errorf("full body mismatch on goroutine %d", i)
			}
		}(g)
	}
	pwg.Wait()

	snap := controls.Metrics()
	if snap.ActiveStreams != 0 || snap.PeakStreams < 2 || snap.RejectedLimit != 1 || snap.BytesServed <= size {
		t.Fatalf("unexpected metrics snapshot: %+v", snap)
	}
	if fetcher.calls.Load() > 4 {
		t.Fatalf("expected deduplicated cached blocks (<=4 fetches), got %d", fetcher.calls.Load())
	}
}
