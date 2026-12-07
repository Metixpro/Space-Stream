package relay

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"log/slog"
	stdmime "mime"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"space-stream-bot/internal/blockstore"
	"space-stream-bot/internal/config"
	"space-stream-bot/internal/gateway"
	"space-stream-bot/internal/media"
	"space-stream-bot/internal/tgpool"
)

const metaCacheMaxEntries = 10000

// Options configures an edge relay server instance.
type Options struct {
	Config   Config
	Cache    *blockstore.Store
	Controls *gateway.RuntimeControls
	Client   *http.Client
	Log      *slog.Logger
	Now      func() time.Time
}

type statusError struct {
	code int
	msg  string
}

func (e *statusError) Error() string {
	return fmt.Sprintf("origin HTTP %d: %s", e.code, e.msg)
}

// OriginFetcher reads 1 MiB byte-range blocks on demand from the foreign Origin server.
type OriginFetcher struct {
	originBase   string
	sharedSecret string
	http         *http.Client

	docMu      sync.RWMutex
	docToToken map[int64]string

	MetaCalls    atomic.Int64
	BlockFetches atomic.Int64
	OriginBytes  atomic.Int64
}

// NewOriginHTTPClient returns an HTTP client tuned for high-concurrency byte-range relay fetches.
func NewOriginHTTPClient(insecureSkipVerify bool) *http.Client {
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          512,
		MaxIdleConnsPerHost:   256,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 30 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		DisableCompression:    true,
	}
	if insecureSkipVerify {
		tr.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // explicit operator flag for self-signed Origin
	}
	return &http.Client{Transport: tr}
}

func (f *OriginFetcher) bindDocToken(docID int64, rawToken string) {
	f.docMu.Lock()
	if len(f.docToToken) >= metaCacheMaxEntries {
		clear(f.docToToken)
	}
	f.docToToken[docID] = rawToken
	f.docMu.Unlock()
}

// FetchBlock fetches one 1 MiB byte-range block from the upstream Origin gateway.
func (f *OriginFetcher) FetchBlock(ctx context.Context, _ int64, _ int, docID, block, size int64) ([]byte, error) {
	f.BlockFetches.Add(1)
	f.docMu.RLock()
	rawToken := f.docToToken[docID]
	f.docMu.RUnlock()
	if rawToken == "" {
		return nil, fmt.Errorf("missing origin stream token for doc %d", docID)
	}

	start := block * media.BlockSize
	want := min(media.BlockSize, size-start)
	if want <= 0 {
		return nil, fmt.Errorf("block %d is past end of %d byte file", block, size)
	}
	end := start + want - 1

	url := fmt.Sprintf("%s/stream/%s", f.originBase, rawToken)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", start, end))
	if f.sharedSecret != "" {
		req.Header.Set("X-Space-Relay-Key", f.sharedSecret)
	}

	resp, err := f.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusNotFound, http.StatusGone:
		return nil, tgpool.ErrMessageGone
	case http.StatusPartialContent, http.StatusOK:
	default:
		return nil, fmt.Errorf("origin returned HTTP %d for block %d", resp.StatusCode, block)
	}

	buf := make([]byte, want)
	if _, err := io.ReadFull(resp.Body, buf); err != nil {
		return nil, fmt.Errorf("read block %d from origin: %w", block, err)
	}
	f.OriginBytes.Add(want)
	return buf, nil
}

type cachedMeta struct {
	file         media.File
	cacheControl string
	expiresAt    time.Time
}

type metaFlight struct {
	done chan struct{}
	res  cachedMeta
	err  error
}

// Server serves cached/proxied HTTPS video streams from Origin and exposes HTTP health checks.
type Server struct {
	cfg      Config
	cache    *blockstore.Store
	fetcher  *OriginFetcher
	engine   *gateway.Engine
	controls *gateway.RuntimeControls
	log      *slog.Logger
	now      func() time.Time

	metaMu      sync.Mutex
	metaCache   map[string]cachedMeta
	metaFlights map[string]*metaFlight
}

// New builds a relay Server backed by cache and Origin URL in Options.Config.
func New(o Options) (*Server, error) {
	if o.Cache == nil {
		return nil, errors.New("relay blockstore cache is required")
	}
	log := o.Log
	if log == nil {
		log = slog.Default()
	}
	nowFn := o.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	client := o.Client
	if client == nil {
		client = NewOriginHTTPClient(o.Config.InsecureSkipVerify)
	}
	controls := o.Controls
	if controls == nil {
		controls = gateway.NewRuntimeControls(o.Config.ReadaheadBlocks, 0, o.Config.MaxActiveStreams)
	}
	fetcher := &OriginFetcher{
		originBase:   strings.TrimRight(o.Config.OriginURL, "/"),
		sharedSecret: o.Config.SharedSecret,
		http:         client,
		docToToken:   map[int64]string{},
	}
	engine := gateway.NewEngine(o.Cache, fetcher, log)
	return &Server{
		cfg:         o.Config,
		cache:       o.Cache,
		fetcher:     fetcher,
		engine:      engine,
		controls:    controls,
		log:         log,
		now:         nowFn,
		metaCache:   map[string]cachedMeta{},
		metaFlights: map[string]*metaFlight{},
	}, nil
}

// Fetcher returns the OriginFetcher for inspection and telemetry in tests/CLI.
func (s *Server) Fetcher() *OriginFetcher { return s.fetcher }

// Controls returns the RuntimeControls used by the relay gateway.
func (s *Server) Controls() *gateway.RuntimeControls { return s.controls }

// Handler returns the HTTP mux for /healthz and /stream/{token} (plus optional BasePath).
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /stream/{token}", s.stream)

	base := normalizeBasePath(s.cfg.BasePath)
	if base != "" {
		mux.HandleFunc("GET "+base+"/healthz", s.health)
		mux.HandleFunc("GET "+base+"/stream/{token}", s.stream)
	}
	return mux
}

// CheckOrigin checks that the configured Origin server responds with HTTP 200 or 204 on /healthz.
func (s *Server) CheckOrigin(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.fetcher.originBase+"/healthz", nil)
	if err != nil {
		return err
	}
	if s.fetcher.sharedSecret != "" {
		req.Header.Set("X-Space-Relay-Key", s.fetcher.sharedSecret)
	}
	resp, err := s.fetcher.http.Do(req)
	if err != nil {
		return errors.New(config.RedactSecrets(err.Error(), s.cfg.Secrets()...))
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent && resp.StatusCode != http.StatusOK {
		return fmt.Errorf("origin healthz returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("deep") == "1" {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := s.CheckOrigin(ctx); err != nil {
			s.log.Warn("relay deep origin health check failed", "err", err)
			http.Error(w, "origin unreachable", http.StatusBadGateway)
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) stream(w http.ResponseWriter, r *http.Request) {
	rawToken := r.PathValue("token")
	if _, _, ok := gateway.ParseStreamToken(rawToken); !ok {
		http.NotFound(w, r)
		return
	}

	meta, err := s.resolveMeta(r.Context(), rawToken)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		var se *statusError
		if errors.As(err, &se) {
			http.Error(w, se.msg, se.code)
			return
		}
		s.log.Error("relay origin metadata error", "err", config.RedactSecrets(err.Error(), s.cfg.Secrets()...))
		http.Error(w, "origin unreachable", http.StatusBadGateway)
		return
	}

	gateway.ServeMedia(w, r, s.engine, s.controls, meta.file, meta.cacheControl, s.now)
}

func (s *Server) resolveMeta(ctx context.Context, rawToken string) (cachedMeta, error) {
	now := s.now().UTC()
	s.metaMu.Lock()
	if cm, ok := s.metaCache[rawToken]; ok && now.Before(cm.expiresAt) {
		s.metaMu.Unlock()
		s.fetcher.bindDocToken(cm.file.DocID, rawToken)
		return cm, nil
	}
	if fl, ok := s.metaFlights[rawToken]; ok {
		s.metaMu.Unlock()
		select {
		case <-fl.done:
			return fl.res, fl.err
		case <-ctx.Done():
			return cachedMeta{}, ctx.Err()
		}
	}
	fl := &metaFlight{done: make(chan struct{})}
	s.metaFlights[rawToken] = fl
	s.metaMu.Unlock()

	fctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	out, fetchErr := s.fetchMetaFromOrigin(fctx, rawToken)
	cancel()

	s.metaMu.Lock()
	fl.res, fl.err = out, fetchErr
	delete(s.metaFlights, rawToken)
	close(fl.done)
	s.metaMu.Unlock()

	return out, fetchErr
}

func (s *Server) fetchMetaFromOrigin(ctx context.Context, rawToken string) (cachedMeta, error) {
	now := s.now().UTC()
	s.fetcher.MetaCalls.Add(1)
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, fmt.Sprintf("%s/stream/%s", s.fetcher.originBase, rawToken), nil)
	if err != nil {
		return cachedMeta{}, err
	}
	if s.fetcher.sharedSecret != "" {
		req.Header.Set("X-Space-Relay-Key", s.fetcher.sharedSecret)
	}

	resp, err := s.fetcher.http.Do(req)
	if err != nil {
		return cachedMeta{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone || resp.StatusCode == http.StatusForbidden {
			s.metaMu.Lock()
			delete(s.metaCache, rawToken)
			s.metaMu.Unlock()
		}
		switch resp.StatusCode {
		case http.StatusNotFound:
			return cachedMeta{}, &statusError{http.StatusNotFound, "not found"}
		case http.StatusGone:
			return cachedMeta{}, &statusError{http.StatusGone, "link expired or revoked"}
		case http.StatusForbidden:
			return cachedMeta{}, &statusError{http.StatusForbidden, "forbidden"}
		case http.StatusServiceUnavailable:
			return cachedMeta{}, &statusError{http.StatusServiceUnavailable, "origin busy"}
		default:
			return cachedMeta{}, &statusError{http.StatusBadGateway, fmt.Sprintf("origin returned HTTP %d", resp.StatusCode)}
		}
	}

	size := resp.ContentLength
	if rawCL := strings.TrimSpace(resp.Header.Get("Content-Length")); rawCL != "" {
		if parsed, perr := strconv.ParseInt(rawCL, 10, 64); perr == nil && parsed > 0 {
			size = parsed
		}
	}
	if size <= 0 {
		return cachedMeta{}, &statusError{http.StatusBadGateway, "invalid content length from origin"}
	}

	docID := parseETagDocID(resp.Header.Get("ETag"), rawToken)
	fileName := parseContentDispositionFileName(resp.Header.Get("Content-Disposition"), rawToken)
	normMIME := media.NormalizeVideoMIME(resp.Header.Get("Content-Type"), fileName)
	ext := media.VideoExtension(fileName, normMIME)
	if _, tokExt, ok := gateway.ParseStreamToken(rawToken); ok && tokExt != "" {
		ext = tokExt
	}
	modTime := now
	if lm := strings.TrimSpace(resp.Header.Get("Last-Modified")); lm != "" {
		if parsedTime, perr := http.ParseTime(lm); perr == nil {
			modTime = parsedTime.UTC()
		}
	}

	originCC := strings.TrimSpace(resp.Header.Get("Cache-Control"))
	ttlSec := s.cfg.MetaTTLSeconds
	if maxAge := parseCacheMaxAge(originCC); maxAge > 0 {
		ttlSec = min(maxAge, 3600)
	}
	if originCC == "" {
		originCC = "private, no-store"
	}

	out := cachedMeta{
		file: media.File{
			DocID:    docID,
			Size:     size,
			MIME:     normMIME,
			FileName: fileName,
			Ext:      ext,
			Date:     modTime,
		},
		cacheControl: originCC,
		expiresAt:    now.Add(time.Duration(ttlSec) * time.Second),
	}

	s.fetcher.bindDocToken(docID, rawToken)
	if ttlSec > 0 {
		s.metaMu.Lock()
		if len(s.metaCache) >= metaCacheMaxEntries {
			clear(s.metaCache)
		}
		s.metaCache[rawToken] = out
		s.metaMu.Unlock()
	}
	return out, nil
}

func parseETagDocID(etag, fallbackToken string) int64 {
	trimmed := strings.Trim(strings.TrimSpace(strings.TrimPrefix(etag, "W/")), `"`)
	if idx := strings.LastIndexByte(trimmed, '-'); idx > 0 {
		if id, err := strconv.ParseInt(trimmed[:idx], 10, 64); err == nil && id != 0 {
			return id
		}
	}
	h := fnv.New64a()
	_, _ = h.Write([]byte(fallbackToken))
	id := int64(h.Sum64() & 0x7fffffffffffffff)
	if id == 0 {
		return 1
	}
	return id
}

func parseContentDispositionFileName(cd, rawToken string) string {
	if cd != "" {
		if _, params, err := stdmime.ParseMediaType(cd); err == nil {
			if name := strings.TrimSpace(params["filename"]); name != "" {
				return name
			}
		}
	}
	if _, ext, ok := gateway.ParseStreamToken(rawToken); ok && ext != "" {
		return "video" + ext
	}
	return "video.mp4"
}

func parseCacheMaxAge(cc string) int {
	if cc == "" {
		return 0
	}
	lower := strings.ToLower(cc)
	if strings.Contains(lower, "no-store") || strings.Contains(lower, "private") {
		return 0
	}
	best := 0
	for _, part := range strings.Split(lower, ",") {
		part = strings.TrimSpace(part)
		for _, prefix := range []string{"s-maxage=", "max-age="} {
			if val, ok := strings.CutPrefix(part, prefix); ok {
				if sec, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && sec > best {
					best = sec
				}
			}
		}
	}
	return best
}
