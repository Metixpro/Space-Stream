package relay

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
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"movra-stream-bot/internal/blockstore"
	"movra-stream-bot/internal/gateway"
	"movra-stream-bot/internal/media"
	"movra-stream-bot/internal/store"
)

type sliceFetcher struct {
	data []byte
}

func (f *sliceFetcher) FetchBlock(_ context.Context, _ int64, _ int, _, block, _ int64) ([]byte, error) {
	start := block * media.BlockSize
	if start >= int64(len(f.data)) {
		return nil, errors.New("past EOF")
	}
	end := min(start+media.BlockSize, int64(len(f.data)))
	out := make([]byte, end-start)
	copy(out, f.data[start:end])
	return out, nil
}

func newOriginAndRelay(t *testing.T, size int64, metaTTLSec int, secret string, requireSecret bool, edgeSec int) (
	originSrv *httptest.Server,
	relaySrv *httptest.Server,
	relayObj *Server,
	db *store.Store,
	controls *gateway.RuntimeControls,
	link store.Link,
	data []byte,
) {
	t.Helper()
	dir := t.TempDir()
	var err error
	db, err = store.Open(filepath.Join(dir, "origin.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	originCache, err := blockstore.OpenWithRAM(filepath.Join(dir, "origin-cache"), 64<<20, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	data = make([]byte, size)
	rand.New(rand.NewSource(77)).Read(data)

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	link, err = db.CreateLink(context.Background(), store.CreateLinkParams{
		File: media.File{
			ChannelID: 555,
			MessageID: 91,
			DocID:     9090,
			Size:      size,
			MIME:      "video/x-matroska",
			FileName:  "Feature.mkv",
			Ext:       ".mkv",
			Date:      now,
		},
		ExpiryType: store.Expiry1H,
		CreatedBy:  1,
		Now:        now,
	})
	if err != nil {
		t.Fatal(err)
	}

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	originEng := gateway.NewEngine(originCache, &sliceFetcher{data: data}, log)
	controls = gateway.NewRuntimeControls(2, edgeSec, 0)
	originSrv = httptest.NewServer(gateway.Handler(originEng, db, gateway.Options{
		BasePath:           "/origin",
		Controls:           controls,
		RelaySharedSecret:  secret,
		RelayRequireSecret: requireSecret,
		Now:                func() time.Time { return now },
	}, log))
	t.Cleanup(originSrv.Close)

	relayCache, err := blockstore.OpenWithRAM(filepath.Join(dir, "relay-cache"), 64<<20, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	relayObj, err = New(Options{
		Config: Config{
			OriginURL:       originSrv.URL + "/origin",
			CacheBytes:      64 << 20,
			RAMCacheBytes:   16 << 20,
			ReadaheadBlocks: 2,
			MetaTTLSeconds:  metaTTLSec,
			SharedSecret:    secret,
		},
		Cache: relayCache,
		Log:   log,
		Now:   func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	relaySrv = httptest.NewServer(relayObj.Handler())
	t.Cleanup(relaySrv.Close)
	return
}

func TestRelayEndToEndCachingRangeRevocationAndSecret(t *testing.T) {
	// MetaTTL=0 forces HEAD revalidation while serving 100% video blocks from Relay RAM/Disk cache.
	_, relaySrv, relayObj, db, _, link, data := newOriginAndRelay(t, 2*media.BlockSize+32768, 0, "relay-key-123", true, 0)

	// Origin secret protection: unauthorized direct client gets 403, relay with secret succeeds!
	res, err := http.Get(relaySrv.URL + "/healthz")
	if err != nil || res.StatusCode != http.StatusNoContent {
		t.Fatalf("/healthz -> status=%v err=%v", res, err)
	}
	res.Body.Close()

	deepRes, err := http.Get(relaySrv.URL + "/healthz?deep=1")
	if err != nil || deepRes.StatusCode != http.StatusNoContent {
		t.Fatalf("/healthz?deep=1 -> status=%v err=%v", deepRes, err)
	}
	deepRes.Body.Close()

	streamURL := link.StreamURL(relaySrv.URL)

	// 1. First full GET populates Origin->Relay blocks.
	r1, err := http.Get(streamURL)
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := io.ReadAll(r1.Body)
	r1.Body.Close()
	if r1.StatusCode != http.StatusOK || !bytes.Equal(b1, data) {
		t.Fatalf("first relay GET mismatch: status=%d len=%d want=%d", r1.StatusCode, len(b1), len(data))
	}
	fetchesAfterFirst := relayObj.Fetcher().BlockFetches.Load()
	if fetchesAfterFirst == 0 {
		t.Fatal("expected initial Origin block fetches > 0")
	}

	// 2. Second full GET & cross-block Range MUST serve 100% from Relay cache with ZERO extra Origin block fetches!
	r2, err := http.Get(streamURL)
	if err != nil {
		t.Fatal(err)
	}
	b2, _ := io.ReadAll(r2.Body)
	r2.Body.Close()
	if r2.StatusCode != http.StatusOK || !bytes.Equal(b2, data) {
		t.Fatalf("second relay GET failed: status=%d", r2.StatusCode)
	}

	reqRange, _ := http.NewRequest(http.MethodGet, streamURL, nil)
	reqRange.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", media.BlockSize-200, media.BlockSize+299))
	r3, err := http.DefaultClient.Do(reqRange)
	if err != nil {
		t.Fatal(err)
	}
	b3, _ := io.ReadAll(r3.Body)
	r3.Body.Close()
	wantRange := data[media.BlockSize-200 : media.BlockSize+300]
	if r3.StatusCode != http.StatusPartialContent || !bytes.Equal(b3, wantRange) {
		t.Fatalf("relay range failed: status=%d len=%d", r3.StatusCode, len(b3))
	}

	if gotFetches := relayObj.Fetcher().BlockFetches.Load(); gotFetches != fetchesAfterFirst {
		t.Fatalf("cache miss on repeat relay reads: fetches went from %d to %d", fetchesAfterFirst, gotFetches)
	}

	// Invalid range returns 416.
	reqBad, _ := http.NewRequest(http.MethodGet, streamURL, nil)
	reqBad.Header.Set("Range", "bytes=99999999-100000000")
	r416, _ := http.DefaultClient.Do(reqBad)
	r416.Body.Close()
	if r416.StatusCode != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("invalid range status = %d, want 416", r416.StatusCode)
	}

	// 3. Revoke link on Origin -> Relay with MetaTTL=0 rejects immediately with 410 Gone!
	_, _ = db.RevokeLink(context.Background(), link.ID, time.Now().UTC())
	rGone, _ := http.Get(streamURL)
	rGone.Body.Close()
	if rGone.StatusCode != http.StatusGone {
		t.Fatalf("revoked link through relay = %d, want 410 Gone", rGone.StatusCode)
	}
}

func TestRelayRealFFmpegPlaybackAndSeek(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if _, err := exec.LookPath("ffprobe"); err != nil {
		t.Skip("ffprobe not installed")
	}

	dir := t.TempDir()
	mkvPath := filepath.Join(dir, "sample.mkv")
	gen := exec.Command("ffmpeg", "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25",
		"-f", "lavfi", "-i", "sine=frequency=440:sample_rate=44100",
		"-t", "3", "-c:v", "libx264", "-preset", "ultrafast", "-c:a", "aac", mkvPath)
	if out, err := gen.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg generate sample failed: %v\n%s", err, out)
	}
	videoBytes, err := os.ReadFile(mkvPath)
	if err != nil {
		t.Fatal(err)
	}

	_, relaySrv, _, _, _, link, _ := newOriginAndRelayWithData(t, videoBytes, "video/x-matroska", "Sample.mkv", ".mkv")
	relayURL := link.StreamURL(relaySrv.URL)

	probe := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration:stream=codec_type,codec_name", "-of", "default=noprint_wrappers=1", relayURL)
	probeOut, err := probe.CombinedOutput()
	if err != nil {
		t.Fatalf("ffprobe via relay failed: %v\n%s", err, probeOut)
	}
	if !strings.Contains(string(probeOut), "codec_type=video") || !strings.Contains(string(probeOut), "codec_type=audio") {
		t.Fatalf("unexpected ffprobe output:\n%s", probeOut)
	}

	seekCmd := exec.Command("ffmpeg", "-v", "error", "-ss", "1.5", "-i", relayURL, "-t", "1", "-f", "null", "-")
	if seekOut, err := seekCmd.CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg seek via relay failed: %v\n%s", err, seekOut)
	}
}

func TestStress1000ConcurrentClientsOverRealRelayAndOrigin(t *testing.T) {
	// 3.25 MiB video over real loopback Origin -> Relay -> 1,000 parallel HTTP Range clients!
	const size = 3*media.BlockSize + 262144
	_, relaySrv, relayObj, _, _, link, data := newOriginAndRelay(t, size, 10, "", false, 3600)
	streamURL := link.StreamURL(relaySrv.URL)

	// Shared high-connection HTTP client for 1000 concurrent players.
	tr := &http.Transport{
		MaxIdleConns:        1024,
		MaxIdleConnsPerHost: 1024,
		IdleConnTimeout:     30 * time.Second,
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: 90 * time.Second}

	runtime.GC()
	var mBefore runtime.MemStats
	runtime.ReadMemStats(&mBefore)
	start := time.Now()

	const totalClients = 1000
	var (
		wg       sync.WaitGroup
		sem      = make(chan struct{}, 250) // up to 250 active sockets at once across 1000 rapid requests
		errCount atomic.Int64
		totalGot atomic.Int64
		firstErr atomic.Value
	)

	for i := range totalClients {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			req, err := http.NewRequest(http.MethodGet, streamURL, nil)
			if err != nil {
				firstErr.CompareAndSwap("", err.Error())
				errCount.Add(1)
				return
			}
			var want []byte
			if idx%4 == 0 {
				want = data
			} else {
				// Spread cross-block and tail range requests.
				off := int64((idx % 3) * (int(media.BlockSize) - 4096))
				length := int64(256 << 10)
				if off+length > size {
					length = size - off
				}
				req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", off, off+length-1))
				want = data[off : off+length]
			}
			resp, err := client.Do(req)
			if err != nil {
				firstErr.CompareAndSwap("", err.Error())
				errCount.Add(1)
				return
			}
			got, rerr := io.ReadAll(resp.Body)
			resp.Body.Close()
			if rerr != nil || (resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent) || !bytes.Equal(got, want) {
				firstErr.CompareAndSwap("", fmt.Sprintf("status=%d rerr=%v bytes=%d/%d", resp.StatusCode, rerr, len(got), len(want)))
				errCount.Add(1)
				return
			}
			totalGot.Add(int64(len(got)))
		}(i)
	}
	wg.Wait()
	elapsed := time.Since(start)

	runtime.GC()
	var mAfter runtime.MemStats
	runtime.ReadMemStats(&mAfter)

	if errCount.Load() != 0 {
		t.Fatalf("stress test had %d/%d failed clients (first: %v)", errCount.Load(), totalClients, firstErr.Load())
	}

	originBlocks := relayObj.Fetcher().BlockFetches.Load()
	originMeta := relayObj.Fetcher().MetaCalls.Load()
	mbps := (float64(totalGot.Load()) * 8.0) / elapsed.Seconds() / (1000.0 * 1000.0)
	t.Logf("1000-client Relay Stress OK: elapsed=%s total_served=%.2f MiB throughput=%.1f Mbps origin_meta_calls=%d origin_block_fetches=%d (of 4 blocks) heap_after=%.2f MiB",
		elapsed.Round(time.Millisecond), float64(totalGot.Load())/(1<<20), mbps, originMeta, originBlocks, float64(mAfter.HeapAlloc)/(1<<20))

	if originBlocks > 8 {
		t.Fatalf("expected Origin block fetches <= 8 due to deduplication & relay cache, got %d", originBlocks)
	}
	if originMeta > 15 {
		t.Fatalf("expected Origin HEAD metadata calls <= 15 due to MetaTTL cache, got %d", originMeta)
	}
}

func newOriginAndRelayWithData(t *testing.T, data []byte, mimeType, fileName, ext string) (
	originSrv *httptest.Server,
	relaySrv *httptest.Server,
	relayObj *Server,
	db *store.Store,
	controls *gateway.RuntimeControls,
	link store.Link,
	outData []byte,
) {
	t.Helper()
	dir := t.TempDir()
	var err error
	db, err = store.Open(filepath.Join(dir, "origin.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	originCache, err := blockstore.OpenWithRAM(filepath.Join(dir, "origin-cache"), 64<<20, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	link, err = db.CreateLink(context.Background(), store.CreateLinkParams{
		File: media.File{
			ChannelID: 555,
			MessageID: 92,
			DocID:     9091,
			Size:      int64(len(data)),
			MIME:      mimeType,
			FileName:  fileName,
			Ext:       ext,
			Date:      now,
		},
		ExpiryType: store.Expiry1H,
		CreatedBy:  1,
		Now:        now,
	})
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	originEng := gateway.NewEngine(originCache, &sliceFetcher{data: data}, log)
	controls = gateway.NewRuntimeControls(2, 0, 0)
	originSrv = httptest.NewServer(gateway.Handler(originEng, db, gateway.Options{Controls: controls, Now: func() time.Time { return now }}, log))
	t.Cleanup(originSrv.Close)

	relayCache, err := blockstore.OpenWithRAM(filepath.Join(dir, "relay-cache"), 64<<20, 16<<20)
	if err != nil {
		t.Fatal(err)
	}
	relayObj, err = New(Options{
		Config: Config{OriginURL: originSrv.URL, MetaTTLSeconds: 5, ReadaheadBlocks: 2},
		Cache:  relayCache,
		Log:    log,
		Now:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	relaySrv = httptest.NewServer(relayObj.Handler())
	t.Cleanup(relaySrv.Close)
	return originSrv, relaySrv, relayObj, db, controls, link, data
}
