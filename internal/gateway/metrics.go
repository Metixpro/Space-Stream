package gateway

import (
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// MetricsSnapshot holds live point-in-time gateway streaming telemetry.
type MetricsSnapshot struct {
	ActiveStreams  int64
	PeakStreams    int64
	TotalRequests  int64
	RejectedLimit  int64
	UpstreamErrors int64
	BytesServed    int64
	BytesPerSec    float64
}

type rateBucket struct {
	sec   int64
	bytes int64
}

type Metrics struct {
	active         atomic.Int64
	peak           atomic.Int64
	total          atomic.Int64
	rejected       atomic.Int64
	upstreamErrors atomic.Int64
	bytesServed    atomic.Int64

	rateMu  sync.Mutex
	buckets [5]rateBucket
}

func (m *Metrics) updatePeak(cur int64) {
	for {
		old := m.peak.Load()
		if cur <= old || m.peak.CompareAndSwap(old, cur) {
			return
		}
	}
}

func (m *Metrics) recordBytes(n int64, now time.Time) {
	if n <= 0 {
		return
	}
	m.bytesServed.Add(n)
	sec := now.Unix()
	idx := int(sec % int64(len(m.buckets)))
	if idx < 0 {
		idx += len(m.buckets)
	}

	m.rateMu.Lock()
	if m.buckets[idx].sec != sec {
		m.buckets[idx].sec = sec
		m.buckets[idx].bytes = n
	} else {
		m.buckets[idx].bytes += n
	}
	m.rateMu.Unlock()
}

func (m *Metrics) snapshotAt(now time.Time) MetricsSnapshot {
	nowSec := now.Unix()
	cutoff := nowSec - int64(len(m.buckets)-1)

	var (
		total  int64
		minSec int64
		hasMin bool
	)
	m.rateMu.Lock()
	for _, b := range m.buckets {
		if b.bytes > 0 && b.sec >= cutoff && b.sec <= nowSec {
			total += b.bytes
			if !hasMin || b.sec < minSec {
				minSec = b.sec
				hasMin = true
			}
		}
	}
	m.rateMu.Unlock()

	var bps float64
	if hasMin && total > 0 {
		span := float64(nowSec - minSec + 1)
		if span < 1 {
			span = 1
		}
		bps = float64(total) / span
	}

	return MetricsSnapshot{
		ActiveStreams:  m.active.Load(),
		PeakStreams:    m.peak.Load(),
		TotalRequests:  m.total.Load(),
		RejectedLimit:  m.rejected.Load(),
		UpstreamErrors: m.upstreamErrors.Load(),
		BytesServed:    m.bytesServed.Load(),
		BytesPerSec:    bps,
	}
}

// RuntimeControls stores atomically updated gateway tuning knobs and live streaming metrics.
type RuntimeControls struct {
	readahead      atomic.Int64
	edgeCacheSec   atomic.Int64
	maxActiveCount atomic.Int64
	metrics        Metrics
}

// NewRuntimeControls initializes runtime gateway controls.
func NewRuntimeControls(readahead, edgeCacheSec, maxActiveStreams int) *RuntimeControls {
	c := &RuntimeControls{}
	c.SetReadahead(readahead)
	c.SetEdgeCacheSeconds(edgeCacheSec)
	c.SetMaxActiveStreams(maxActiveStreams)
	return c
}

// Readahead returns the number of sequential prefetch blocks.
func (c *RuntimeControls) Readahead() int {
	return int(c.readahead.Load())
}

// SetReadahead updates sequential prefetch blocks (clamped to >= 0).
func (c *RuntimeControls) SetReadahead(n int) {
	if n < 0 {
		n = 0
	}
	c.readahead.Store(int64(n))
}

// EdgeCacheSeconds returns the Cache-Control public max-age in seconds (0 disables public edge caching).
func (c *RuntimeControls) EdgeCacheSeconds() int {
	return int(c.edgeCacheSec.Load())
}

// SetEdgeCacheSeconds updates the Cache-Control public max-age in seconds.
func (c *RuntimeControls) SetEdgeCacheSeconds(sec int) {
	if sec < 0 {
		sec = 0
	}
	if sec > 86400 {
		sec = 86400
	}
	c.edgeCacheSec.Store(int64(sec))
}

// MaxActiveStreams returns the maximum concurrent HTTP GET stream limit (0 = unlimited).
func (c *RuntimeControls) MaxActiveStreams() int {
	return int(c.maxActiveCount.Load())
}

// SetMaxActiveStreams updates the maximum concurrent HTTP GET stream limit (0 = unlimited).
func (c *RuntimeControls) SetMaxActiveStreams(n int) {
	if n < 0 {
		n = 0
	}
	c.maxActiveCount.Store(int64(n))
}

// Metrics returns a live telemetry snapshot.
func (c *RuntimeControls) Metrics() MetricsSnapshot {
	return c.metrics.snapshotAt(time.Now())
}

func (c *RuntimeControls) tryAcquireStream() bool {
	limit := c.maxActiveCount.Load()
	for {
		cur := c.metrics.active.Load()
		if limit > 0 && cur >= limit {
			c.metrics.rejected.Add(1)
			return false
		}
		if c.metrics.active.CompareAndSwap(cur, cur+1) {
			c.metrics.updatePeak(cur + 1)
			c.metrics.total.Add(1)
			return true
		}
	}
}

func (c *RuntimeControls) releaseStream() {
	c.metrics.active.Add(-1)
}

func (c *RuntimeControls) addUpstreamError() {
	c.metrics.upstreamErrors.Add(1)
}

type countingResponseWriter struct {
	w       http.ResponseWriter
	metrics *Metrics
	nowFn   func() time.Time
}

func (cw *countingResponseWriter) Header() http.Header {
	return cw.w.Header()
}

func (cw *countingResponseWriter) WriteHeader(code int) {
	cw.w.WriteHeader(code)
}

func (cw *countingResponseWriter) Write(p []byte) (int, error) {
	n, err := cw.w.Write(p)
	if n > 0 {
		now := time.Now()
		if cw.nowFn != nil {
			now = cw.nowFn()
		}
		cw.metrics.recordBytes(int64(n), now)
	}
	return n, err
}

func (cw *countingResponseWriter) Flush() {
	if f, ok := cw.w.(http.Flusher); ok {
		f.Flush()
	}
}

func (cw *countingResponseWriter) Unwrap() http.ResponseWriter {
	return cw.w
}
