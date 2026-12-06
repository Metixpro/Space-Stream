// Package tgpool manages MTProto stream bot connections for reading private Telegram
// channel messages and fetching 1 MiB video file blocks.
//
// Derived from github.com/Aryan-mor/jellyfin-telegram (GPL-3.0) and modified for
// Movra Stream Bot (2026-12-06).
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

	"github.com/gotd/td/session"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
	"github.com/gotd/td/tgerr"

	"movra-stream-bot/internal/config"
	"movra-stream-bot/internal/media"
)

const (
	startStagger = 150 * time.Millisecond
	restartDelay = 30 * time.Second
)

// Options configures a Telegram MTProto bot pool.
type Options struct {
	APIID         int
	APIHash       string
	Tokens        []string
	DynamicTokens []string
	Concurrency   int
	SessionDir    string
	Log           *slog.Logger
}

// New builds a pool with one MTProto connection per stream bot token.
// Bots connect independently of any specific channel so the owner can choose or
// switch the private channel inside the management bot at runtime.
func New(o Options) (*Pool, error) {
	if err := os.MkdirAll(o.SessionDir, 0o700); err != nil {
		return nil, err
	}
	seen := map[int64]bool{}
	var specs []slotSpec
	appendToken := func(token string, dynamic bool) error {
		b, err := newBotWorker(token, o)
		if err != nil {
			return err
		}
		if seen[b.id] {
			return nil
		}
		seen[b.id] = true
		specs = append(specs, slotSpec{
			id:      b.id,
			w:       b,
			dynamic: dynamic,
			runFn:   b.run,
		})
		return nil
	}
	for _, token := range o.Tokens {
		if err := appendToken(token, false); err != nil {
			return nil, err
		}
	}
	for _, token := range o.DynamicTokens {
		if err := appendToken(token, true); err != nil {
			return nil, err
		}
	}

	p := newPoolWithSpecs(specs, o.Concurrency, o.Log)
	p.sessionDir = o.SessionDir
	p.workerFactory = func(token string) (worker, func(context.Context), error) {
		b, err := newBotWorker(token, o)
		if err != nil {
			return nil, nil, err
		}
		return b, b.run, nil
	}
	return p, nil
}

func newBotWorker(token string, o Options) (*bot, error) {
	id, err := config.BotID(token)
	if err != nil {
		return nil, err
	}
	log := o.Log
	if log == nil {
		log = slog.Default()
	}
	return &bot{
		id:          id,
		token:       token,
		apiID:       o.APIID,
		apiHash:     o.APIHash,
		sessionPath: filepath.Join(o.SessionDir, strconv.FormatInt(id, 10)+".json"),
		channels:    map[int64]*tg.InputChannel{},
		locations:   map[locKey]location{},
		settledCh:   make(chan struct{}),
		log:         log.With("bot", id),
	}, nil
}

type locKey struct {
	channelID int64
	messageID int
}

type location struct {
	docID int64
	input *tg.InputDocumentFileLocation
	doc   *tg.Document
}

// bot is one MTProto stream-bot connection. File references belong to the bot that
// fetched them, so each bot caches and refreshes its own (channel, message) locations.
type bot struct {
	id          int64
	token       string
	apiID       int
	apiHash     string
	sessionPath string
	log         *slog.Logger

	mu          sync.RWMutex
	api         *tg.Client
	st          BotStatus
	channels    map[int64]*tg.InputChannel
	locations   map[locKey]location
	nextLookup  time.Time
	settledOnce sync.Once
	settledCh   chan struct{}
}

func (b *bot) settled() <-chan struct{} { return b.settledCh }

func (b *bot) status() BotStatus {
	b.mu.RLock()
	defer b.mu.RUnlock()
	st := b.st
	st.ID = b.id
	return st
}

func (b *bot) run(ctx context.Context) {
	for ctx.Err() == nil {
		err := b.connect(ctx)
		b.mu.Lock()
		b.st.Ready = false
		b.api = nil
		if err != nil && ctx.Err() == nil {
			b.st.Err = errors.New(config.RedactSecrets(err.Error(), b.token, b.apiHash))
		}
		b.mu.Unlock()
		b.settledOnce.Do(func() { close(b.settledCh) })
		if ctx.Err() != nil {
			return
		}
		if tgerr.Is(err, "ACCESS_TOKEN_INVALID", "ACCESS_TOKEN_EXPIRED", "API_ID_INVALID") {
			b.log.Error("stream bot stopped permanently due to invalid credentials", "err", config.RedactSecrets(err.Error(), b.token, b.apiHash))
			return
		}
		b.log.Warn("stream bot disconnected, retrying", "err", config.RedactSecrets(err.Error(), b.token, b.apiHash), "delay", restartDelay)
		select {
		case <-time.After(restartDelay):
		case <-ctx.Done():
			return
		}
	}
}

func (b *bot) connect(ctx context.Context) error {
	client := telegram.NewClient(b.apiID, b.apiHash, telegram.Options{
		NoUpdates:      true,
		SessionStorage: &session.FileStorage{Path: b.sessionPath},
	})
	return client.Run(ctx, func(ctx context.Context) error {
		st, err := client.Auth().Status(ctx)
		if err != nil {
			return fmt.Errorf("auth status: %w", err)
		}
		if !st.Authorized {
			if _, err := client.Auth().Bot(ctx, b.token); err != nil {
				return fmt.Errorf("bot login: %w", err)
			}
		}
		_ = os.Chmod(b.sessionPath, 0o600)
		self, err := client.Self(ctx)
		if err != nil {
			return fmt.Errorf("get self: %w", err)
		}
		api := client.API()
		b.mu.Lock()
		b.api = api
		b.channels = map[int64]*tg.InputChannel{}
		b.locations = map[locKey]location{}
		b.st = BotStatus{
			ID:       b.id,
			Username: self.Username,
			Ready:    true,
		}
		b.mu.Unlock()
		b.settledOnce.Do(func() { close(b.settledCh) })
		b.log.Info("stream bot connected", "username", self.Username)
		<-ctx.Done()
		return ctx.Err()
	})
}

func (b *bot) conn() (*tg.Client, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.api == nil || !b.st.Ready {
		return nil, errors.New("stream bot is not connected")
	}
	return b.api, nil
}

func (b *bot) invalidate(channelID int64, messageID int) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if messageID == 0 {
		delete(b.channels, channelID)
		for k := range b.locations {
			if k.channelID == channelID {
				delete(b.locations, k)
			}
		}
		return
	}
	delete(b.locations, locKey{channelID: channelID, messageID: messageID})
}

func (b *bot) paceLookup(ctx context.Context) error {
	return b.waitLookup(ctx, lookupGap)
}

func (b *bot) waitLookup(ctx context.Context, gap time.Duration) error {
	if gap <= 0 {
		return nil
	}
	b.mu.Lock()
	wait := time.Until(b.nextLookup)
	if wait < 0 {
		wait = 0
	}
	b.nextLookup = time.Now().Add(wait + gap)
	b.mu.Unlock()
	if wait == 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// resolveChannel finds a channel by bare MTProto ID. Bots that belong to a channel
// can resolve it with AccessHash 0.
func resolveChannel(ctx context.Context, api *tg.Client, id int64) (*tg.Channel, error) {
	res, err := api.ChannelsGetChannels(ctx, []tg.InputChannelClass{&tg.InputChannel{ChannelID: id}})
	if err != nil {
		if isChannelAccessTGError(err) {
			return nil, fmt.Errorf("%w: %v", ErrChannelAccess, err)
		}
		return nil, fmt.Errorf("channels.getChannels: %w", err)
	}
	for _, c := range res.GetChats() {
		if ch, ok := c.(*tg.Channel); ok && ch.ID == id {
			if ch.Left {
				return nil, fmt.Errorf("%w: bot is not a member of channel %d", ErrChannelAccess, id)
			}
			return ch, nil
		}
	}
	return nil, fmt.Errorf("%w: channel %d is not visible to this bot", ErrChannelAccess, id)
}

func (b *bot) inputFor(ctx context.Context, api *tg.Client, channelID int64) (*tg.InputChannel, error) {
	b.mu.RLock()
	if in, ok := b.channels[channelID]; ok {
		b.mu.RUnlock()
		return in, nil
	}
	b.mu.RUnlock()

	ch, err := resolveChannel(ctx, api, channelID)
	if err != nil {
		return nil, err
	}
	in := ch.AsInput()
	b.mu.Lock()
	if b.channels == nil {
		b.channels = map[int64]*tg.InputChannel{}
	}
	b.channels[channelID] = in
	b.mu.Unlock()
	return in, nil
}

func (b *bot) checkChannel(ctx context.Context, channelID int64) (string, error) {
	api, err := b.conn()
	if err != nil {
		return "", err
	}
	ch, err := resolveChannel(ctx, api, channelID)
	if err != nil {
		return "", err
	}
	in := ch.AsInput()
	b.mu.Lock()
	if b.channels == nil {
		b.channels = map[int64]*tg.InputChannel{}
	}
	b.channels[channelID] = in
	b.mu.Unlock()
	return ch.Title, nil
}

func (b *bot) checkChannelMessage(ctx context.Context, channelID int64, messageID int) (string, media.Message, error) {
	api, err := b.conn()
	if err != nil {
		return "", media.Message{}, err
	}
	ch, err := resolveChannel(ctx, api, channelID)
	if err != nil {
		return "", media.Message{}, err
	}
	in := ch.AsInput()
	b.mu.Lock()
	if b.channels == nil {
		b.channels = map[int64]*tg.InputChannel{}
	}
	b.channels[channelID] = in
	b.mu.Unlock()

	msg, err := b.inspectWithInput(ctx, api, in, channelID, messageID)
	if err != nil {
		return "", media.Message{}, err
	}
	return ch.Title, msg, nil
}

func (b *bot) inspectMessage(ctx context.Context, channelID int64, messageID int) (media.Message, error) {
	api, err := b.conn()
	if err != nil {
		return media.Message{}, err
	}
	in, err := b.inputFor(ctx, api, channelID)
	if err != nil {
		return media.Message{}, err
	}
	return b.inspectWithInput(ctx, api, in, channelID, messageID)
}

func (b *bot) inspectWithInput(ctx context.Context, api *tg.Client, in *tg.InputChannel, channelID int64, messageID int) (media.Message, error) {
	if err := b.paceLookup(ctx); err != nil {
		return media.Message{}, err
	}
	res, err := api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
		Channel: in,
		ID:      []tg.InputMessageClass{&tg.InputMessageID{ID: messageID}},
	})
	if err != nil {
		if isChannelAccessTGError(err) {
			b.invalidate(channelID, 0)
			return media.Message{}, fmt.Errorf("%w: %v", ErrChannelAccess, err)
		}
		return media.Message{}, fmt.Errorf("channels.getMessages: %w", err)
	}
	for _, raw := range rawMessages(res) {
		switch m := raw.(type) {
		case *tg.Message:
			if m.ID != messageID {
				continue
			}
			out := messageFromTG(m, channelID)
			if doc := documentOf(m); doc != nil && out.IsVideo {
				b.mu.Lock()
				if b.locations == nil {
					b.locations = map[locKey]location{}
				}
				b.locations[locKey{channelID: channelID, messageID: messageID}] = location{
					docID: doc.ID,
					input: doc.AsInputDocumentFileLocation(""),
					doc:   doc,
				}
				b.mu.Unlock()
			}
			return out, nil
		case *tg.MessageService:
			if m.ID != messageID {
				continue
			}
			return media.Message{ID: m.ID, ChannelID: channelID, Exists: true}, nil
		}
	}
	return media.Message{ID: messageID, ChannelID: channelID, Exists: false}, nil
}

func (b *bot) location(ctx context.Context, channelID int64, messageID int, docID int64) (location, error) {
	k := locKey{channelID: channelID, messageID: messageID}
	b.mu.RLock()
	loc, ok := b.locations[k]
	b.mu.RUnlock()
	if ok && (docID == 0 || loc.docID == docID) {
		return loc, nil
	}

	api, err := b.conn()
	if err != nil {
		return location{}, err
	}
	in, err := b.inputFor(ctx, api, channelID)
	if err != nil {
		return location{}, err
	}
	if err := b.paceLookup(ctx); err != nil {
		return location{}, err
	}
	res, err := api.ChannelsGetMessages(ctx, &tg.ChannelsGetMessagesRequest{
		Channel: in,
		ID:      []tg.InputMessageClass{&tg.InputMessageID{ID: messageID}},
	})
	if err != nil {
		if isChannelAccessTGError(err) {
			b.invalidate(channelID, 0)
			return location{}, fmt.Errorf("%w: %v", ErrChannelAccess, err)
		}
		return location{}, fmt.Errorf("channels.getMessages: %w", err)
	}
	var doc *tg.Document
	for _, m := range rawMessages(res) {
		if msg, ok := m.(*tg.Message); ok && msg.ID == messageID {
			doc = documentOf(msg)
		}
	}
	if doc == nil || (docID != 0 && doc.ID != docID) {
		return location{}, fmt.Errorf("%w: channel %d message %d", ErrMessageGone, channelID, messageID)
	}
	loc = location{docID: doc.ID, input: doc.AsInputDocumentFileLocation(""), doc: doc}
	b.mu.Lock()
	if b.locations == nil {
		b.locations = map[locKey]location{}
	}
	b.locations[k] = loc
	b.mu.Unlock()
	return loc, nil
}

func (b *bot) getBlock(ctx context.Context, channelID int64, messageID int, docID, offset int64, limit int) ([]byte, error) {
	loc, err := b.location(ctx, channelID, messageID, docID)
	if err != nil {
		return nil, err
	}
	api, err := b.conn()
	if err != nil {
		return nil, err
	}
	return readFile(ctx, api, loc.input, offset, limit)
}

func readFile(ctx context.Context, api *tg.Client, loc tg.InputFileLocationClass, offset int64, limit int) ([]byte, error) {
	req := &tg.UploadGetFileRequest{Location: loc, Offset: offset, Limit: limit}
	// Precise allows any 1 KiB-aligned read inside a 1 MiB chunk; CDN redirect is off so
	// Telegram serves file bytes directly.
	req.SetPrecise(true)
	res, err := api.UploadGetFile(ctx, req)
	if err != nil {
		return nil, err
	}
	file, ok := res.(*tg.UploadFile)
	if !ok {
		return nil, fmt.Errorf("unexpected upload.getFile answer %T", res)
	}
	return file.Bytes, nil
}

func rawMessages(res tg.MessagesMessagesClass) []tg.MessageClass {
	switch m := res.(type) {
	case *tg.MessagesChannelMessages:
		return m.Messages
	case *tg.MessagesMessages:
		return m.Messages
	case *tg.MessagesMessagesSlice:
		return m.Messages
	}
	return nil
}

func documentOf(m *tg.Message) *tg.Document {
	if m == nil || m.Media == nil {
		return nil
	}
	md, ok := m.Media.(*tg.MessageMediaDocument)
	if !ok || md.Document == nil {
		return nil
	}
	doc, ok := md.Document.(*tg.Document)
	if !ok {
		return nil
	}
	return doc
}

func messageFromTG(m *tg.Message, channelID int64) media.Message {
	msg := media.Message{
		ID:        m.ID,
		ChannelID: channelID,
		Exists:    true,
		HasMedia:  m.Media != nil,
		Text:      m.Message,
		Date:      time.Unix(int64(m.Date), 0).UTC(),
	}
	if f := videoFileFromMessage(m, channelID); f != nil {
		msg.IsVideo = true
		msg.File = f
	}
	return msg
}

func videoFileFromMessage(m *tg.Message, channelID int64) *media.File {
	doc := documentOf(m)
	if doc == nil || doc.Size <= 0 {
		return nil
	}
	var (
		name         string
		hasVideoAttr bool
		isRound      bool
		isVoice      bool
		isSticker    bool
		width        int
		height       int
	)
	for _, a := range doc.Attributes {
		switch v := a.(type) {
		case *tg.DocumentAttributeFilename:
			name = v.FileName
		case *tg.DocumentAttributeVideo:
			if v.RoundMessage {
				isRound = true
			} else {
				hasVideoAttr = true
				width, height = v.W, v.H
			}
		case *tg.DocumentAttributeAudio:
			if v.Voice {
				isVoice = true
			}
		case *tg.DocumentAttributeSticker:
			isSticker = true
		}
	}
	if !media.IsVideoDocument(doc.MimeType, name, hasVideoAttr, isRound, isVoice, isSticker) {
		return nil
	}
	normMIME := media.NormalizeVideoMIME(doc.MimeType, name)
	safeName := media.SafeFileName(name, m.ID, normMIME)
	ext := media.VideoExtension(safeName, normMIME)
	return &media.File{
		ChannelID: channelID,
		MessageID: m.ID,
		DocID:     doc.ID,
		Size:      doc.Size,
		Width:     width,
		Height:    height,
		MIME:      normMIME,
		FileName:  safeName,
		Ext:       ext,
		Caption:   m.Message,
		Date:      time.Unix(int64(m.Date), 0).UTC(),
	}
}

func isChannelAccessTGError(err error) bool {
	return tgerr.Is(err,
		"CHANNEL_PRIVATE",
		"CHANNEL_INVALID",
		"CHAT_ADMIN_REQUIRED",
		"USER_BANNED_IN_CHANNEL",
		"PEER_ID_INVALID",
	)
}
