// Package tgpool spreads MTProto file block reads and message lookups over a pool of stream bots.
//
// Derived from github.com/Aryan-mor/jellyfin-telegram (GPL-3.0) and modified for
// Space Stream Bot (2026-12-06).
package tgpool

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/gotd/td/tgerr"

	"space-stream-bot/internal/config"
	"space-stream-bot/internal/media"
)

const (
	maxAttempts      = 6
	accessBenchTime  = 5 * time.Minute
	acquirePollDelay = 25 * time.Millisecond
	floodMargin      = time.Second
)

var (
	// botReadGap spaces consecutive block reads on the same bot slightly to reduce flood waits.
	botReadGap = 150 * time.Millisecond
	// lookupGap spaces channels.getMessages lookups per bot.
	lookupGap = 500 * time.Millisecond
)

var (
	// ErrMessageGone means the message was deleted or no longer holds the expected document.
	ErrMessageGone = errors.New("message no longer holds this video")
	// ErrChannelAccess means stream bot(s) cannot access the private channel (not an admin/member).
	ErrChannelAccess = errors.New("stream bot cannot access this private channel")
	// ErrNoBotsReady means no stream bot is currently connected to Telegram.
	ErrNoBotsReady = errors.New("no stream bot is connected")
	// ErrMessageNotFound means the requested message ID does not exist in the channel.
	ErrMessageNotFound = errors.New("message not found or deleted")
	// ErrBotAlreadyExists means a stream bot with the same numeric ID is already active in the pool.
	ErrBotAlreadyExists = errors.New("stream bot is already in the pool")
	// ErrBotNotFound means no stream bot with that ID exists in the pool.
	ErrBotNotFound = errors.New("stream bot not found")
	// ErrBotProtected means a primary stream bot configured in config.env cannot be removed at runtime.
	ErrBotProtected = errors.New("config stream bots cannot be removed at runtime")
	// ErrBotConnectFailed means the new stream bot failed to authorize/connect to Telegram.
	ErrBotConnectFailed = errors.New("stream bot failed to connect to telegram")
)

// BotStatus describes one stream bot connection.
type BotStatus struct {
	ID       int64
	Username string
	Ready    bool
	Dynamic  bool
	Err      error
}

// BotChannelCheck reports whether a single stream bot can currently read channelID.
type BotChannelCheck struct {
	ID         int64
	Username   string
	Ready      bool
	Dynamic    bool
	Accessible bool
	Err        error
}

// ChannelVerifyResult summarizes a live verification of channel + sample message access.
type ChannelVerifyResult struct {
	ChannelID      int64
	ChannelTitle   string
	Message        media.Message
	ReadyBots      int
	AccessibleBots int
}

// BotStats tracks per-bot runtime counters.
type BotStats struct {
	ID            int64
	Calls         int64
	Reads         int64
	ReadBytes     int64
	Lookups       int64
	Failures      int64
	Floods        int64
	LastUnix      int64
	WaitUntilUnix int64
	Running       int
}

// worker abstracts one MTProto bot connection so unit tests can mock Telegram deterministically.
type worker interface {
	settled() <-chan struct{}
	status() BotStatus
	getBlock(ctx context.Context, channelID int64, messageID int, docID, offset int64, limit int) ([]byte, error)
	inspectMessage(ctx context.Context, channelID int64, messageID int) (media.Message, error)
	uploadVideo(ctx context.Context, channelID int64, filePath, fileName, mime, caption string) (media.File, error)
	checkChannel(ctx context.Context, channelID int64) (string, error)
	checkChannelMessage(ctx context.Context, channelID int64, messageID int) (title string, msg media.Message, err error)
	invalidate(channelID int64, messageID int)
}

type slotSpec struct {
	id      int64
	w       worker
	dynamic bool
	runFn   func(context.Context)
}

type slot struct {
	id         int64
	w          worker
	dynamic    bool
	runFn      func(context.Context)
	cancel     context.CancelFunc
	inflight   int
	floodUntil time.Time
	benchUntil time.Time
	chanBench  map[int64]time.Time
	gapUntil   time.Time
	calls      int64
	reads      int64
	readBytes  int64
	lookups    int64
	failures   int64
	floods     int64
	lastUnix   int64
}

// Pool schedules MTProto reads and inspections across all configured stream bots.
type Pool struct {
	mu            sync.Mutex
	slots         []*slot
	concurrency   int
	next          int
	log           *slog.Logger
	runCtx        context.Context
	sessionDir    string
	workerFactory func(token string) (worker, func(context.Context), error)
}

func newPool(workers []worker, concurrency int, log *slog.Logger) *Pool {
	specs := make([]slotSpec, 0, len(workers))
	for _, w := range workers {
		specs = append(specs, slotSpec{id: w.status().ID, w: w})
	}
	return newPoolWithSpecs(specs, concurrency, log)
}

func newPoolWithSpecs(specs []slotSpec, concurrency int, log *slog.Logger) *Pool {
	if concurrency < 1 {
		concurrency = 1
	}
	if log == nil {
		log = slog.Default()
	}
	p := &Pool{concurrency: concurrency, log: log}
	for _, sp := range specs {
		id := sp.id
		if id == 0 && sp.w != nil {
			id = sp.w.status().ID
		}
		p.slots = append(p.slots, &slot{
			id:        id,
			w:         sp.w,
			dynamic:   sp.dynamic,
			runFn:     sp.runFn,
			chanBench: map[int64]time.Time{},
		})
	}
	return p
}

// Start connects all stream bots asynchronously.
func (p *Pool) Start(ctx context.Context) {
	p.mu.Lock()
	p.runCtx = ctx
	type launch struct {
		runFn  func(context.Context)
		botCtx context.Context
	}
	var jobs []launch
	for _, s := range p.slots {
		if s.runFn != nil && s.cancel == nil {
			bctx, cancel := context.WithCancel(ctx)
			s.cancel = cancel
			jobs = append(jobs, launch{runFn: s.runFn, botCtx: bctx})
		}
	}
	p.mu.Unlock()

	if len(jobs) == 0 {
		return
	}
	go func() {
		for i, job := range jobs {
			go job.runFn(job.botCtx)
			if i+1 < len(jobs) {
				select {
				case <-time.After(startStagger):
				case <-ctx.Done():
					return
				}
			}
		}
	}()
}

// WaitSettled blocks until every bot has either connected or failed its initial connection, or ctx ends.
func (p *Pool) WaitSettled(ctx context.Context) {
	for _, s := range p.snapshotSlots() {
		select {
		case <-s.w.settled():
		case <-ctx.Done():
			return
		}
	}
}

func (p *Pool) snapshotSlots() []*slot {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]*slot, len(p.slots))
	copy(out, p.slots)
	return out
}

// Statuses returns the current state of every stream bot.
func (p *Pool) Statuses() []BotStatus {
	slots := p.snapshotSlots()
	out := make([]BotStatus, 0, len(slots))
	for _, s := range slots {
		st := s.w.status()
		st.Dynamic = s.dynamic
		out = append(out, st)
	}
	return out
}

// ReadyCount returns how many stream bots are connected and ready.
func (p *Pool) ReadyCount() int {
	n := 0
	for _, s := range p.snapshotSlots() {
		if s.w.status().Ready {
			n++
		}
	}
	return n
}

// Concurrency returns the per-bot concurrent read limit.
func (p *Pool) Concurrency() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.concurrency
}

// SetConcurrency updates the per-bot concurrent read limit (1..16) at runtime.
func (p *Pool) SetConcurrency(n int) error {
	if n < 1 || n > 16 {
		return errors.New("concurrency must be between 1 and 16")
	}
	p.mu.Lock()
	p.concurrency = n
	p.mu.Unlock()
	return nil
}

// AddBot verifies, connects, and appends a stream bot to the live pool.
// If the bot fails to connect within ctx, it is shut down cleanly and never added to the pool.
func (p *Pool) AddBot(ctx context.Context, token string, dynamic bool) (BotStatus, error) {
	id, err := config.BotID(token)
	if err != nil {
		return BotStatus{}, err
	}

	p.mu.Lock()
	for _, s := range p.slots {
		if s.id == id || s.w.status().ID == id {
			p.mu.Unlock()
			return BotStatus{}, ErrBotAlreadyExists
		}
	}
	factory := p.workerFactory
	baseCtx := p.runCtx
	sessionDir := p.sessionDir
	p.mu.Unlock()

	if factory == nil {
		return BotStatus{}, errors.New("pool worker factory not configured")
	}
	if baseCtx == nil {
		baseCtx = context.Background()
	}

	w, runFn, err := factory(token)
	if err != nil {
		return BotStatus{}, errors.New(config.RedactSecrets(err.Error(), token))
	}

	botCtx, botCancel := context.WithCancel(baseCtx)
	if runFn != nil {
		go runFn(botCtx)
	}

	select {
	case <-w.settled():
	case <-ctx.Done():
		botCancel()
		return BotStatus{}, ctx.Err()
	}

	st := w.status()
	st.Dynamic = dynamic
	if !st.Ready {
		botCancel()
		if sessionDir != "" {
			_ = os.Remove(filepath.Join(sessionDir, strconv.FormatInt(id, 10)+".json"))
		}
		if st.Err != nil {
			clean := config.RedactSecrets(st.Err.Error(), token)
			st.Err = errors.New(clean)
			return st, fmt.Errorf("%w: %s", ErrBotConnectFailed, clean)
		}
		return st, ErrBotConnectFailed
	}

	p.mu.Lock()
	for _, s := range p.slots {
		if s.id == id || s.w.status().ID == id {
			p.mu.Unlock()
			botCancel()
			return BotStatus{}, ErrBotAlreadyExists
		}
	}
	p.slots = append(p.slots, &slot{
		id:        id,
		w:         w,
		dynamic:   dynamic,
		runFn:     runFn,
		cancel:    botCancel,
		chanBench: map[int64]time.Time{},
	})
	p.mu.Unlock()
	return st, nil
}

// RemoveBot stops a dynamically added stream bot and removes it from the pool.
// Primary bots defined in server configuration are protected and return ErrBotProtected.
func (p *Pool) RemoveBot(botID int64) error {
	p.mu.Lock()
	idx := -1
	for i, s := range p.slots {
		if s.id == botID || s.w.status().ID == botID {
			idx = i
			break
		}
	}
	if idx < 0 {
		p.mu.Unlock()
		return ErrBotNotFound
	}
	s := p.slots[idx]
	if !s.dynamic {
		p.mu.Unlock()
		return ErrBotProtected
	}
	cancel := s.cancel
	sessionDir := p.sessionDir
	p.slots = append(p.slots[:idx], p.slots[idx+1:]...)
	if p.next >= len(p.slots) {
		p.next = 0
	}
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if sessionDir != "" {
		_ = os.Remove(filepath.Join(sessionDir, strconv.FormatInt(botID, 10)+".json"))
	}
	return nil
}

// CheckChannelAccess probes channelID across every bot in the pool without caching failures.
func (p *Pool) CheckChannelAccess(ctx context.Context, channelID int64) ([]BotChannelCheck, error) {
	if channelID <= 0 {
		return nil, errors.New("channel ID is required")
	}
	p.clearChannelBench(channelID)

	slots := p.snapshotSlots()
	out := make([]BotChannelCheck, 0, len(slots))
	for _, s := range slots {
		st := s.w.status()
		chk := BotChannelCheck{
			ID:       st.ID,
			Username: st.Username,
			Ready:    st.Ready,
			Dynamic:  s.dynamic,
			Err:      st.Err,
		}
		if st.Ready {
			_, err := s.w.checkChannel(ctx, channelID)
			if err != nil {
				if ctx.Err() != nil {
					return out, ctx.Err()
				}
				chk.Err = err
				if errors.Is(err, ErrChannelAccess) || isChannelAccessTGError(err) {
					p.benchChannel(s, channelID, accessBenchTime)
				}
			} else {
				chk.Accessible = true
				chk.Err = nil
			}
		}
		out = append(out, chk)
	}
	return out, nil
}

// Stats returns per-bot counters.
func (p *Pool) Stats() []BotStats {
	p.mu.Lock()
	defer p.mu.Unlock()
	now := time.Now()
	out := make([]BotStats, 0, len(p.slots))
	for _, s := range p.slots {
		var wait time.Time
		if s.floodUntil.After(wait) {
			wait = s.floodUntil
		}
		if s.benchUntil.After(wait) {
			wait = s.benchUntil
		}
		st := BotStats{
			ID:        s.w.status().ID,
			Calls:     s.calls,
			Reads:     s.reads,
			ReadBytes: s.readBytes,
			Lookups:   s.lookups,
			Failures:  s.failures,
			Floods:    s.floods,
			LastUnix:  s.lastUnix,
			Running:   s.inflight,
		}
		if wait.After(now) {
			st.WaitUntilUnix = wait.Unix()
		}
		out = append(out, st)
	}
	return out
}

// VerifyChannelAndMessage checks real channel access and reads a sample message across connected bots.
// Clears prior channel access benches first so newly promoted admin bots work immediately.
func (p *Pool) VerifyChannelAndMessage(ctx context.Context, channelID int64, sampleMessageID int) (ChannelVerifyResult, error) {
	p.clearChannelBench(channelID)

	res := ChannelVerifyResult{ChannelID: channelID}
	var (
		gotMsg   bool
		lastErr  error
		hasReady bool
	)
	for _, s := range p.snapshotSlots() {
		if !s.w.status().Ready {
			continue
		}
		hasReady = true
		res.ReadyBots++
		title, msg, err := s.w.checkChannelMessage(ctx, channelID, sampleMessageID)
		if err != nil {
			if ctx.Err() != nil {
				return res, ctx.Err()
			}
			lastErr = err
			if errors.Is(err, ErrChannelAccess) || isChannelAccessTGError(err) {
				p.benchChannel(s, channelID, accessBenchTime)
			}
			continue
		}
		res.AccessibleBots++
		if res.ChannelTitle == "" {
			res.ChannelTitle = title
		}
		if !gotMsg {
			res.Message = msg
			gotMsg = true
		}
	}
	if !hasReady {
		return res, ErrNoBotsReady
	}
	if res.AccessibleBots == 0 {
		if lastErr != nil {
			return res, lastErr
		}
		return res, ErrChannelAccess
	}
	if !res.Message.Exists {
		return res, fmt.Errorf("%w: message %d", ErrMessageNotFound, sampleMessageID)
	}
	return res, nil
}

// InspectMessage reads one message from channelID via MTProto and checks whether it is a valid video.
func (p *Pool) InspectMessage(ctx context.Context, channelID int64, messageID int) (media.Message, error) {
	var out media.Message
	err := p.call(ctx, channelID, messageID, false, func(w worker) error {
		var err error
		out, err = w.inspectMessage(ctx, channelID, messageID)
		return err
	})
	return out, err
}

// FetchBlock returns one 1 MiB-aligned block of a document in channelID. Only the last block may be short.
func (p *Pool) FetchBlock(ctx context.Context, channelID int64, messageID int, docID, block, size int64) ([]byte, error) {
	offset := block * media.BlockSize
	want := min(media.BlockSize, size-offset)
	if want <= 0 {
		return nil, fmt.Errorf("block %d is past the end of a %d byte file", block, size)
	}
	buf := make([]byte, 0, want)
	for int64(len(buf)) < want {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		off := offset + int64(len(buf))
		limit := int(media.BlockSize - off%media.BlockSize)
		var data []byte
		err := p.call(ctx, channelID, messageID, true, func(w worker) error {
			var err error
			data, err = w.getBlock(ctx, channelID, messageID, docID, off, limit)
			if err == nil {
				p.addBytes(w, len(data))
			}
			return err
		})
		if err != nil {
			return nil, err
		}
		if len(data) == 0 {
			return nil, fmt.Errorf("telegram returned no data at offset %d of message %d", off, messageID)
		}
		buf = append(buf, data...)
	}
	return buf[:want], nil
}

func (p *Pool) call(ctx context.Context, channelID int64, messageID int, isRead bool, fn func(worker) error) error {
	gap := lookupGap
	if isRead {
		gap = botReadGap
	}
	var lastErr error
	channelAccessDenied := 0
	for attempt := 0; attempt < maxAttempts; {
		if err := ctx.Err(); err != nil {
			return err
		}
		s, err := p.acquire(ctx, channelID)
		if err != nil {
			if lastErr != nil {
				return fmt.Errorf("%w (last error: %v)", err, lastErr)
			}
			return err
		}
		err = fn(s.w)
		p.finish(s, err, isRead, gap)
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if errors.Is(err, ErrMessageGone) {
			return err
		}
		lastErr = err

		if _, ok := tgerr.AsFloodWait(err); ok {
			continue
		}
		switch {
		case tgerr.Is(err, "FILE_REFERENCE_EXPIRED", "FILE_REFERENCE_INVALID", "FILE_ID_INVALID"):
			s.w.invalidate(channelID, messageID)
			attempt++
		case errors.Is(err, ErrChannelAccess) || isChannelAccessTGError(err):
			s.w.invalidate(channelID, 0)
			p.benchChannel(s, channelID, accessBenchTime)
			channelAccessDenied++
			p.log.Warn("stream bot cannot access channel, benching for this channel", "bot", s.w.status().ID, "channel", channelID, "err", err)
			if channelAccessDenied >= p.readyOrSlotCount() {
				return fmt.Errorf("%w: %v", ErrChannelAccess, err)
			}
		case tgerr.Is(err, "AUTH_KEY_UNREGISTERED", "USER_DEACTIVATED"):
			p.benchGlobal(s, accessBenchTime)
			p.log.Warn("stream bot auth lost, benching", "bot", s.w.status().ID, "err", err)
			attempt++
		default:
			attempt++
			backoff := time.Duration(attempt) * 200 * time.Millisecond
			timer := time.NewTimer(backoff)
			select {
			case <-timer.C:
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			}
		}
	}
	return fmt.Errorf("gave up after %d attempts: %w", maxAttempts, lastErr)
}

func (p *Pool) readyOrSlotCount() int {
	ready := p.ReadyCount()
	if ready > 0 {
		return ready
	}
	p.mu.Lock()
	n := len(p.slots)
	p.mu.Unlock()
	return max(n, 1)
}

func (p *Pool) acquire(ctx context.Context, channelID int64) (*slot, error) {
	for {
		p.mu.Lock()
		empty := len(p.slots) == 0
		p.mu.Unlock()
		if empty {
			return nil, ErrNoBotsReady
		}
		now := time.Now()
		s, anyReady, allChanDenied := p.tryAcquire(now, channelID)
		if s != nil {
			return s, nil
		}
		if !anyReady {
			return nil, ErrNoBotsReady
		}
		if allChanDenied {
			return nil, ErrChannelAccess
		}
		timer := time.NewTimer(acquirePollDelay)
		select {
		case <-timer.C:
		case <-ctx.Done():
			timer.Stop()
			return nil, fmt.Errorf("no stream bot available: %w", ctx.Err())
		}
	}
}

func (p *Pool) tryAcquire(now time.Time, channelID int64) (best *slot, anyReady bool, allChanDenied bool) {
	p.mu.Lock()
	defer p.mu.Unlock()

	readyCount := 0
	deniedCount := 0
	bestIndex := 0
	for i := range p.slots {
		idx := (p.next + i) % len(p.slots)
		s := p.slots[idx]
		if !s.w.status().Ready {
			continue
		}
		readyCount++
		if channelID != 0 {
			if until, ok := s.chanBench[channelID]; ok && now.Before(until) {
				deniedCount++
				continue
			}
		}
		if s.inflight >= p.concurrency || now.Before(s.floodUntil) || now.Before(s.benchUntil) || now.Before(s.gapUntil) {
			continue
		}
		if best == nil || s.inflight < best.inflight {
			best, bestIndex = s, idx
		}
	}
	if readyCount == 0 {
		return nil, false, false
	}
	if deniedCount == readyCount {
		return nil, true, true
	}
	if best == nil {
		return nil, true, false
	}
	best.inflight++
	p.next = (bestIndex + 1) % len(p.slots)
	return best, true, false
}

func (p *Pool) finish(s *slot, err error, isRead bool, gap time.Duration) {
	p.mu.Lock()
	if s.inflight > 0 {
		s.inflight--
	}
	s.lastUnix = time.Now().Unix()
	if err == nil {
		s.calls++
		if isRead {
			s.reads++
		} else {
			s.lookups++
		}
		if gap > 0 {
			s.gapUntil = time.Now().Add(gap)
		}
	} else {
		if d, flood := tgerr.AsFloodWait(err); flood {
			s.floods++
			s.floodUntil = time.Now().Add(d + floodMargin)
			p.mu.Unlock()
			p.log.Warn("stream bot hit flood wait", "bot", s.w.status().ID, "wait", d)
			return
		}
		s.failures++
	}
	p.mu.Unlock()
}

func (p *Pool) addBytes(w worker, n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.slots {
		if s.w == w {
			s.readBytes += int64(n)
			return
		}
	}
}

func (p *Pool) benchGlobal(s *slot, d time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	s.benchUntil = time.Now().Add(d)
}

func (p *Pool) benchChannel(s *slot, channelID int64, d time.Duration) {
	if channelID == 0 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if s.chanBench == nil {
		s.chanBench = map[int64]time.Time{}
	}
	s.chanBench[channelID] = time.Now().Add(d)
}

func (p *Pool) clearChannelBench(channelID int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, s := range p.slots {
		delete(s.chanBench, channelID)
	}
}
