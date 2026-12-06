// Derived from github.com/Aryan-mor/jellyfin-telegram (GPL-3.0) and modified for
// Movra Stream Bot (2026-12-06).
package gateway

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"movra-stream-bot/internal/media"
	"movra-stream-bot/internal/store"
	"movra-stream-bot/internal/tgpool"
)

// LinkResolver resolves an independent random link ID into an active stream mapping.
type LinkResolver interface {
	ResolveActiveLink(ctx context.Context, id string, now time.Time) (store.Link, error)
}

// Options configures the HTTP streaming handler.
type Options struct {
	// BasePath is an optional URL prefix (e.g. "/movra-test"). When non-empty, both
	// /stream/{token} and <BasePath>/stream/{token} are accepted so reverse proxies
	// work whether or not they strip the prefix.
	BasePath           string
	Readahead          int
	Controls           *RuntimeControls
	RelaySharedSecret  string
	RelayRequireSecret bool
	Store              *store.Store
	Uploader           MediaUploader
	DefaultChannelID   int64
	PublicBaseURL      string
	APIPrefix          string
	AllowPrivateFetch  bool
	Now                func() time.Time
}

// Handler returns the HTTP routes for Movra Stream Bot.
// Only /healthz and /stream/{token} (plus optional BasePath equivalents) are exposed;
// no shared gateway token, legacy /s/ routes, or web panel exist.
func Handler(e *Engine, links LinkResolver, o Options, log *slog.Logger) http.Handler {
	if log == nil {
		log = slog.Default()
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	controls := o.Controls
	if controls == nil {
		controls = NewRuntimeControls(o.Readahead, 0, 0)
	}
	if o.Store == nil {
		if st, ok := links.(*store.Store); ok {
			o.Store = st
		}
	}
	s := &server{engine: e, links: links, opts: o, controls: controls, log: log}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /stream/{token}", s.stream)

	base := strings.TrimRight(o.BasePath, "/")
	if base != "" && base != "/" {
		if !strings.HasPrefix(base, "/") {
			base = "/" + base
		}
		mux.HandleFunc("GET "+base+"/healthz", s.health)
		mux.HandleFunc("GET "+base+"/stream/{token}", s.stream)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sub, ok := s.matchAPIRoute(r); ok {
			s.serveAPI(w, r, sub)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

type server struct {
	engine   *Engine
	links    LinkResolver
	opts     Options
	controls *RuntimeControls
	log      *slog.Logger
}

func (s *server) health(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) stream(w http.ResponseWriter, r *http.Request) {
	if s.opts.RelayRequireSecret && s.opts.RelaySharedSecret != "" {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("X-Movra-Relay-Key")), []byte(s.opts.RelaySharedSecret)) != 1 {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
	}

	id, reqExt, ok := ParseStreamToken(r.PathValue("token"))
	if !ok {
		http.NotFound(w, r)
		return
	}

	now := s.opts.Now().UTC()
	link, err := s.links.ResolveActiveLink(r.Context(), id, now)
	switch {
	case errors.Is(err, store.ErrNotFound):
		http.NotFound(w, r)
		return
	case errors.Is(err, store.ErrLinkRevoked):
		http.Error(w, "link revoked", http.StatusGone)
		return
	case errors.Is(err, store.ErrLinkExpired):
		http.Error(w, "link expired", http.StatusGone)
		return
	case err != nil:
		s.log.Error("link lookup failed", "err", err)
		http.Error(w, "internal error", http.StatusInternalServerError)
		return
	}

	if reqExt != "" && link.FileExt != "" && !strings.EqualFold(reqExt, link.FileExt) {
		http.NotFound(w, r)
		return
	}

	file := link.MediaFile()
	if file.Size <= 0 {
		http.NotFound(w, r)
		return
	}

	cacheControl := "private, no-store"
	if edgeSec := s.controls.EdgeCacheSeconds(); edgeSec > 0 {
		ttl := edgeSec
		if link.ExpiresAt != nil {
			rem := int(link.ExpiresAt.Sub(now).Seconds())
			if rem < ttl {
				ttl = rem
			}
		}
		if ttl > 0 {
			cacheControl = fmt.Sprintf("public, max-age=%d, s-maxage=%d", ttl, ttl)
		}
	}

	ServeMedia(w, r, s.engine, s.controls, file, cacheControl, s.opts.Now)
}

// ServeMedia serves verified video metadata and byte ranges from engine with live metrics,
// concurrent-viewer caps, first-block pre-check, and low-RAM streaming.
func ServeMedia(w http.ResponseWriter, r *http.Request, engine *Engine, controls *RuntimeControls, file media.File, cacheControl string, nowFn func() time.Time) {
	if file.Size <= 0 {
		http.NotFound(w, r)
		return
	}
	if controls == nil {
		controls = NewRuntimeControls(0, 0, 0)
	}
	if nowFn == nil {
		nowFn = time.Now
	}

	rangeHeader := r.Header.Get("Range")
	firstByte, validRange := ValidateRangeHeader(rangeHeader, file.Size)
	if !validRange {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", file.Size))
		http.Error(w, "range not satisfiable", http.StatusRequestedRangeNotSatisfiable)
		return
	}

	if r.Method == http.MethodGet {
		if !controls.tryAcquireStream() {
			w.Header().Set("Retry-After", "5")
			http.Error(w, "server busy", http.StatusServiceUnavailable)
			return
		}
		defer controls.releaseStream()

		// Fetch the first required block before writing headers on GET so upstream
		// failures return a clean HTTP status instead of a truncated 200/206.
		if _, err := engine.Block(r.Context(), file, firstByte/media.BlockSize); err != nil {
			if r.Context().Err() != nil {
				return
			}
			if errors.Is(err, tgpool.ErrMessageGone) {
				http.Error(w, "video no longer available", http.StatusNotFound)
				return
			}
			controls.addUpstreamError()
			if engine.log != nil {
				engine.log.Error("cannot read block from upstream", "channel", file.ChannelID, "message", file.MessageID, "err", err)
			}
			http.Error(w, "cannot read from upstream", http.StatusBadGateway)
			return
		}
	}

	if cacheControl == "" {
		cacheControl = "private, no-store"
	}
	contentType := media.NormalizeVideoMIME(file.MIME, file.FileName)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("ETag", fmt.Sprintf(`"%d-%d"`, file.DocID, file.Size))
	w.Header().Set("Content-Disposition", contentDispositionInline(file.FileName))
	w.Header().Set("Cache-Control", cacheControl)
	w.Header().Set("X-Accel-Buffering", "no")

	rdr := newReader(r.Context(), engine, file, controls.Readahead())
	defer rdr.Close()
	cw := &countingResponseWriter{w: w, metrics: &controls.metrics, nowFn: nowFn}
	http.ServeContent(cw, r, "", file.Date, rdr)
}

// ParseStreamToken validates a stream link token (with optional video extension) and returns id and extension.
func ParseStreamToken(raw string) (id string, ext string, ok bool) {
	if raw == "" || strings.ContainsAny(raw, "/\\ \t\r\n") {
		return "", "", false
	}
	id = raw
	if dot := strings.LastIndexByte(raw, '.'); dot >= 0 {
		id = raw[:dot]
		ext = strings.ToLower(raw[dot:])
		if !media.IsVideoExtension(ext) {
			return "", "", false
		}
	}
	if len(id) < 16 || len(id) > 128 {
		return "", "", false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		isAlphaNum := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
		if !isAlphaNum && c != '-' && c != '_' {
			return "", "", false
		}
	}
	return id, ext, true
}

// ValidateRangeHeader strictly validates an HTTP Range header against file size.
// Returns (firstByteOffset, true) for empty or valid satisfiable byte ranges, and
// (0, false) for malformed, inverted, or unsatisfiable ranges (which must yield 416).
func ValidateRangeHeader(header string, size int64) (int64, bool) {
	if size <= 0 {
		return 0, false
	}
	if strings.TrimSpace(header) == "" {
		return 0, true
	}
	specList, ok := strings.CutPrefix(strings.TrimSpace(header), "bytes=")
	if !ok || strings.TrimSpace(specList) == "" {
		return 0, false
	}
	parts := strings.Split(specList, ",")
	var firstStart int64
	hasFirst := false
	for _, rawPart := range parts {
		part := strings.TrimSpace(rawPart)
		startStr, endStr, found := strings.Cut(part, "-")
		if !found {
			return 0, false
		}
		startStr = strings.TrimSpace(startStr)
		endStr = strings.TrimSpace(endStr)
		if startStr == "" && endStr == "" {
			return 0, false
		}
		var start int64
		if startStr == "" {
			// Suffix range: bytes=-N
			suffix, err := strconv.ParseInt(endStr, 10, 64)
			if err != nil || suffix <= 0 {
				return 0, false
			}
			if suffix >= size {
				start = 0
			} else {
				start = size - suffix
			}
		} else {
			s, err := strconv.ParseInt(startStr, 10, 64)
			if err != nil || s < 0 || s >= size {
				return 0, false
			}
			if endStr != "" {
				e, err := strconv.ParseInt(endStr, 10, 64)
				if err != nil || e < s {
					return 0, false
				}
			}
			start = s
		}
		if !hasFirst {
			firstStart = start
			hasFirst = true
		}
	}
	return firstStart, hasFirst
}

func contentDispositionInline(fileName string) string {
	clean := strings.TrimSpace(fileName)
	if clean == "" {
		clean = "video.mp4"
	}
	var ascii strings.Builder
	for _, r := range clean {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9',
			r == '.', r == '-', r == '_', r == ' ':
			ascii.WriteRune(r)
		default:
			ascii.WriteByte('_')
		}
	}
	fallback := strings.TrimSpace(ascii.String())
	if fallback == "" {
		fallback = "video.mp4"
	}
	escaped := url.PathEscape(clean)
	return fmt.Sprintf(`inline; filename="%s"; filename*=UTF-8''%s`, fallback, escaped)
}
