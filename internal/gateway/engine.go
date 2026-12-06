// Package gateway serves verified Telegram channel videos over HTTP with byte ranges,
// 1 MiB block caching, concurrent-reader deduplication, and immediate read cancellation
// when all players disconnect.
//
// Derived from github.com/Aryan-mor/jellyfin-telegram (GPL-3.0) and modified for
// Movra Stream Bot (2026-12-06).
package gateway

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"movra-stream-bot/internal/blockstore"
	"movra-stream-bot/internal/media"
)

const fetchTimeout = 2 * time.Minute

// BlockFetcher reads one 1 MiB block from Telegram MTProto.
type BlockFetcher interface {
	FetchBlock(ctx context.Context, channelID int64, messageID int, docID, block, size int64) ([]byte, error)
}

type blockKey struct {
	doc   int64
	block int64
}

type inFlightFetch struct {
	cancel  context.CancelFunc
	done    chan struct{}
	waiters int
	data    []byte
	err     error
}

// Engine combines the disk LRU cache with reference-counted shared Telegram block fetches.
// Concurrent readers requesting the same block share a single MTProto fetch; when the last
// reader waiting on an in-flight block disconnects, the MTProto fetch is cancelled immediately.
type Engine struct {
	store   *blockstore.Store
	fetcher BlockFetcher
	log     *slog.Logger

	mu       sync.Mutex
	inflight map[blockKey]*inFlightFetch
}

// NewEngine creates a streaming Engine backed by store and fetcher.
func NewEngine(store *blockstore.Store, fetcher BlockFetcher, log *slog.Logger) *Engine {
	if log == nil {
		log = slog.Default()
	}
	return &Engine{
		store:    store,
		fetcher:  fetcher,
		log:      log,
		inflight: map[blockKey]*inFlightFetch{},
	}
}

// ReadCachedAt serves a byte slice directly from the shared L1 RAM / lock-free Disk cache
// without holding the block mutex or allocating a full 1 MiB buffer per reader.
func (e *Engine) ReadCachedAt(ctx context.Context, f media.File, block int64, offset int64, p []byte) (int, bool, error) {
	if err := ctx.Err(); err != nil {
		return 0, false, err
	}
	return e.store.ReadAt(f.DocID, block, offset, p)
}

// Block returns one block from the disk/RAM cache or fetches it from Telegram.
func (e *Engine) Block(ctx context.Context, f media.File, block int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if data, ok := e.store.Get(f.DocID, block); ok {
		return data, nil
	}
	return e.fetch(ctx, f, block)
}

// fetch shares one MTProto fetch across concurrent callers for the same (doc, block),
// cancelling the upstream fetch immediately if all waiters leave before it completes.
func (e *Engine) fetch(ctx context.Context, f media.File, block int64) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	k := blockKey{doc: f.DocID, block: block}

	e.mu.Lock()
	if data, ok := e.store.Get(f.DocID, block); ok {
		e.mu.Unlock()
		return data, nil
	}
	flight, exists := e.inflight[k]
	if exists {
		flight.waiters++
	} else {
		fctx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
		flight = &inFlightFetch{
			cancel:  cancel,
			done:    make(chan struct{}),
			waiters: 1,
		}
		e.inflight[k] = flight
		go e.runFetch(fctx, k, flight, f, block)
	}
	e.mu.Unlock()

	select {
	case <-flight.done:
		return flight.data, flight.err
	case <-ctx.Done():
		e.mu.Lock()
		flight.waiters--
		if flight.waiters <= 0 {
			if e.inflight[k] == flight {
				delete(e.inflight, k)
			}
			flight.cancel()
		}
		e.mu.Unlock()
		return nil, ctx.Err()
	}
}

func (e *Engine) runFetch(fctx context.Context, k blockKey, flight *inFlightFetch, f media.File, block int64) {
	defer flight.cancel()
	data, err := e.fetcher.FetchBlock(fctx, f.ChannelID, f.MessageID, f.DocID, block, f.Size)
	if err == nil {
		if putErr := e.store.Put(f.DocID, block, data); putErr != nil {
			e.log.Warn("cannot cache video block", "message", f.MessageID, "block", block, "err", putErr)
		}
	}
	e.mu.Lock()
	flight.data = data
	flight.err = err
	if e.inflight[k] == flight {
		delete(e.inflight, k)
	}
	close(flight.done)
	e.mu.Unlock()
}

// prefetch starts a background read tied to ctx; if the caller disconnects and no other
// player needs the block, the prefetch cancels immediately.
func (e *Engine) prefetch(ctx context.Context, f media.File, block int64) {
	if ctx.Err() != nil || e.store.Has(f.DocID, block) {
		return
	}
	go func() {
		if _, err := e.fetch(ctx, f, block); err != nil && ctx.Err() == nil {
			e.log.Debug("prefetch failed", "message", f.MessageID, "block", block, "err", err)
		}
	}()
}
