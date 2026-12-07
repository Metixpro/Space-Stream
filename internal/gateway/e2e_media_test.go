package gateway

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"space-stream-bot/internal/blockstore"
	"space-stream-bot/internal/media"
	"space-stream-bot/internal/store"
)

// TestRealMKVAndMP4StreamingAndSeekWithFFmpeg generates real legal MKV and MP4 videos
// (~3+ MiB each across multiple 1 MiB blocks), streams them over HTTP with Range seeking,
// and verifies probing, seeking to the middle, short real-clock expiry, and restart persistence.
func TestRealMKVAndMP4StreamingAndSeekWithFFmpeg(t *testing.T) {
	ffmpegBin, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg not installed; skipping real container seek test")
	}
	ffprobeBin, err := exec.LookPath("ffprobe")
	if err != nil {
		t.Skip("ffprobe not installed; skipping real container seek test")
	}

	dir := t.TempDir()
	mp4Path := filepath.Join(dir, "sample.mp4")
	mkvPath := filepath.Join(dir, "sample.mkv")

	// Generate legal synthetic 12-second H.264/AAC videos (~3+ MiB via noisy testsrc2) so they span multiple 1 MiB blocks.
	gen := func(out string) []byte {
		cmd := exec.Command(ffmpegBin,
			"-hide_banner", "-loglevel", "error", "-y",
			"-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25:duration=12",
			"-f", "lavfi", "-i", "sine=frequency=440:duration=12",
			"-c:v", "libx264", "-preset", "ultrafast", "-b:v", "2200k", "-maxrate", "2500k", "-bufsize", "4000k",
			"-c:a", "aac", "-b:a", "128k",
			out,
		)
		if outLog, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("ffmpeg generate %s failed: %v\n%s", out, err, string(outLog))
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		if int64(len(raw)) < 2*media.BlockSize {
			t.Fatalf("generated %s too small (%d bytes) to test multi-block range streaming", out, len(raw))
		}
		return raw
	}

	mp4Bytes := gen(mp4Path)
	mkvBytes := gen(mkvPath)

	filesByDoc := map[int64][]byte{
		501: mp4Bytes,
		502: mkvBytes,
	}
	fetcher := &multiDocFetcher{docs: filesByDoc}

	dbPath := filepath.Join(dir, "space-stream.db")
	db, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := blockstore.Open(filepath.Join(dir, "cache"), 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	engine := NewEngine(cache, fetcher, log)
	srv := httptest.NewServer(Handler(engine, db, Options{BasePath: "/space-test", Readahead: 2}, log))
	defer srv.Close()

	now := time.Now().UTC()
	mp4Link, err := db.CreateLink(context.Background(), store.CreateLinkParams{
		File: media.File{
			ChannelID: 555, MessageID: 101, DocID: 501, Size: int64(len(mp4Bytes)),
			MIME: "application/octet-stream", FileName: "Sample.MP4", Date: now,
		},
		ExpiryType: store.ExpiryNever,
		CreatedBy:  42,
		Now:        now,
	})
	if err != nil {
		t.Fatal(err)
	}
	mkvLink, err := db.CreateLink(context.Background(), store.CreateLinkParams{
		File: media.File{
			ChannelID: 555, MessageID: 102, DocID: 502, Size: int64(len(mkvBytes)),
			MIME: "application/octet-stream", FileName: "Sample.MKV", Date: now,
		},
		ExpiryType: store.ExpiryCustom,
		Duration:   2 * time.Second,
		CreatedBy:  42,
		Now:        now,
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name string
		url  string
		mime string
	}{
		{"MP4 document", mp4Link.StreamURL(srv.URL + "/space-test"), "video/mp4"},
		{"MKV document", mkvLink.StreamURL(srv.URL + "/space-test"), "video/x-matroska"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Verify HEAD Content-Type & Accept-Ranges.
			headRes, err := http.Head(tc.url)
			if err != nil {
				t.Fatal(err)
			}
			headRes.Body.Close()
			if headRes.StatusCode != http.StatusOK || headRes.Header.Get("Content-Type") != tc.mime || headRes.Header.Get("Accept-Ranges") != "bytes" {
				t.Fatalf("HEAD mismatch: status=%d ct=%q ar=%q", headRes.StatusCode, headRes.Header.Get("Content-Type"), headRes.Header.Get("Accept-Ranges"))
			}

			// Verify ffprobe reads stream metadata over HTTP.
			probeOut, err := exec.Command(ffprobeBin, "-v", "error", "-show_entries", "format=duration", "-of", "default=nw=1:nk=1", tc.url).CombinedOutput()
			if err != nil || strings.TrimSpace(string(probeOut)) == "" {
				t.Fatalf("ffprobe failed: %v\n%s", err, string(probeOut))
			}

			// Verify ffmpeg can seek directly to 00:00:06 (middle) over HTTP Range and decode frames cleanly!
			seekCmd := exec.Command(ffmpegBin, "-hide_banner", "-loglevel", "error", "-ss", "6", "-i", tc.url, "-t", "1", "-f", "null", "-")
			if seekOut, err := seekCmd.CombinedOutput(); err != nil {
				t.Fatalf("ffmpeg seek to middle failed: %v\n%s", err, string(seekOut))
			}
		})
	}

	// Wait for real-clock 2s expiry on mkvLink and verify it returns 410 Gone, while mp4Link (never) stays 200.
	time.Sleep(2200 * time.Millisecond)
	expRes, err := http.Head(mkvLink.StreamURL(srv.URL + "/space-test"))
	if err != nil {
		t.Fatal(err)
	}
	expRes.Body.Close()
	if expRes.StatusCode != http.StatusGone {
		t.Fatalf("real-clock expired link status = %d, want 410", expRes.StatusCode)
	}

	// Real restart of SQLite DB: mp4Link (never) still streams, mkvLink stays expired.
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db2, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db2.Close()
	srv2 := httptest.NewServer(Handler(engine, db2, Options{BasePath: "/space-test", Readahead: 2}, log))
	defer srv2.Close()

	stillOK, err := http.Head(mp4Link.StreamURL(srv2.URL + "/space-test"))
	if err != nil {
		t.Fatal(err)
	}
	stillOK.Body.Close()
	if stillOK.StatusCode != http.StatusOK {
		t.Fatalf("never-expiring link after restart = %d, want 200", stillOK.StatusCode)
	}
	stillExp, err := http.Head(mkvLink.StreamURL(srv2.URL + "/space-test"))
	if err != nil {
		t.Fatal(err)
	}
	stillExp.Body.Close()
	if stillExp.StatusCode != http.StatusGone {
		t.Fatalf("expired link after restart = %d, want 410", stillExp.StatusCode)
	}
}

type multiDocFetcher struct {
	docs map[int64][]byte
}

func (m *multiDocFetcher) FetchBlock(_ context.Context, _ int64, _ int, docID, block, _ int64) ([]byte, error) {
	raw := m.docs[docID]
	start := block * media.BlockSize
	end := min(start+media.BlockSize, int64(len(raw)))
	out := make([]byte, end-start)
	copy(out, raw[start:end])
	return out, nil
}
