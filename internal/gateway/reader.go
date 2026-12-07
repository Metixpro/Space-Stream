// Derived from github.com/Aryan-mor/jellyfin-telegram (GPL-3.0) and modified for
// Space Stream Bot (2026-12-06).
package gateway

import (
	"context"
	"errors"
	"io"

	"space-stream-bot/internal/media"
)

// sequentialBlocks is how many consecutive blocks a reader must consume before
// sequential read-ahead starts, keeping short probes and random seeks lean.
const sequentialBlocks = 2

// reader implements io.ReadSeeker over a Telegram channel video for http.ServeContent.
type reader struct {
	ctx       context.Context
	engine    *Engine
	file      media.File
	readahead int64

	pos      int64
	curBlock int64
	cur      []byte

	lastBlock int64
	streak    int
	aheadTo   int64
}

func newReader(ctx context.Context, e *Engine, f media.File, readahead int) *reader {
	return &reader{
		ctx:       ctx,
		engine:    e,
		file:      f,
		readahead: int64(readahead),
		curBlock:  -1,
		lastBlock: -2,
	}
}

// Close drops any retained block buffer reference immediately when streaming finishes.
func (r *reader) Close() {
	r.cur = nil
	r.curBlock = -1
}

func (r *reader) Seek(offset int64, whence int) (int64, error) {
	var next int64
	switch whence {
	case io.SeekStart:
		next = offset
	case io.SeekCurrent:
		next = r.pos + offset
	case io.SeekEnd:
		next = r.file.Size + offset
	default:
		return 0, errors.New("invalid whence")
	}
	if next < 0 {
		return 0, errors.New("negative position")
	}
	r.pos = next
	return next, nil
}

func (r *reader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	if len(p) == 0 {
		return 0, nil
	}
	if r.pos >= r.file.Size {
		return 0, io.EOF
	}
	block := r.pos / media.BlockSize
	offset := r.pos - block*media.BlockSize

	if block != r.curBlock {
		r.cur = nil
		r.curBlock = -1

		blockEnd := min(r.file.Size-block*media.BlockSize, media.BlockSize)
		if offset >= blockEnd {
			return 0, io.ErrUnexpectedEOF
		}
		want := p
		if int64(len(want)) > blockEnd-offset {
			want = want[:blockEnd-offset]
		}

		// Fast path: stream from shared L1 RAM / lock-free disk ReadAt without
		// retaining a 1 MiB per-connection buffer in memory.
		if n, ok, err := r.engine.ReadCachedAt(r.ctx, r.file, block, offset, want); ok {
			if err != nil && n == 0 {
				return 0, err
			}
			r.noteBlockOnce(block)
			r.pos += int64(n)
			return n, nil
		}

		data, err := r.engine.Block(r.ctx, r.file, block)
		if err != nil {
			return 0, err
		}
		r.cur, r.curBlock = data, block
		r.noteBlockOnce(block)
	}

	if offset >= int64(len(r.cur)) {
		return 0, io.ErrUnexpectedEOF
	}
	n := copy(p, r.cur[offset:])
	r.pos += int64(n)
	if offset+int64(n) >= int64(len(r.cur)) {
		r.cur = nil
		r.curBlock = -1
	}
	return n, nil
}

func (r *reader) noteBlockOnce(block int64) {
	if block == r.lastBlock {
		return
	}
	if block == r.lastBlock+1 {
		r.streak++
	} else {
		r.streak = 1
		r.aheadTo = block
	}
	r.lastBlock = block

	if r.readahead <= 0 || r.streak < sequentialBlocks || r.file.Size <= 0 {
		return
	}
	last := (r.file.Size - 1) / media.BlockSize
	for next := max(r.aheadTo, block) + 1; next <= min(block+r.readahead, last); next++ {
		r.engine.prefetch(r.ctx, r.file, next)
		r.aheadTo = next
	}
}
