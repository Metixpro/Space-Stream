package bot

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"log/slog"
	"net/http"
	"net/url"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"space-stream-bot/internal/blockstore"
	"space-stream-bot/internal/config"
	"space-stream-bot/internal/gateway"
	"space-stream-bot/internal/media"
	"space-stream-bot/internal/store"
	"space-stream-bot/internal/tgpool"
)

const (
	linksPerPage    = 5
	stateTTL        = 20 * time.Minute
	pendingTTL      = 30 * time.Minute
	pollTimeoutSec  = 25
	pollErrorDelay  = 3 * time.Second
	conflictBackoff = 15 * time.Second
	maxRAMCacheCap  = int64(4) << 30 // 4 GiB safety cap for L1 RAM cache UI
)

// ChannelInspector verifies private channel access, inspects messages, and manages the live bot pool.
type ChannelInspector interface {
	VerifyChannelAndMessage(ctx context.Context, channelID int64, sampleMessageID int) (tgpool.ChannelVerifyResult, error)
	InspectMessage(ctx context.Context, channelID int64, messageID int) (media.Message, error)
	CheckChannelAccess(ctx context.Context, channelID int64) ([]tgpool.BotChannelCheck, error)
	AddBot(ctx context.Context, token string, dynamic bool) (tgpool.BotStatus, error)
	RemoveBot(botID int64) error
	Concurrency() int
	SetConcurrency(n int) error
	ReadyCount() int
	Statuses() []tgpool.BotStatus
	Stats() []tgpool.BotStats
}

// CacheManager allows inspecting, resizing, and clearing the two-tier block cache from the management bot.
type CacheManager interface {
	Used() int64
	MaxBytes() int64
	Count() int
	Stats() blockstore.Stats
	SetMaxBytes(n int64) error
	SetRAMMaxBytes(n int64) error
	DiskSpace() (availBytes, totalBytes int64, err error)
	Clear() error
}

// GatewayController exposes live streaming telemetry and runtime tuning knobs.
type GatewayController interface {
	Metrics() gateway.MetricsSnapshot
	Readahead() int
	SetReadahead(n int)
	EdgeCacheSeconds() int
	SetEdgeCacheSeconds(sec int)
	MaxActiveStreams() int
	SetMaxActiveStreams(n int)
}

// Options configures the management bot.
type Options struct {
	AllowedUserIDs   []int64
	PublicBaseURL    string
	DefaultLanguage  string
	InitialChannelID int64
	Cache            CacheManager
	Gateway          GatewayController
	RelayHTTPClient  *http.Client
	Now              func() time.Time
	Log              *slog.Logger
}

type inputMode int

const (
	modeNone inputMode = iota
	modeAwaitChannel
	modeAwaitMessage
	modeAwaitCustomDuration
	modeAwaitPublicURL
	modeAwaitAddAdmin
	modeAwaitAddBot
	modeAwaitCacheDisk
	modeAwaitCacheRAM
	modeAwaitStreamLimit
	modeAwaitAddRelay
	modeAwaitAPIKeyName
	modeAwaitAPIBaseURL
	modeAwaitAPIPrefix
	modeAwaitAPIFreezeCustom
	modeAwaitAPILimitValue
)

type userSession struct {
	mode      inputMode
	file      media.File
	apiKeyID  string
	apiWin    string
	apiMetric string
	expiresAt time.Time
}

type pendingSelection struct {
	userID    int64
	file      media.File
	expiresAt time.Time
}

// Manager runs the Telegram management bot loop and dispatches commands and inline buttons.
type Manager struct {
	api       API
	store     *store.Store
	inspector ChannelInspector
	cache     CacheManager
	gateway   GatewayController
	relayHTTP *http.Client
	allowed   map[int64]bool
	baseURL   string
	defLang   string
	initChan  int64
	startedAt time.Time
	now       func() time.Time
	log       *slog.Logger
	rrCounter atomic.Uint64

	mu       sync.Mutex
	sessions map[int64]userSession
	pending  map[string]pendingSelection
}

// NewManager constructs a management bot controller.
func NewManager(api API, st *store.Store, inspector ChannelInspector, o Options) *Manager {
	allowed := make(map[int64]bool, len(o.AllowedUserIDs))
	for _, id := range o.AllowedUserIDs {
		if id > 0 {
			allowed[id] = true
		}
	}
	defLang := o.DefaultLanguage
	if defLang != "fa" && defLang != "en" {
		defLang = "fa"
	}
	nowFn := o.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	log := o.Log
	if log == nil {
		log = slog.Default()
	}
	relayHTTP := o.RelayHTTPClient
	if relayHTTP == nil {
		relayHTTP = &http.Client{Timeout: 5 * time.Second}
	}
	return &Manager{
		api:       api,
		store:     st,
		inspector: inspector,
		cache:     o.Cache,
		gateway:   o.Gateway,
		relayHTTP: relayHTTP,
		allowed:   allowed,
		baseURL:   strings.TrimRight(o.PublicBaseURL, "/"),
		defLang:   defLang,
		initChan:  o.InitialChannelID,
		startedAt: nowFn().UTC(),
		now:       nowFn,
		log:       log,
		sessions:  map[int64]userSession{},
		pending:   map[string]pendingSelection{},
	}
}

// Run polls the Bot API until ctx is cancelled.
func (m *Manager) Run(ctx context.Context) error {
	me, err := m.api.GetMe(ctx)
	if err != nil {
		return fmt.Errorf("manager bot getMe failed: %w", err)
	}
	m.log.Info("management bot online", "id", me.ID, "username", me.Username)

	_ = m.api.SetMyCommands(ctx, []BotCommand{
		{Command: "start", Description: "منوی اصلی / Main menu"},
		{Command: "link", Description: "ساخت لینک / New stream link"},
		{Command: "links", Description: "لینک‌های فعال / Active links"},
		{Command: "bots", Description: "بات‌های استریم / Stream bots pool"},
		{Command: "cache", Description: "مدیریت کش و رم / Cache & RAM"},
		{Command: "api", Description: "مدیریت API و کلیدها / API keys & automation"},
		{Command: "relays", Description: "رله‌های ایران / Edge relays fleet"},
		{Command: "settings", Description: "تنظیمات و شبکه / Settings"},
		{Command: "status", Description: "وضعیت زنده / Live status"},
		{Command: "channel", Description: "تنظیم کانال / Set private channel"},
		{Command: "lang", Description: "تغییر زبان / Switch language"},
		{Command: "help", Description: "راهنما / Help"},
		{Command: "cancel", Description: "انصراف / Cancel"},
	})

	offset, err := m.store.UpdateOffset(ctx)
	if err != nil {
		m.log.Warn("could not read saved update offset", "err", err)
		offset = 0
	}

	for ctx.Err() == nil {
		updates, err := m.api.GetUpdates(ctx, offset, pollTimeoutSec)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var retryErr *RetryAfterError
			switch {
			case errors.Is(err, ErrConflict):
				m.log.Error("another process is polling the same management bot token; waiting", "err", err)
				sleepCtx(ctx, conflictBackoff)
			case errors.As(err, &retryErr):
				m.log.Warn("bot api rate limited", "wait", retryErr.After)
				sleepCtx(ctx, retryErr.After+time.Second)
			default:
				m.log.Warn("getUpdates failed, retrying", "err", err)
				sleepCtx(ctx, pollErrorDelay)
			}
			continue
		}
		for _, upd := range updates {
			if upd.UpdateID >= offset {
				offset = upd.UpdateID + 1
				if saveErr := m.store.SetUpdateOffset(ctx, offset); saveErr != nil {
					m.log.Warn("could not persist update offset", "err", saveErr)
				}
			}
			m.HandleUpdate(ctx, upd)
		}
	}
	return nil
}

// HandleUpdate processes a single Bot API update with strict private-chat + numeric-ID access control.
func (m *Manager) HandleUpdate(ctx context.Context, upd Update) {
	if upd.CallbackQuery != nil {
		m.handleCallback(ctx, upd.CallbackQuery)
		return
	}
	if upd.Message != nil {
		m.handleMessage(ctx, upd.Message)
	}
}

func (m *Manager) isAllowedUser(ctx context.Context, u *User) bool {
	if u == nil || u.IsBot || u.ID <= 0 {
		return false
	}
	if m.allowed[u.ID] {
		return true
	}
	extras, err := m.store.ExtraAllowedUsers(ctx)
	if err != nil {
		return false
	}
	for _, id := range extras {
		if id == u.ID {
			return true
		}
	}
	return false
}

func (m *Manager) currentLang(ctx context.Context) string {
	lang, err := m.store.Language(ctx, m.defLang)
	if err != nil {
		return m.defLang
	}
	return lang
}

func (m *Manager) currentChannel(ctx context.Context) (store.ChannelConfig, bool) {
	ch, ok, err := m.store.Channel(ctx)
	if err == nil && ok {
		return ch, true
	}
	if m.initChan > 0 {
		return store.ChannelConfig{ID: m.initChan}, true
	}
	return store.ChannelConfig{}, false
}

func (m *Manager) currentBaseURL(ctx context.Context) string {
	u, err := m.store.PublicBaseURL(ctx, m.baseURL)
	if err != nil {
		return m.baseURL
	}
	return u
}

func (m *Manager) primaryAdminIDs() []int64 {
	ids := make([]int64, 0, len(m.allowed))
	for id := range m.allowed {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

func (m *Manager) handleMessage(ctx context.Context, msg *Message) {
	// Strictly private chats only: completely ignore groups, supergroups, and channels.
	if msg.Chat.Type != "private" {
		return
	}
	lang := m.currentLang(ctx)
	t := getTexts(lang)

	if !m.isAllowedUser(ctx, msg.From) {
		_, _ = m.api.SendMessage(ctx, SendMessageRequest{
			ChatID: msg.Chat.ID,
			Text:   t.unauthorized,
		})
		return
	}

	userID := msg.From.ID
	chatID := msg.Chat.ID
	text := strings.TrimSpace(msg.Text)

	if fwdLink, ok := extractForwardedChannelRef(msg); ok {
		sess, hasSess := m.getSession(userID)
		if hasSess && sess.mode == modeAwaitChannel {
			m.processChannelInput(ctx, chatID, userID, lang, fwdLink)
			return
		}
		m.processLinkInput(ctx, chatID, userID, lang, fwdLink)
		return
	}

	if text == "" {
		return
	}

	if strings.HasPrefix(text, "/") {
		cmd, arg := splitCommand(text)
		switch cmd {
		case "start", "menu":
			m.clearSession(userID)
			m.sendMainMenu(ctx, chatID, lang)
		case "help":
			m.clearSession(userID)
			m.sendHTML(ctx, chatID, t.helpBody, backMenuMarkup(t, "menu:home"))
		case "cancel":
			m.clearSession(userID)
			m.sendHTML(ctx, chatID, t.cancelled, backMenuMarkup(t, "menu:home"))
		case "lang", "language":
			m.clearSession(userID)
			m.sendHTML(ctx, chatID, t.langPrompt, langKeyboard(t))
		case "bots":
			m.clearSession(userID)
			m.sendBotsMenu(ctx, chatID, 0, lang)
		case "cache":
			m.clearSession(userID)
			m.sendCacheMenu(ctx, chatID, 0, lang)
		case "api", "apikeys":
			m.clearSession(userID)
			m.sendAPIMenu(ctx, chatID, 0, lang)
		case "relays":
			m.clearSession(userID)
			m.sendRelaysMenu(ctx, chatID, 0, lang)
		case "settings":
			m.clearSession(userID)
			m.sendSettings(ctx, chatID, 0, lang)
		case "status":
			m.clearSession(userID)
			m.sendStatus(ctx, chatID, 0, lang)
		case "channel":
			m.clearSession(userID)
			if arg != "" {
				m.processChannelInput(ctx, chatID, userID, lang, arg)
			} else {
				m.setSession(userID, userSession{mode: modeAwaitChannel})
				m.sendHTML(ctx, chatID, t.channelPrompt, cancelKeyboard(t))
			}
		case "link":
			m.clearSession(userID)
			if arg != "" {
				m.processLinkInput(ctx, chatID, userID, lang, arg)
			} else {
				if _, ok := m.currentChannel(ctx); !ok {
					m.sendHTML(ctx, chatID, t.linkPromptNoChannel, m.mainMenuMarkup(ctx, t))
					return
				}
				m.setSession(userID, userSession{mode: modeAwaitMessage})
				m.sendHTML(ctx, chatID, t.linkPrompt, cancelKeyboard(t))
			}
		case "links":
			m.clearSession(userID)
			m.sendActiveLinks(ctx, chatID, 0, lang, 0)
		default:
			m.sendMainMenu(ctx, chatID, lang)
		}
		return
	}

	sess, hasSess := m.getSession(userID)
	if hasSess {
		switch sess.mode {
		case modeAwaitChannel:
			m.processChannelInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitMessage:
			m.processLinkInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitCustomDuration:
			m.processCustomDuration(ctx, chatID, userID, lang, sess.file, text)
			return
		case modeAwaitPublicURL:
			m.processPublicURLInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitAddAdmin:
			m.processAddAdminInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitAddBot:
			m.processAddBotInput(ctx, chatID, userID, msg.MessageID, lang, text)
			return
		case modeAwaitCacheDisk:
			m.processCustomDiskCacheInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitCacheRAM:
			m.processCustomRAMCacheInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitStreamLimit:
			m.processCustomStreamLimitInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitAddRelay:
			m.processAddRelayInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitAPIKeyName:
			m.processCreateAPIKeyInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitAPIBaseURL:
			m.processAPIBaseURLInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitAPIPrefix:
			m.processAPIPrefixInput(ctx, chatID, userID, lang, text)
			return
		case modeAwaitAPIFreezeCustom:
			m.processAPIFreezeCustomInput(ctx, chatID, userID, lang, sess.apiKeyID, text)
			return
		case modeAwaitAPILimitValue:
			m.processAPILimitValueInput(ctx, chatID, userID, lang, sess.apiKeyID, sess.apiWin, sess.apiMetric, text)
			return
		}
	}

	// Direct shortcut: sending t.me/c/... or a message ID creates a link directly.
	m.processLinkInput(ctx, chatID, userID, lang, text)
}

func extractForwardedChannelRef(msg *Message) (string, bool) {
	if msg == nil {
		return "", false
	}
	var rawChatID int64
	var fwdMsgID int
	if msg.ForwardOrigin != nil && msg.ForwardOrigin.Type == "channel" &&
		msg.ForwardOrigin.Chat != nil && msg.ForwardOrigin.MessageID > 0 {
		rawChatID = msg.ForwardOrigin.Chat.ID
		fwdMsgID = msg.ForwardOrigin.MessageID
	} else if msg.ForwardFromChat != nil && msg.ForwardFromMessageID > 0 &&
		(msg.ForwardFromChat.Type == "channel" || msg.ForwardFromChat.ID < -1000000000000) {
		rawChatID = msg.ForwardFromChat.ID
		fwdMsgID = msg.ForwardFromMessageID
	}
	if rawChatID == 0 || fwdMsgID <= 0 {
		return "", false
	}
	bareID, err := config.NormalizeChannelID(strconv.FormatInt(rawChatID, 10))
	if err != nil || bareID <= 0 {
		return "", false
	}
	return fmt.Sprintf("https://t.me/c/%d/%d", bareID, fwdMsgID), true
}

func (m *Manager) handleCallback(ctx context.Context, cb *CallbackQuery) {
	// Strictly private chats only! Never act on buttons clicked in non-private chats.
	if cb.Message == nil || cb.Message.Chat.Type != "private" {
		return
	}
	lang := m.currentLang(ctx)
	t := getTexts(lang)

	if !m.isAllowedUser(ctx, &cb.From) {
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.unauthorized, true)
		return
	}

	userID := cb.From.ID
	chatID := cb.Message.Chat.ID
	msgID := cb.Message.MessageID
	data := cb.Data

	switch {
	case data == "menu:home":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editMainMenu(ctx, chatID, msgID, lang)

	case data == "menu:help":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.helpBody, backMenuMarkup(t, "menu:home"))

	case data == "menu:bots":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendBotsMenu(ctx, chatID, msgID, lang)

	case data == "menu:cache":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendCacheMenu(ctx, chatID, msgID, lang)

	case data == "menu:settings":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendSettings(ctx, chatID, msgID, lang)

	case data == "menu:relays":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendRelaysMenu(ctx, chatID, msgID, lang)

	case data == "relays:add":
		m.setSession(userID, userSession{mode: modeAwaitAddRelay})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.relaysPrompt, cancelKeyboard(t))

	case data == "relays:check":
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendRelaysCheck(ctx, chatID, msgID, lang)

	case data == "relays:togglemode":
		curMode, _ := m.store.RelayMode(ctx)
		nextMode := store.RelayModeRoundRobin
		label := t.relaysModeRR
		if curMode == store.RelayModeRoundRobin {
			nextMode = store.RelayModeSingle
			label = t.relaysModeSingle
		}
		if err := m.store.SetRelayMode(ctx, nextMode); err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf(stripHTML(t.relaysModeUpdated), label), false)
		m.sendRelaysMenu(ctx, chatID, msgID, lang)

	case strings.HasPrefix(data, "relays:use:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(data, "relays:use:"), 10, 64)
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.relaysNotFound, true)
			return
		}
		relays, err := m.store.ListRelays(ctx)
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		var target *store.RelayNode
		for i := range relays {
			if relays[i].ID == id {
				target = &relays[i]
				break
			}
		}
		if target == nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.relaysNotFound, true)
			return
		}
		if err := m.store.SetPublicBaseURL(ctx, target.BaseURL); err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		_ = m.store.SetRelayMode(ctx, store.RelayModeSingle)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf(t.relaysUseDone, target.Name), false)
		m.sendRelaysMenu(ctx, chatID, msgID, lang)

	case strings.HasPrefix(data, "relays:toggle:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(data, "relays:toggle:"), 10, 64)
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.relaysNotFound, true)
			return
		}
		relays, err := m.store.ListRelays(ctx)
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		found := false
		for _, r := range relays {
			if r.ID == id {
				_, err = m.store.SetRelayEnabled(ctx, id, !r.Enabled)
				found = true
				break
			}
		}
		if !found {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.relaysNotFound, true)
			return
		}
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendRelaysMenu(ctx, chatID, msgID, lang)

	case strings.HasPrefix(data, "relays:del:"):
		id, err := strconv.ParseInt(strings.TrimPrefix(data, "relays:del:"), 10, 64)
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.relaysNotFound, true)
			return
		}
		removed, err := m.store.RemoveRelay(ctx, id)
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		if !removed {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.relaysNotFound, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.relaysRemoved, false)
		m.sendRelaysMenu(ctx, chatID, msgID, lang)

	case data == "menu:status":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendStatus(ctx, chatID, msgID, lang)

	case data == "menu:lang":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.langPrompt, langKeyboard(t))

	case data == "lang:fa" || data == "lang:en":
		newLang := strings.TrimPrefix(data, "lang:")
		if err := m.store.SetLanguage(ctx, newLang); err != nil {
			m.log.Error("save language failed", "err", err)
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		nt := getTexts(newLang)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, nt.langUpdated, m.mainMenuMarkup(ctx, nt))

	case data == "menu:channel":
		m.setSession(userID, userSession{mode: modeAwaitChannel})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.channelPrompt, cancelKeyboard(t))

	case data == "menu:domain":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendDomainMenu(ctx, chatID, msgID, lang)

	case data == "domain:set":
		m.setSession(userID, userSession{mode: modeAwaitPublicURL})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.domainPrompt, cancelKeyboard(t))

	case data == "domain:reset":
		m.clearSession(userID)
		if err := m.store.SetPublicBaseURL(ctx, ""); err != nil {
			m.log.Error("reset public base URL failed", "err", err)
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.domainResetDone, false)
		m.sendDomainMenu(ctx, chatID, msgID, lang)

	case data == "menu:edge":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendEdgeMenu(ctx, chatID, msgID, lang)

	case strings.HasPrefix(data, "edge:set:"):
		sec, err := strconv.Atoi(strings.TrimPrefix(data, "edge:set:"))
		if err != nil || sec < 0 || sec > 86400 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		if err := m.store.SetEdgeCacheSeconds(ctx, sec); err != nil {
			m.log.Error("save edge cache failed", "err", err)
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		if m.gateway != nil {
			m.gateway.SetEdgeCacheSeconds(sec)
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf(stripHTML(t.edgeUpdated), formatDurationLabel(lang, sec)), false)
		m.sendEdgeMenu(ctx, chatID, msgID, lang)

	case data == "menu:limit":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendLimitMenu(ctx, chatID, msgID, lang)

	case data == "limit:custom":
		m.setSession(userID, userSession{mode: modeAwaitStreamLimit})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.limitPrompt, cancelKeyboard(t))

	case strings.HasPrefix(data, "limit:set:"):
		limit, err := strconv.Atoi(strings.TrimPrefix(data, "limit:set:"))
		if err != nil || limit < 0 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.limitInvalid, true)
			return
		}
		if !m.applyStreamLimit(ctx, cb.ID, chatID, msgID, lang, limit) {
			return
		}
		m.sendLimitMenu(ctx, chatID, msgID, lang)

	case data == "menu:admins":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendAdminsMenu(ctx, chatID, msgID, lang)

	case data == "admins:add":
		m.setSession(userID, userSession{mode: modeAwaitAddAdmin})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.adminsPrompt, cancelKeyboard(t))

	case strings.HasPrefix(data, "admins:del:"):
		idStr := strings.TrimPrefix(data, "admins:del:")
		targetID, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil || targetID <= 0 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.adminsInvalidID, true)
			return
		}
		if m.allowed[targetID] {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.adminsCannotDelOwn, true)
			return
		}
		removed, err := m.store.RemoveAllowedUser(ctx, targetID)
		if err != nil {
			m.log.Error("remove allowed user failed", "err", err)
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		if !removed {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.adminsNotFound, true)
		} else {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf(t.adminsRemoved, targetID), false)
		}
		m.sendAdminsMenu(ctx, chatID, msgID, lang)

	case data == "bots:add":
		m.setSession(userID, userSession{mode: modeAwaitAddBot})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.botsPrompt, cancelKeyboard(t))

	case data == "bots:check":
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendBotsCheck(ctx, chatID, msgID, lang)

	case data == "bots:conc":
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendBotsConcMenu(ctx, chatID, msgID, lang)

	case strings.HasPrefix(data, "bots:setconc:"):
		n, err := strconv.Atoi(strings.TrimPrefix(data, "bots:setconc:"))
		if err != nil || n < 1 || n > 16 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		if err := m.inspector.SetConcurrency(n); err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		if err := m.store.SetBotConcurrency(ctx, n); err != nil {
			m.log.Error("persist bot concurrency failed", "err", err)
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf(stripHTML(t.botsConcUpdated), n), false)
		m.sendBotsConcMenu(ctx, chatID, msgID, lang)

	case data == "bots:delmenu":
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendBotsDeleteMenu(ctx, chatID, msgID, lang)

	case strings.HasPrefix(data, "bots:askdel:"):
		botID, err := strconv.ParseInt(strings.TrimPrefix(data, "bots:askdel:"), 10, 64)
		if err != nil || botID <= 0 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.botsNotFound, true)
			return
		}
		label := m.botDisplayLabel(botID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, fmt.Sprintf(t.botsDelConfirm, html.EscapeString(label)), confirmKeyboard(t, fmt.Sprintf("bots:del:%d", botID), "bots:delmenu"))

	case strings.HasPrefix(data, "bots:del:"):
		botID, err := strconv.ParseInt(strings.TrimPrefix(data, "bots:del:"), 10, 64)
		if err != nil || botID <= 0 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.botsNotFound, true)
			return
		}
		if err := m.inspector.RemoveBot(botID); err != nil {
			switch {
			case errors.Is(err, tgpool.ErrBotProtected):
				_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.botsProtected, true)
			case errors.Is(err, tgpool.ErrBotNotFound):
				_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.botsNotFound, true)
			default:
				_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			}
			return
		}
		if _, err := m.store.RemoveStreamBot(ctx, botID); err != nil {
			m.log.Error("remove stream bot from sqlite failed", "bot", botID, "err", err)
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf(stripHTML(t.botsDeleted), botID), false)
		m.sendBotsMenu(ctx, chatID, msgID, lang)

	case data == "cache:diskmenu":
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendCacheDiskMenu(ctx, chatID, msgID, lang)

	case data == "cache:diskcustom":
		if m.cache == nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.statusCacheOff, true)
			return
		}
		m.setSession(userID, userSession{mode: modeAwaitCacheDisk})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.cacheDiskPrompt, cancelKeyboard(t))

	case strings.HasPrefix(data, "cache:setdisk:"):
		mb, err := strconv.ParseInt(strings.TrimPrefix(data, "cache:setdisk:"), 10, 64)
		if err != nil || mb < 0 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.cacheSizeInvalid, true)
			return
		}
		if !m.applyDiskCacheBytes(ctx, cb.ID, chatID, msgID, lang, mb<<20) {
			return
		}
		m.sendCacheDiskMenu(ctx, chatID, msgID, lang)

	case data == "cache:rammenu":
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendCacheRAMMenu(ctx, chatID, msgID, lang)

	case data == "cache:ramcustom":
		if m.cache == nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.statusCacheOff, true)
			return
		}
		m.setSession(userID, userSession{mode: modeAwaitCacheRAM})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.cacheRAMPrompt, cancelKeyboard(t))

	case strings.HasPrefix(data, "cache:setram:"):
		mb, err := strconv.ParseInt(strings.TrimPrefix(data, "cache:setram:"), 10, 64)
		if err != nil || mb < 0 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.cacheSizeInvalid, true)
			return
		}
		if !m.applyRAMCacheBytes(ctx, cb.ID, chatID, msgID, lang, mb<<20) {
			return
		}
		m.sendCacheRAMMenu(ctx, chatID, msgID, lang)

	case data == "cache:ramenu":
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendCacheReadaheadMenu(ctx, chatID, msgID, lang)

	case strings.HasPrefix(data, "cache:setra:"):
		n, err := strconv.Atoi(strings.TrimPrefix(data, "cache:setra:"))
		if err != nil || n < 0 || n > 32 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		if err := m.store.SetReadaheadBlocks(ctx, n); err != nil {
			m.log.Error("save readahead blocks failed", "err", err)
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		if m.gateway != nil {
			m.gateway.SetReadahead(n)
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf(stripHTML(t.cacheReadaheadUpdated), n), false)
		m.sendCacheReadaheadMenu(ctx, chatID, msgID, lang)

	case data == "cache:askclear":
		if m.cache == nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.statusCacheOff, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.cacheClearConfirm, confirmKeyboard(t, "cache:clear", "menu:cache"))

	case data == "cache:clear":
		if m.cache == nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.statusCacheOff, true)
			return
		}
		if err := m.cache.Clear(); err != nil {
			m.log.Error("clear cache failed", "err", err)
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.cacheCleared, false)
		m.sendCacheMenu(ctx, chatID, msgID, lang)

	case data == "menu:newlink":
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		if _, ok := m.currentChannel(ctx); !ok {
			m.editHTML(ctx, chatID, msgID, t.linkPromptNoChannel, m.mainMenuMarkup(ctx, t))
			return
		}
		m.setSession(userID, userSession{mode: modeAwaitMessage})
		m.editHTML(ctx, chatID, msgID, t.linkPrompt, cancelKeyboard(t))

	case data == "action:cancel":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.cancelled, backMenuMarkup(t, "menu:home"))

	case strings.HasPrefix(data, "links:page:"):
		pageStr := strings.TrimPrefix(data, "links:page:")
		page, _ := strconv.Atoi(pageStr)
		if page < 0 {
			page = 0
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendActiveLinks(ctx, chatID, msgID, lang, page)

	case data == "revall:ask":
		stats, err := m.store.LinkStats(ctx, m.now().UTC())
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		if stats.Active == 0 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.activeLinksEmpty, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, fmt.Sprintf(t.revokeAllConfirmText, stats.Active), confirmKeyboard(t, "revall:confirm", "links:page:0"))

	case data == "revall:confirm":
		n, err := m.store.RevokeAllActiveLinks(ctx, m.now().UTC())
		if err != nil {
			m.log.Error("revoke all failed", "err", err)
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf(t.revokeAllDone, n), false)
		m.editHTML(ctx, chatID, msgID, fmt.Sprintf(t.revokeAllDone, n), m.mainMenuMarkup(ctx, t))

	case strings.HasPrefix(data, "exp:"):
		m.handleExpiryCallback(ctx, cb, chatID, msgID, userID, lang, strings.TrimPrefix(data, "exp:"))

	case strings.HasPrefix(data, "rev:"):
		m.handleRevokeCallback(ctx, cb, chatID, msgID, lang, strings.TrimPrefix(data, "rev:"))

	case data == "menu:api" || strings.HasPrefix(data, "api:") || strings.HasPrefix(data, "apikey:"):
		m.handleAPICallback(ctx, cb, chatID, msgID, userID, lang, data)

	default:
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
	}
}

func (m *Manager) processChannelInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	ref, err := config.ParseMessageRef(raw)
	if err != nil {
		if errors.Is(err, config.ErrPublicLinkNotSupported) {
			m.sendHTML(ctx, chatID, t.channelErrPublicLink, cancelKeyboard(t))
			return
		}
		m.sendHTML(ctx, chatID, t.channelErrInvalid, cancelKeyboard(t))
		return
	}
	if !ref.HasChannel || ref.ChannelID <= 0 || ref.MessageID <= 0 {
		m.sendHTML(ctx, chatID, t.channelNeedSample, cancelKeyboard(t))
		return
	}

	verifyCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res, err := m.inspector.VerifyChannelAndMessage(verifyCtx, ref.ChannelID, ref.MessageID)
	if err != nil {
		switch {
		case errors.Is(err, tgpool.ErrNoBotsReady):
			m.sendHTML(ctx, chatID, t.channelErrNoBots, backMenuMarkup(t, "menu:home"))
		case errors.Is(err, tgpool.ErrChannelAccess):
			m.sendHTML(ctx, chatID, t.channelErrAccess, cancelKeyboard(t))
		case errors.Is(err, tgpool.ErrMessageNotFound):
			m.sendHTML(ctx, chatID, t.channelErrMissingMsg, cancelKeyboard(t))
		default:
			m.log.Error("channel verification failed", "channel", ref.ChannelID, "message", ref.MessageID, "err", err)
			m.sendHTML(ctx, chatID, t.linkErrTelegram, cancelKeyboard(t))
		}
		return
	}

	title := strings.TrimSpace(res.ChannelTitle)
	if title == "" {
		title = config.FormatChannelID(ref.ChannelID)
	}
	if err := m.store.SetChannel(ctx, store.ChannelConfig{ID: ref.ChannelID, Title: title}); err != nil {
		m.log.Error("save channel failed", "err", err)
		m.sendHTML(ctx, chatID, t.internalError, backMenuMarkup(t, "menu:home"))
		return
	}

	m.clearSession(userID)
	msg := fmt.Sprintf(
		t.channelVerifySuccess,
		html.EscapeString(title),
		config.FormatChannelID(ref.ChannelID),
		ref.MessageID,
		res.AccessibleBots,
		res.ReadyBots,
	)
	m.sendHTML(ctx, chatID, msg, m.mainMenuMarkup(ctx, t))
}

func (m *Manager) processLinkInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	ch, hasChannel := m.currentChannel(ctx)
	if !hasChannel {
		m.clearSession(userID)
		m.sendHTML(ctx, chatID, t.linkPromptNoChannel, m.mainMenuMarkup(ctx, t))
		return
	}

	ref, err := config.ParseMessageRef(raw)
	if err != nil {
		if errors.Is(err, config.ErrPublicLinkNotSupported) {
			m.sendHTML(ctx, chatID, t.linkErrPublicLink, backMenuMarkup(t, "menu:home"))
			return
		}
		m.sendHTML(ctx, chatID, t.linkErrInvalidInput, backMenuMarkup(t, "menu:home"))
		return
	}

	if ref.HasChannel && ref.ChannelID != ch.ID {
		m.sendHTML(ctx, chatID, fmt.Sprintf(t.linkErrOutsideChannel, config.FormatChannelID(ch.ID)), backMenuMarkup(t, "menu:home"))
		return
	}

	inspectCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	msg, err := m.inspector.InspectMessage(inspectCtx, ch.ID, ref.MessageID)
	if err != nil {
		switch {
		case errors.Is(err, tgpool.ErrNoBotsReady):
			m.sendHTML(ctx, chatID, t.linkErrNoBots, backMenuMarkup(t, "menu:home"))
		case errors.Is(err, tgpool.ErrChannelAccess):
			m.sendHTML(ctx, chatID, t.linkErrAccess, backMenuMarkup(t, "menu:home"))
		default:
			m.log.Error("inspect message failed", "channel", ch.ID, "message", ref.MessageID, "err", err)
			m.sendHTML(ctx, chatID, t.linkErrTelegram, backMenuMarkup(t, "menu:home"))
		}
		return
	}

	if !msg.Exists {
		m.sendHTML(ctx, chatID, t.linkErrNotFound, backMenuMarkup(t, "menu:home"))
		return
	}
	if !msg.IsVideo || msg.File == nil {
		m.sendHTML(ctx, chatID, t.linkErrNotVideo, backMenuMarkup(t, "menu:home"))
		return
	}

	m.clearSession(userID)
	nonce := m.putPending(userID, *msg.File)
	m.sendHTML(ctx, chatID, renderVerifiedFileText(lang, *msg.File), expiryKeyboard(t, nonce))
}

func (m *Manager) processPublicURLInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	cleaned := strings.TrimRight(strings.TrimSpace(raw), "/")
	if cleaned == "" {
		m.sendHTML(ctx, chatID, t.domainInvalid, cancelKeyboard(t))
		return
	}
	if err := m.store.SetPublicBaseURL(ctx, cleaned); err != nil {
		m.sendHTML(ctx, chatID, t.domainInvalid, cancelKeyboard(t))
		return
	}
	m.clearSession(userID)
	m.sendHTML(ctx, chatID, fmt.Sprintf(t.domainUpdated, html.EscapeString(cleaned)), backMenuMarkup(t, "menu:domain"))
}

func (m *Manager) processAddAdminInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	norm := strings.TrimSpace(config.NormalizeDigits(raw))
	id, err := strconv.ParseInt(norm, 10, 64)
	if err != nil || id <= 0 {
		m.sendHTML(ctx, chatID, t.adminsInvalidID, cancelKeyboard(t))
		return
	}
	if m.allowed[id] {
		m.clearSession(userID)
		m.sendHTML(ctx, chatID, fmt.Sprintf(t.adminsAlreadyAdded, id), backMenuMarkup(t, "menu:admins"))
		return
	}
	added, err := m.store.AddAllowedUser(ctx, id)
	if err != nil {
		m.log.Error("add allowed user failed", "err", err)
		m.sendHTML(ctx, chatID, t.internalError, backMenuMarkup(t, "menu:admins"))
		return
	}
	m.clearSession(userID)
	if !added {
		m.sendHTML(ctx, chatID, fmt.Sprintf(t.adminsAlreadyAdded, id), backMenuMarkup(t, "menu:admins"))
		return
	}
	m.sendHTML(ctx, chatID, fmt.Sprintf(t.adminsAdded, id), backMenuMarkup(t, "menu:admins"))
}

func (m *Manager) processAddBotInput(ctx context.Context, chatID, userID int64, userMsgID int, lang, raw string) {
	t := getTexts(lang)
	// Scrub the incoming token message from Telegram chat history immediately.
	if userMsgID > 0 {
		_ = m.api.DeleteMessage(ctx, chatID, userMsgID)
	}

	tokens, err := config.ParseTokens(raw)
	if err != nil {
		m.sendHTML(ctx, chatID, t.botsParseInvalid, cancelKeyboard(t))
		return
	}

	m.clearSession(userID)
	var b strings.Builder
	var addedIDs []int64

	for _, tok := range tokens {
		botID, _ := config.BotID(tok)
		addCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
		st, addErr := m.inspector.AddBot(addCtx, tok, true)
		cancel()

		switch {
		case addErr == nil:
			if _, dbErr := m.store.AddStreamBot(ctx, st.ID, tok, userID, m.now().UTC()); dbErr != nil {
				_ = m.inspector.RemoveBot(st.ID)
				m.log.Error("persist stream bot failed", "bot", st.ID, "err", dbErr)
				b.WriteString(fmt.Sprintf(t.botsFailedItem, st.ID, html.EscapeString(t.internalError)) + "\n")
				continue
			}
			addedIDs = append(addedIDs, st.ID)
			label := fmt.Sprintf("#%d", st.ID)
			if st.Username != "" {
				label = "@" + st.Username
			}
			b.WriteString(fmt.Sprintf(t.botsAddedItem, html.EscapeString(label)) + "\n")
		case errors.Is(addErr, tgpool.ErrBotAlreadyExists):
			b.WriteString(fmt.Sprintf(t.botsDuplicateItem, botID) + "\n")
		default:
			cleanErr := config.RedactSecrets(addErr.Error(), tok)
			b.WriteString(fmt.Sprintf(t.botsFailedItem, botID, html.EscapeString(cleanErr)) + "\n")
		}
	}

	if len(addedIDs) > 0 {
		if ch, hasCh := m.currentChannel(ctx); hasCh {
			chkCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			checks, chkErr := m.inspector.CheckChannelAccess(chkCtx, ch.ID)
			cancel()
			if chkErr == nil {
				addedSet := map[int64]bool{}
				for _, id := range addedIDs {
					addedSet[id] = true
				}
				needsAdmin := false
				for _, c := range checks {
					if addedSet[c.ID] && !c.Accessible {
						needsAdmin = true
						break
					}
				}
				if needsAdmin {
					b.WriteString("\n" + t.botsNeedChannelTip)
				}
			}
		}
	}

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnCheckBots, CallbackData: "bots:check", IconCustomEmojiID: emojiSearch},
				{Text: t.btnBack, CallbackData: "menu:bots", IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.sendHTML(ctx, chatID, strings.TrimSpace(b.String()), kb)
}

func (m *Manager) processCustomDiskCacheInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	bytes, err := parseSizeInput(raw, 1<<30)
	if err != nil {
		m.sendHTML(ctx, chatID, t.cacheSizeInvalid, cancelKeyboard(t))
		return
	}
	if !m.applyDiskCacheBytes(ctx, "", chatID, 0, lang, bytes) {
		return
	}
	m.clearSession(userID)
	m.sendHTML(ctx, chatID, fmt.Sprintf(t.cacheDiskUpdated, html.EscapeString(formatCapLabel(t, bytes))), backMenuMarkup(t, "menu:cache"))
}

func (m *Manager) processCustomRAMCacheInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	bytes, err := parseSizeInput(raw, 1<<20)
	if err != nil {
		m.sendHTML(ctx, chatID, t.cacheSizeInvalid, cancelKeyboard(t))
		return
	}
	if !m.applyRAMCacheBytes(ctx, "", chatID, 0, lang, bytes) {
		return
	}
	m.clearSession(userID)
	m.sendHTML(ctx, chatID, fmt.Sprintf(t.cacheRAMUpdated, html.EscapeString(formatCapLabel(t, bytes))), backMenuMarkup(t, "menu:cache"))
}

func (m *Manager) processCustomStreamLimitInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	norm := strings.TrimSpace(config.NormalizeDigits(raw))
	limit, err := strconv.Atoi(norm)
	if err != nil || limit < 0 {
		m.sendHTML(ctx, chatID, t.limitInvalid, cancelKeyboard(t))
		return
	}
	if !m.applyStreamLimit(ctx, "", chatID, 0, lang, limit) {
		return
	}
	m.clearSession(userID)
	m.sendHTML(ctx, chatID, fmt.Sprintf(t.limitUpdated, html.EscapeString(formatLimitLabel(t, limit))), backMenuMarkup(t, "menu:limit"))
}

func (m *Manager) applyDiskCacheBytes(ctx context.Context, cbID string, chatID int64, _ int, lang string, sizeBytes int64) bool {
	t := getTexts(lang)
	if m.cache == nil {
		m.reportActionError(ctx, cbID, chatID, t.statusCacheOff, false)
		return false
	}
	if sizeBytes > 0 {
		avail, total, err := m.cache.DiskSpace()
		if err == nil {
			st := m.cache.Stats()
			headroom := int64(1) << 30
			if total > 0 && total < int64(2)<<30 {
				headroom = int64(256) << 20
			}
			maxAllowed := avail + st.DiskUsed - headroom
			if maxAllowed < 0 {
				maxAllowed = 0
			}
			if sizeBytes > maxAllowed {
				msg := fmt.Sprintf(t.cacheDiskTooBig, html.EscapeString(formatBytes(maxAllowed)))
				m.reportActionError(ctx, cbID, chatID, msg, true)
				return false
			}
		}
	}
	if err := m.cache.SetMaxBytes(sizeBytes); err != nil {
		m.log.Error("resize disk cache failed", "err", err)
		m.reportActionError(ctx, cbID, chatID, t.internalError, false)
		return false
	}
	if err := m.store.SetCacheMaxBytes(ctx, sizeBytes); err != nil {
		m.log.Error("persist disk cache cap failed", "err", err)
		m.reportActionError(ctx, cbID, chatID, t.internalError, false)
		return false
	}
	if cbID != "" {
		_ = m.api.AnswerCallbackQuery(ctx, cbID, fmt.Sprintf(stripHTML(t.cacheDiskUpdated), formatCapLabel(t, sizeBytes)), false)
	}
	return true
}

func (m *Manager) applyRAMCacheBytes(ctx context.Context, cbID string, chatID int64, _ int, lang string, sizeBytes int64) bool {
	t := getTexts(lang)
	if m.cache == nil {
		m.reportActionError(ctx, cbID, chatID, t.statusCacheOff, false)
		return false
	}
	if sizeBytes > maxRAMCacheCap {
		m.reportActionError(ctx, cbID, chatID, t.cacheRAMTooBig, true)
		return false
	}
	if err := m.cache.SetRAMMaxBytes(sizeBytes); err != nil {
		m.log.Error("resize RAM cache failed", "err", err)
		m.reportActionError(ctx, cbID, chatID, t.internalError, false)
		return false
	}
	if err := m.store.SetRAMCacheBytes(ctx, sizeBytes); err != nil {
		m.log.Error("persist RAM cache cap failed", "err", err)
		m.reportActionError(ctx, cbID, chatID, t.internalError, false)
		return false
	}
	if cbID != "" {
		_ = m.api.AnswerCallbackQuery(ctx, cbID, fmt.Sprintf(stripHTML(t.cacheRAMUpdated), formatCapLabel(t, sizeBytes)), false)
	}
	return true
}

func (m *Manager) applyStreamLimit(ctx context.Context, cbID string, chatID int64, _ int, lang string, limit int) bool {
	t := getTexts(lang)
	if err := m.store.SetMaxActiveStreams(ctx, limit); err != nil {
		m.log.Error("save max active streams failed", "err", err)
		m.reportActionError(ctx, cbID, chatID, t.internalError, false)
		return false
	}
	if m.gateway != nil {
		m.gateway.SetMaxActiveStreams(limit)
	}
	if cbID != "" {
		_ = m.api.AnswerCallbackQuery(ctx, cbID, fmt.Sprintf(stripHTML(t.limitUpdated), formatLimitLabel(t, limit)), false)
	}
	return true
}

func (m *Manager) reportActionError(ctx context.Context, cbID string, chatID int64, htmlMsg string, withCancel bool) {
	if cbID != "" {
		_ = m.api.AnswerCallbackQuery(ctx, cbID, stripHTML(htmlMsg), true)
		return
	}
	var kb *InlineKeyboardMarkup
	if withCancel {
		// Detect active chat language when possible; cancel callback handles all languages cleanly.
		kb = &InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{{{Text: "Cancel / انصراف", CallbackData: "action:cancel", IconCustomEmojiID: emojiCross}}}}
	}
	m.sendHTML(ctx, chatID, htmlMsg, kb)
}

func (m *Manager) handleExpiryCallback(ctx context.Context, cb *CallbackQuery, chatID int64, msgID int, userID int64, lang, payload string) {
	t := getTexts(lang)
	nonce, choice, ok := strings.Cut(payload, ":")
	if !ok {
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.pendingExpired, true)
		return
	}
	if choice == "cancel" {
		m.deletePending(nonce)
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.cancelled, backMenuMarkup(t, "menu:home"))
		return
	}

	sel, ok := m.getPending(nonce, userID)
	if !ok {
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.pendingExpired, true)
		return
	}

	switch choice {
	case "custom":
		m.deletePending(nonce)
		m.setSession(userID, userSession{mode: modeAwaitCustomDuration, file: sel.file})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.customDurationPrompt, cancelKeyboard(t))
		return
	case "1h", "2h", "never":
		m.deletePending(nonce)
		var expType store.ExpiryType
		switch choice {
		case "1h":
			expType = store.Expiry1H
		case "2h":
			expType = store.Expiry2H
		case "never":
			expType = store.ExpiryNever
		}
		link, err := m.store.CreateLink(ctx, store.CreateLinkParams{
			File:       sel.file,
			ExpiryType: expType,
			CreatedBy:  userID,
			Now:        m.now().UTC(),
		})
		if err != nil {
			m.log.Error("create link failed", "err", err)
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, renderIssuedLinkText(lang, link, m.pickStreamBaseURL(ctx)), issuedLinkKeyboard(t, link.ID))
	default:
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.pendingExpired, true)
	}
}

func (m *Manager) processCustomDuration(ctx context.Context, chatID, userID int64, lang string, file media.File, raw string) {
	t := getTexts(lang)
	dur, err := ParseCustomDuration(raw)
	if err != nil {
		switch {
		case errors.Is(err, ErrDurationTooShort):
			m.sendHTML(ctx, chatID, t.customDurationTooShort, cancelKeyboard(t))
		case errors.Is(err, ErrDurationTooLong):
			m.sendHTML(ctx, chatID, t.customDurationTooLong, cancelKeyboard(t))
		default:
			m.sendHTML(ctx, chatID, t.customDurationInvalid, cancelKeyboard(t))
		}
		return
	}

	m.clearSession(userID)
	link, err := m.store.CreateLink(ctx, store.CreateLinkParams{
		File:       file,
		ExpiryType: store.ExpiryCustom,
		Duration:   dur,
		CreatedBy:  userID,
		Now:        m.now().UTC(),
	})
	if err != nil {
		m.log.Error("create custom link failed", "err", err)
		m.sendHTML(ctx, chatID, t.internalError, backMenuMarkup(t, "menu:home"))
		return
	}
	m.sendHTML(ctx, chatID, renderIssuedLinkText(lang, link, m.pickStreamBaseURL(ctx)), issuedLinkKeyboard(t, link.ID))
}

func (m *Manager) handleRevokeCallback(ctx context.Context, cb *CallbackQuery, chatID int64, msgID int, lang, payload string) {
	t := getTexts(lang)
	linkID, listSuffix, fromList := strings.Cut(payload, ":p")
	revoked, err := m.store.RevokeLink(ctx, linkID, m.now().UTC())
	if err != nil {
		m.log.Error("revoke link failed", "err", err)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.internalError, true)
		return
	}
	if !revoked {
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.linkAlreadyRevoked, true)
		if fromList {
			page, _ := strconv.Atoi(listSuffix)
			m.sendActiveLinks(ctx, chatID, msgID, lang, page)
		}
		return
	}
	_ = m.api.AnswerCallbackQuery(ctx, cb.ID, t.linkRevokedDone, false)
	if fromList {
		page, _ := strconv.Atoi(listSuffix)
		m.sendActiveLinks(ctx, chatID, msgID, lang, page)
		return
	}
	m.editHTML(ctx, chatID, msgID, t.linkRevokedDone, backMenuMarkup(t, "menu:home"))
}

func (m *Manager) sendActiveLinks(ctx context.Context, chatID int64, editMsgID int, lang string, page int) {
	t := getTexts(lang)
	now := m.now().UTC()
	links, total, err := m.store.ListActiveLinks(ctx, now, linksPerPage, page*linksPerPage)
	if err != nil {
		m.log.Error("list active links failed", "err", err)
		m.deliverHTML(ctx, chatID, editMsgID, t.internalError, backMenuMarkup(t, "menu:home"))
		return
	}
	if total == 0 {
		m.deliverHTML(ctx, chatID, editMsgID, t.activeLinksEmpty, m.mainMenuMarkup(ctx, t))
		return
	}
	totalPages := (total + linksPerPage - 1) / linksPerPage
	if page >= totalPages {
		page = totalPages - 1
		links, total, err = m.store.ListActiveLinks(ctx, now, linksPerPage, page*linksPerPage)
		if err != nil {
			m.log.Error("list active links retry failed", "err", err)
			return
		}
	}

	baseURL := m.currentBaseURL(ctx)
	var b strings.Builder
	b.WriteString(fmt.Sprintf(t.activeLinksHeader, total, page+1, totalPages))
	if lang == "en" {
		b.WriteString("\n\n")
	} else {
		b.WriteString("\n‏ <b>« ════════════════════════ »</b>\n")
	}
	var rows [][]InlineKeyboardButton
	for i, l := range links {
		idx := page*linksPerPage + i + 1
		rem := formatRemaining(lang, l, now)
		if lang == "en" {
			b.WriteString(fmt.Sprintf(
				"<b>%d.</b> <code>%s</code> (%s)\n   • %s: %s (%s)\n   • <code>%s</code>\n\n",
				idx,
				html.EscapeString(l.FileName),
				formatBytes(l.FileSize),
				t.linkExpiryLabel, html.EscapeString(formatExpiryType(t, l.ExpiryType)), html.EscapeString(rem),
				html.EscapeString(l.StreamURL(baseURL)),
			))
		} else {
			b.WriteString(fmt.Sprintf(
				"‏ <tg-emoji emoji-id=\"5271837459783638319\">↔️</tg-emoji> ⌝ <b>%d.</b> <code>%s</code> (%s) ⌞ :\n\n"+
					"<tg-emoji emoji-id=\"5382194935057372936\">⏱</tg-emoji> <b>%s :</b> %s (%s)\n\n"+
					"<tg-emoji emoji-id=\"5271604874419647061\">🔗</tg-emoji> <b>لینک :</b> <code>%s</code>\n‏ <b>« ════════════════════════ »</b>\n",
				idx,
				html.EscapeString(l.FileName),
				formatBytes(l.FileSize),
				t.linkExpiryLabel, html.EscapeString(formatExpiryType(t, l.ExpiryType)), html.EscapeString(rem),
				html.EscapeString(l.StreamURL(baseURL)),
			))
		}
		label := fmt.Sprintf("%s #%d (%s)", t.btnRevoke, idx, truncateLabel(l.FileName, 20))
		rows = append(rows, []InlineKeyboardButton{
			Text:              label,
			CallbackData:      fmt.Sprintf("rev:%s:p%d", l.ID, page),
			IconCustomEmojiID: emojiTrash,
		})
	}

	var nav []InlineKeyboardButton
	if page > 0 {
		nav = append(nav, InlineKeyboardButton{Text: t.btnPrevPage, CallbackData: fmt.Sprintf("links:page:%d", page-1), IconCustomEmojiID: emojiUp})
	}
	if page+1 < totalPages {
		nav = append(nav, InlineKeyboardButton{Text: t.btnNextPage, CallbackData: fmt.Sprintf("links:page:%d", page+1), IconCustomEmojiID: emojiDown})
	}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: t.btnRevokeAll, CallbackData: "revall:ask", IconCustomEmojiID: emojiTrash},
		{Text: t.btnBack, CallbackData: "menu:home", IconCustomEmojiID: emojiHome},
	})

	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (m *Manager) sendBotsMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	statuses := m.inspector.Statuses()
	stats := m.inspector.Stats()
	conc := m.inspector.Concurrency()

	statsByID := map[int64]tgpool.BotStats{}
	for _, st := range stats {
		statsByID[st.ID] = st
	}

	var b strings.Builder
	if lang == "en" {
		b.WriteString(fmt.Sprintf("%s (%d/%d)\n", t.botsTitle, m.inspector.ReadyCount(), len(statuses)))
		b.WriteString(fmt.Sprintf("<b>%s:</b> %d\n\n", t.botsConcLabel, conc))
	} else {
		b.WriteString(fmt.Sprintf("%s (%d/%d)\n‏ <b>« ════════════════════════ »</b>\n", t.botsTitle, m.inspector.ReadyCount(), len(statuses)))
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5456140674028019486\">⚡️</tg-emoji> <b>%s :</b> %d\n‏ <b>« ════════════════════════ »</b>\n", t.botsConcLabel, conc))
	}

	hasDynamic := false
	for _, bs := range statuses {
		state := t.statusBotOffline
		stateIcon := "<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji>"
		if bs.Ready {
			state = t.statusBotReady
			stateIcon = "<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji>"
		}
		origin := t.botsConfigTag
		if bs.Dynamic {
			origin = t.botsDynamicTag
			hasDynamic = true
		}
		name := fmt.Sprintf("#%d", bs.ID)
		if bs.Username != "" {
			name = "@" + bs.Username
		}
		st := statsByID[bs.ID]
		if lang == "en" {
			b.WriteString(fmt.Sprintf("• <code>%s</code> (%s) — %s | active: %d | reads: %d (%s) | floods: %d\n",
				html.EscapeString(name), origin, state, st.Running, st.Reads, formatBytes(st.ReadBytes), st.Floods))
		} else {
			b.WriteString(fmt.Sprintf("%s <code>%s</code> (%s) — <b>%s</b> | فعال : %d | خواندن : %d (%s) | Flood : %d\n",
				stateIcon, html.EscapeString(name), origin, state, st.Running, st.Reads, formatBytes(st.ReadBytes), st.Floods))
		}
	}
	if lang != "en" {
		b.WriteString("‏ <b>« ════════════════════════ »</b>")
	}

	rows := [][]InlineKeyboardButton{
		{
			{Text: t.btnAddBot, CallbackData: "bots:add", IconCustomEmojiID: emojiPlus},
			{Text: t.btnCheckBots, CallbackData: "bots:check", IconCustomEmojiID: emojiSearch},
		},
	}
	row2 := []InlineKeyboardButton{
		{Text: fmt.Sprintf("%s (%d)", t.btnBotConc, conc), CallbackData: "bots:conc", IconCustomEmojiID: emojiBolt},
	}
	if hasDynamic {
		row2 = append(row2, InlineKeyboardButton{Text: t.btnDelBots, CallbackData: "bots:delmenu", IconCustomEmojiID: emojiTrash})
	}
	rows = append(rows, row2)
	rows = append(rows, []InlineKeyboardButton{
		{Text: t.btnRefresh, CallbackData: "menu:bots", IconCustomEmojiID: emojiRefresh},
		{Text: t.btnBack, CallbackData: "menu:home", IconCustomEmojiID: emojiHome},
	})
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (m *Manager) sendBotsCheck(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	ch, hasCh := m.currentChannel(ctx)
	if !hasCh {
		m.deliverHTML(ctx, chatID, editMsgID, t.botsCheckNoChan, backMenuMarkup(t, "menu:bots"))
		return
	}
	chkCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	checks, err := m.inspector.CheckChannelAccess(chkCtx, ch.ID)
	if err != nil {
		m.deliverHTML(ctx, chatID, editMsgID, t.internalError, backMenuMarkup(t, "menu:bots"))
		return
	}
	var b strings.Builder
	if lang == "en" {
		b.WriteString(fmt.Sprintf("%s\n<b>%s:</b> %s\n\n", t.botsCheckTitle, t.menuChannelLabel, renderChannelLabel(t, ch, true)))
	} else {
		b.WriteString(fmt.Sprintf("%s\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5424818078833715060\">📣</tg-emoji> <b>%s :</b> %s\n‏ <b>« ════════════════════════ »</b>\n", t.botsCheckTitle, t.menuChannelLabel, renderChannelLabel(t, ch, true)))
	}
	for _, c := range checks {
		name := fmt.Sprintf("#%d", c.ID)
		if c.Username != "" {
			name = "@" + c.Username
		}
		resLabel := t.botsCheckDenied
		icon := "<tg-emoji emoji-id=\"5447644880824181073\">⚠️</tg-emoji>"
		if !c.Ready {
			resLabel = t.botsCheckOffline
			icon = "<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji>"
		} else if c.Accessible {
			resLabel = t.botsCheckOK
			icon = "<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji>"
		}
		if lang == "en" {
			b.WriteString(fmt.Sprintf("• <code>%s</code> — %s\n", html.EscapeString(name), resLabel))
		} else {
			b.WriteString(fmt.Sprintf("‏ %s <code>%s</code> — <b>%s</b>\n", icon, html.EscapeString(name), resLabel))
		}
	}
	if lang != "en" {
		b.WriteString("‏ <b>« ════════════════════════ »</b>")
	}
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), backMenuMarkup(t, "menu:bots"))
}

func (m *Manager) sendBotsConcMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	cur := m.inspector.Concurrency()
	var text string
	if lang == "en" {
		text = fmt.Sprintf("%s\n\n<b>%s:</b> %d", t.botsConcTitle, t.botsConcLabel, cur)
	} else {
		text = fmt.Sprintf("%s\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5456140674028019486\">⚡️</tg-emoji> <b>%s :</b> %d", t.botsConcTitle, t.botsConcLabel, cur)
	}

	btn := func(v int) InlineKeyboardButton {
		label := strconv.Itoa(v)
		icon := emojiBolt
		if v == cur {
			label = "• " + label + " •"
			icon = emojiCheck
		}
		return InlineKeyboardButton{Text: label, CallbackData: fmt.Sprintf("bots:setconc:%d", v), IconCustomEmojiID: icon}
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(1), btn(2), btn(3)},
			{btn(4), btn(6), btn(8)},
			{{Text: t.btnBack, CallbackData: "menu:bots", IconCustomEmojiID: emojiHome}},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, text, kb)
}

func (m *Manager) sendBotsDeleteMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	var rows [][]InlineKeyboardButton
	for _, bs := range m.inspector.Statuses() {
		if !bs.Dynamic {
			continue
		}
		name := fmt.Sprintf("#%d", bs.ID)
		if bs.Username != "" {
			name = "@" + bs.Username
		}
		rows = append(rows, []InlineKeyboardButton{{
			Text:              fmt.Sprintf("%s %s", t.btnRemoveAdmin, name),
			CallbackData:      fmt.Sprintf("bots:askdel:%d", bs.ID),
			IconCustomEmojiID: emojiTrash,
		}})
	}
	if len(rows) == 0 {
		m.deliverHTML(ctx, chatID, editMsgID, t.botsDelEmpty, backMenuMarkup(t, "menu:bots"))
		return
	}
	rows = append(rows, []InlineKeyboardButton{{Text: t.btnBack, CallbackData: "menu:bots", IconCustomEmojiID: emojiHome}})
	m.deliverHTML(ctx, chatID, editMsgID, t.botsDelTitle, &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (m *Manager) sendCacheMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	if m.cache == nil {
		m.deliverHTML(ctx, chatID, editMsgID, t.cacheTitle+"\n\n• "+t.statusCacheOff, backMenuMarkup(t, "menu:home"))
		return
	}
	st := m.cache.Stats()
	avail, total, spaceErr := m.cache.DiskSpace()
	ra := 0
	if m.gateway != nil {
		ra = m.gateway.Readahead()
	}

	totalLookups := st.Hits + st.Misses
	hitPct := 0
	if totalLookups > 0 {
		hitPct = int((st.Hits * 100) / totalLookups)
	}

	var b strings.Builder
	if lang == "en" {
		b.WriteString(t.cacheTitle + "\n\n")
		b.WriteString(fmt.Sprintf("<b>%s:</b>\n%s\n<code>%s / %s</code> (%d)\n\n",
			t.cacheDiskLabel,
			renderProgressBar(lang, st.DiskUsed, st.DiskMax),
			formatBytes(st.DiskUsed), formatCapLabel(t, st.DiskMax), st.DiskBlocks,
		))
		b.WriteString(fmt.Sprintf("<b>%s:</b>\n%s\n<code>%s / %s</code> (%d)\n\n",
			t.cacheRAMLabel,
			renderProgressBar(lang, st.RAMUsed, st.RAMMax),
			formatBytes(st.RAMUsed), formatCapLabel(t, st.RAMMax), st.RAMBlocks,
		))
		b.WriteString(fmt.Sprintf("<b>%s:</b> %d%% (RAM: %d, Disk: %d, Miss: %d)\n",
			t.cacheHitRateLabel, hitPct, st.RAMHits, st.DiskHits, st.Misses))
		b.WriteString(fmt.Sprintf("<b>%s:</b> %d\n", t.cacheEvictionsLabel, st.Evictions))
		b.WriteString(fmt.Sprintf("<b>%s:</b> %d blocks\n", t.cacheReadaheadLabel, ra))
		if spaceErr == nil && total > 0 {
			b.WriteString(fmt.Sprintf("<b>%s:</b> %s / %s\n",
				t.cacheFreeSpaceLabel, formatBytes(avail), formatBytes(total)))
		}
	} else {
		b.WriteString(t.cacheTitle + " \n‏ <b>« ════════════════════════ »</b> \n")
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5462956611033117422\">📀</tg-emoji> <b>%s :</b> \n%s\n<code>%s / %s</code> (%d)\n‏ <b>« ════════════════════════ »</b> \n",
			t.cacheDiskLabel,
			renderProgressBar(lang, st.DiskUsed, st.DiskMax),
			formatBytes(st.DiskUsed), formatCapLabel(t, st.DiskMax), st.DiskBlocks,
		))
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5803401351278892713\">💻</tg-emoji> <b>%s : </b>\n%s\n<code>%s / %s</code> (%d)\n‏ <b>« ════════════════════════ »</b> \n",
			t.cacheRAMLabel,
			renderProgressBar(lang, st.RAMUsed, st.RAMMax),
			formatBytes(st.RAMUsed), formatCapLabel(t, st.RAMMax), st.RAMBlocks,
		))
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5323442290708985472\">©</tg-emoji> <b>%s :</b> %d%%\n<b> (رم :</b> %d، <b>دیسک :</b> %d، <b>خواندن از تلگرام :</b> %d)\n‏ <b>« ════════════════════════ »</b> \n",
			t.cacheHitRateLabel, hitPct, st.RAMHits, st.DiskHits, st.Misses))
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5445267414562389170\">🗑</tg-emoji> <b>%s :</b> %d\n‏ <b>« ════════════════════════ »</b> \n",
			t.cacheEvictionsLabel, st.Evictions))
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>%s :</b> %d بلوک\n‏ <b>« ════════════════════════ »</b> \n",
			t.cacheReadaheadLabel, ra))
		if spaceErr == nil && total > 0 {
			b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5332455502917949981\">🏦</tg-emoji> <b>%s :</b> %s / %s\n‏ <b>« ════════════════════════ »</b>",
				t.cacheFreeSpaceLabel, formatBytes(avail), formatBytes(total)))
		}
	}

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnDiskCache, CallbackData: "cache:diskmenu", IconCustomEmojiID: emojiChart},
				{Text: t.btnRAMCache, CallbackData: "cache:rammenu", IconCustomEmojiID: emojiBolt},
			},
			{
				{Text: fmt.Sprintf("%s (%d)", t.btnReadahead, ra), CallbackData: "cache:ramenu", IconCustomEmojiID: emojiThought},
				{Text: t.btnClearCache, CallbackData: "cache:askclear", IconCustomEmojiID: emojiTrash},
			},
			{
				{Text: t.btnRefresh, CallbackData: "menu:cache", IconCustomEmojiID: emojiRefresh},
				{Text: t.btnBack, CallbackData: "menu:home", IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), kb)
}

func (m *Manager) sendCacheDiskMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	cur := int64(0)
	if m.cache != nil {
		cur = m.cache.MaxBytes()
	}
	var text string
	if lang == "en" {
		text = fmt.Sprintf("%s\n\n<b>%s:</b> %s", t.cacheDiskTitle, t.cacheDiskLabel, formatCapLabel(t, cur))
	} else {
		text = fmt.Sprintf("%s\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>%s :</b> %s", t.cacheDiskTitle, t.cacheDiskLabel, formatCapLabel(t, cur))
	}
	btn := func(label string, mb int64) InlineKeyboardButton {
		icon := emojiChart
		if mb == 0 {
			icon = emojiProhibit
		}
		if mb<<20 == cur {
			label = "• " + label + " •"
			icon = emojiCheck
		}
		return InlineKeyboardButton{Text: label, CallbackData: fmt.Sprintf("cache:setdisk:%d", mb), IconCustomEmojiID: icon}
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn("512 MB", 512), btn("2 GB", 2048), btn("5 GB", 5120)},
			{btn("10 GB", 10240), btn("20 GB", 20480), btn("50 GB", 51200)},
			{btn(t.btnDisable, 0), {Text: t.btnCustomValue, CallbackData: "cache:diskcustom", IconCustomEmojiID: emojiPencil}},
			{{Text: t.btnBack, CallbackData: "menu:cache", IconCustomEmojiID: emojiHome}},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, text, kb)
}

func (m *Manager) sendCacheRAMMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	cur := int64(0)
	if m.cache != nil {
		cur = m.cache.Stats().RAMMax
	}
	var text string
	if lang == "en" {
		text = fmt.Sprintf("%s\n\n<b>%s:</b> %s", t.cacheRAMTitle, t.cacheRAMLabel, formatCapLabel(t, cur))
	} else {
		text = fmt.Sprintf("%s\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>%s :</b> %s", t.cacheRAMTitle, t.cacheRAMLabel, formatCapLabel(t, cur))
	}
	btn := func(label string, mb int64) InlineKeyboardButton {
		icon := emojiBolt
		if mb == 0 {
			icon = emojiProhibit
		}
		if mb<<20 == cur {
			label = "• " + label + " •"
			icon = emojiCheck
		}
		return InlineKeyboardButton{Text: label, CallbackData: fmt.Sprintf("cache:setram:%d", mb), IconCustomEmojiID: icon}
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(t.btnDisable, 0), btn("64 MB", 64), btn("128 MB", 128)},
			{btn("256 MB", 256), btn("512 MB", 512), btn("1 GB", 1024)},
			{{Text: t.btnCustomValue, CallbackData: "cache:ramcustom", IconCustomEmojiID: emojiPencil}, {Text: t.btnBack, CallbackData: "menu:cache", IconCustomEmojiID: emojiHome}},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, text, kb)
}

func (m *Manager) sendCacheReadaheadMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	cur := 0
	if m.gateway != nil {
		cur = m.gateway.Readahead()
	}
	var text string
	if lang == "en" {
		text = fmt.Sprintf("%s\n\n<b>%s:</b> %d", t.cacheReadaheadTitle, t.cacheReadaheadLabel, cur)
	} else {
		text = fmt.Sprintf("%s\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>%s :</b> %d", t.cacheReadaheadTitle, t.cacheReadaheadLabel, cur)
	}
	btn := func(n int) InlineKeyboardButton {
		label := strconv.Itoa(n)
		icon := emojiThought
		if n == 0 {
			icon = emojiProhibit
		}
		if n == cur {
			label = "• " + label + " •"
			icon = emojiCheck
		}
		return InlineKeyboardButton{Text: label, CallbackData: fmt.Sprintf("cache:setra:%d", n), IconCustomEmojiID: icon}
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(0), btn(2), btn(4)},
			{btn(8), btn(12)},
			{{Text: t.btnBack, CallbackData: "menu:cache", IconCustomEmojiID: emojiHome}},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, text, kb)
}

func (m *Manager) sendSettings(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	ch, hasCh := m.currentChannel(ctx)
	baseURL := m.currentBaseURL(ctx)
	tag := t.settingsDefaultTag
	if baseURL != m.baseURL {
		tag = t.settingsCustomTag
	}
	langName := "فارسی"
	if lang == "en" {
		langName = "English"
	}
	extras, _ := m.store.ExtraAllowedUsers(ctx)
	adminCount := len(m.primaryAdminIDs()) + len(extras)

	edgeSec := 0
	limit := 0
	if m.gateway != nil {
		edgeSec = m.gateway.EdgeCacheSeconds()
		limit = m.gateway.MaxActiveStreams()
	} else {
		edgeSec, _ = m.store.EdgeCacheSeconds(ctx, 0)
		limit, _ = m.store.MaxActiveStreams(ctx, 0)
	}

	var text string
	if lang == "en" {
		text = fmt.Sprintf(
			"%s\n\n<b>%s:</b> %s\n<b>%s:</b> <code>%s</code> (%s)\n<b>%s:</b> %s\n<b>%s:</b> %s\n<b>%s:</b> %s\n<b>%s:</b> %d",
			t.settingsTitle,
			t.menuChannelLabel, renderChannelLabel(t, ch, hasCh),
			t.menuDomainLabel, html.EscapeString(baseURL), tag,
			t.settingsEdgeLabel, html.EscapeString(formatDurationLabel(lang, edgeSec)),
			t.settingsLimitLabel, html.EscapeString(formatLimitLabel(t, limit)),
			t.settingsLangLabel, langName,
			t.settingsAdminsLabel, adminCount,
		)
	} else {
		text = fmt.Sprintf(
			"%s\n‏ <b>« ════════════════════════ »</b> \n"+
				"<tg-emoji emoji-id=\"5424818078833715060\">📣</tg-emoji> <b>%s :</b> %s\n‏ <b>« ════════════════════════ »</b> \n"+
				"<tg-emoji emoji-id=\"5282843764451195532\">🖥</tg-emoji> <b>%s :</b> <code>%s</code> (%s)\n‏ <b>« ════════════════════════ »</b> \n"+
				"<tg-emoji emoji-id=\"5251203410396458957\">🛡</tg-emoji> <b>%s :</b> %s\n‏ <b>« ════════════════════════ »</b> \n"+
				"<tg-emoji emoji-id=\"5210956306952758910\">👀</tg-emoji> <b>%s :</b> %s\n‏ <b>« ════════════════════════ »</b> \n"+
				"<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>%s :</b> %s\n‏ <b>« ════════════════════════ »</b> \n"+
				"<tg-emoji emoji-id=\"5341715473882955310\">⚙️</tg-emoji> <b>%s :</b> %d\n‏ <b>« ════════════════════════ »</b>",
			t.settingsTitle,
			t.menuChannelLabel, renderChannelLabel(t, ch, hasCh),
			t.menuDomainLabel, html.EscapeString(baseURL), tag,
			t.settingsEdgeLabel, html.EscapeString(formatDurationLabel(lang, edgeSec)),
			t.settingsLimitLabel, html.EscapeString(formatLimitLabel(t, limit)),
			t.settingsLangLabel, langName,
			t.settingsAdminsLabel, adminCount,
		)
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnSetChannel, CallbackData: "menu:channel", IconCustomEmojiID: emojiMegaphone},
				{Text: t.btnDomain, CallbackData: "menu:domain", IconCustomEmojiID: emojiMonitor},
			},
			{
				{Text: t.btnRelays, CallbackData: "menu:relays", IconCustomEmojiID: emojiRocket},
				{Text: t.btnEdgeCache, CallbackData: "menu:edge", IconCustomEmojiID: emojiShield},
			},
			{
				{Text: t.btnStreamLimit, CallbackData: "menu:limit", IconCustomEmojiID: emojiEyes},
				{Text: t.btnAdmins, CallbackData: "menu:admins", IconCustomEmojiID: emojiGem},
			},
			{
				{Text: t.btnLanguage, CallbackData: "menu:lang", IconCustomEmojiID: emojiCurrency},
				{Text: t.btnBack, CallbackData: "menu:home", IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, text, kb)
}

func (m *Manager) sendEdgeMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	cur := 0
	if m.gateway != nil {
		cur = m.gateway.EdgeCacheSeconds()
	} else {
		cur, _ = m.store.EdgeCacheSeconds(ctx, 0)
	}
	var text string
	if lang == "en" {
		text = fmt.Sprintf("%s\n\n<b>%s:</b> %s\n\n%s", t.edgeTitle, t.settingsEdgeLabel, formatDurationLabel(lang, cur), t.edgeHint)
	} else {
		text = fmt.Sprintf("%s \n‏ <b>« ════════════════════════ »</b> \n\n<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>وضعیت %s :</b> %s\n\n‏ <b>« ════════════════════════ »</b> \n%s", t.edgeTitle, t.settingsEdgeLabel, formatDurationLabel(lang, cur), t.edgeHint)
	}
	btn := func(sec int) InlineKeyboardButton {
		label := formatDurationLabel(lang, sec)
		icon := emojiShield
		if sec == 0 {
			label = t.btnDisable
			icon = emojiProhibit
		}
		if sec == cur {
			label = "• " + label + " •"
			icon = emojiCheck
		}
		return InlineKeyboardButton{Text: label, CallbackData: fmt.Sprintf("edge:set:%d", sec), IconCustomEmojiID: icon}
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(0), btn(300), btn(3600)},
			{btn(21600), btn(86400)},
			{{Text: t.btnBack, CallbackData: "menu:settings", IconCustomEmojiID: emojiHome}},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, text, kb)
}

func (m *Manager) sendLimitMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	cur := 0
	if m.gateway != nil {
		cur = m.gateway.MaxActiveStreams()
	} else {
		cur, _ = m.store.MaxActiveStreams(ctx, 0)
	}
	var text string
	if lang == "en" {
		text = fmt.Sprintf("%s\n\n<b>%s:</b> %s\n\n%s", t.limitTitle, t.settingsLimitLabel, formatLimitLabel(t, cur), t.limitHint)
	} else {
		text = fmt.Sprintf("%s\n‏ <b>« ════════════════════════ »</b> \n\n<tg-emoji emoji-id=\"5264919878082509254\">▶️</tg-emoji> <b>%s :</b> %s\n‏\n‏ <b>« ════════════════════════ »</b> \n%s", t.limitTitle, t.settingsLimitLabel, formatLimitLabel(t, cur), t.limitHint)
	}
	btn := func(val int) InlineKeyboardButton {
		label := strconv.Itoa(val)
		icon := emojiEyes
		if val == 0 {
			label = t.btnUnlimited
			icon = emojiComet
		}
		if val == cur {
			label = "• " + label + " •"
			icon = emojiCheck
		}
		return InlineKeyboardButton{Text: label, CallbackData: fmt.Sprintf("limit:set:%d", val), IconCustomEmojiID: icon}
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{btn(0), btn(50), btn(150)},
			{btn(300), btn(500), btn(1000)},
			{{Text: t.btnCustomValue, CallbackData: "limit:custom", IconCustomEmojiID: emojiPencil}, {Text: t.btnBack, CallbackData: "menu:settings", IconCustomEmojiID: emojiHome}},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, text, kb)
}

func (m *Manager) sendDomainMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	activeURL := m.currentBaseURL(ctx)
	var text string
	if lang == "en" {
		text = fmt.Sprintf(
			"%s\n\n<b>%s:</b>\n<code>%s</code>\n\n<b>%s:</b>\n<code>%s</code>\n\n%s",
			t.domainTitle,
			t.domainActiveLabel, html.EscapeString(activeURL),
			t.domainDefLabel, html.EscapeString(m.baseURL),
			t.domainHint,
		)
	} else {
		text = fmt.Sprintf(
			"%s\n‏ <b>« ════════════════════════ »</b> \n"+
				"<tg-emoji emoji-id=\"5271604874419647061\">🔗</tg-emoji> <b>%s :</b>\n<code>%s</code>\n‏ <b>« ════════════════════════ »</b> \n"+
				"<tg-emoji emoji-id=\"5416041192905265756\">🏠</tg-emoji> <b>%s :</b>\n<code>%s</code>\n‏ <b>« ════════════════════════ »</b> \n%s",
			t.domainTitle,
			t.domainActiveLabel, html.EscapeString(activeURL),
			t.domainDefLabel, html.EscapeString(m.baseURL),
			t.domainHint,
		)
	}
	var rows [][]InlineKeyboardButton
	row1 := []InlineKeyboardButton{{Text: t.btnSetDomain, CallbackData: "domain:set", IconCustomEmojiID: emojiPencil}}
	if activeURL != m.baseURL {
		row1 = append(row1, InlineKeyboardButton{Text: t.btnResetDomain, CallbackData: "domain:reset", IconCustomEmojiID: emojiRefresh})
	}
	rows = append(rows, row1)
	rows = append(rows, []InlineKeyboardButton{{Text: t.btnBack, CallbackData: "menu:settings", IconCustomEmojiID: emojiHome}})
	m.deliverHTML(ctx, chatID, editMsgID, text, &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (m *Manager) pickStreamBaseURL(ctx context.Context) string {
	mode, _ := m.store.RelayMode(ctx)
	if mode == store.RelayModeRoundRobin {
		relays, err := m.store.ListRelays(ctx)
		if err == nil {
			var active []store.RelayNode
			for _, r := range relays {
				if r.Enabled {
					active = append(active, r)
				}
			}
			if len(active) > 0 {
				idx := int((m.rrCounter.Add(1) - 1) % uint64(len(active)))
				return active[idx].BaseURL
			}
		}
	}
	return m.currentBaseURL(ctx)
}

func parseRelayInput(raw string) (name, baseURL string, err error) {
	fields := strings.Fields(strings.TrimSpace(raw))
	if len(fields) == 0 {
		return "", "", errors.New("empty relay input")
	}
	if len(fields) == 1 {
		baseURL = fields[0]
	} else if strings.HasPrefix(strings.ToLower(fields[0]), "http://") || strings.HasPrefix(strings.ToLower(fields[0]), "https://") {
		baseURL = fields[0]
		name = strings.Join(fields[1:], " ")
	} else {
		baseURL = fields[len(fields)-1]
		name = strings.Join(fields[:len(fields)-1], " ")
	}
	clean := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	u, perr := url.Parse(clean)
	if perr != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", "", errors.New("invalid relay URL")
	}
	if strings.TrimSpace(name) == "" {
		name = u.Host
	}
	return strings.TrimSpace(name), clean, nil
}

func (m *Manager) probeRelayHealth(ctx context.Context, baseURL string) (bool, time.Duration, string) {
	probe := func(target string) (int, time.Duration, error) {
		start := time.Now()
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
		if err != nil {
			return 0, 0, err
		}
		resp, err := m.relayHTTP.Do(req)
		elapsed := time.Since(start)
		if err != nil {
			return 0, elapsed, err
		}
		resp.Body.Close()
		return resp.StatusCode, elapsed, nil
	}

	base := strings.TrimRight(baseURL, "/")
	code, lat, err := probe(base + "/healthz?deep=1")
	if err == nil && code == http.StatusNotFound {
		code, lat, err = probe(base + "/healthz")
	}
	if err != nil {
		return false, lat, "unreachable"
	}
	if code == http.StatusNoContent || code == http.StatusOK {
		return true, lat, ""
	}
	return false, lat, fmt.Sprintf("HTTP %d", code)
}

func (m *Manager) processAddRelayInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	name, cleanURL, err := parseRelayInput(raw)
	if err != nil {
		m.sendHTML(ctx, chatID, t.relaysInvalid, cancelKeyboard(t))
		return
	}

	probeCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	ok, lat, detail := m.probeRelayHealth(probeCtx, cleanURL)
	cancel()

	probeStr := fmt.Sprintf(t.relaysOffline, html.EscapeString(detail))
	if ok {
		probeStr = fmt.Sprintf(t.relaysOnline, lat.Milliseconds())
	}

	node, inserted, err := m.store.AddRelay(ctx, name, cleanURL, m.now().UTC())
	if err != nil {
		m.log.Error("save relay failed", "err", err)
		m.sendHTML(ctx, chatID, t.internalError, backMenuMarkup(t, "menu:relays"))
		return
	}
	m.clearSession(userID)

	var text string
	if inserted {
		text = fmt.Sprintf(t.relaysAdded, html.EscapeString(node.Name), html.EscapeString(node.BaseURL), probeStr)
	} else {
		text = fmt.Sprintf(t.relaysDuplicate, html.EscapeString(node.BaseURL), probeStr)
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnCheckRelays, CallbackData: "relays:check", IconCustomEmojiID: emojiSearch},
				{Text: t.btnBack, CallbackData: "menu:relays", IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.sendHTML(ctx, chatID, text, kb)
}

func (m *Manager) sendRelaysMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	relays, err := m.store.ListRelays(ctx)
	if err != nil {
		m.log.Error("list relays failed", "err", err)
		m.deliverHTML(ctx, chatID, editMsgID, t.internalError, backMenuMarkup(t, "menu:settings"))
		return
	}
	mode, _ := m.store.RelayMode(ctx)
	modeStr := t.relaysModeSingle
	if mode == store.RelayModeRoundRobin {
		modeStr = t.relaysModeRR
	}
	curBase := m.currentBaseURL(ctx)

	var b strings.Builder
	if lang == "en" {
		b.WriteString(t.relaysTitle + "\n\n")
		b.WriteString(fmt.Sprintf("<b>%s:</b> %s\n", t.relaysModeLabel, html.EscapeString(modeStr)))
		b.WriteString(fmt.Sprintf("<b>%s:</b> <code>%s</code>\n\n", t.domainActiveLabel, html.EscapeString(curBase)))
	} else {
		b.WriteString(t.relaysTitle + "\n‏ <b>« ════════════════════════ »</b> \n")
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5197371802136892976\">⛏</tg-emoji> <b>%s :</b> %s\n\n", t.relaysModeLabel, html.EscapeString(modeStr)))
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5224450179368767019\">🌎</tg-emoji> <b>%s :</b> <code>%s</code>\n‏ <b>« ════════════════════════ »</b> \n", t.domainActiveLabel, html.EscapeString(curBase)))
	}

	rows := [][]InlineKeyboardButton{
		{
			{Text: t.btnAddRelay, CallbackData: "relays:add", IconCustomEmojiID: emojiPlus},
			{Text: t.btnCheckRelays, CallbackData: "relays:check", IconCustomEmojiID: emojiSearch},
		},
	}

	if len(relays) == 0 {
		b.WriteString(t.relaysEmpty)
	} else {
		rows = append(rows, []InlineKeyboardButton{{Text: t.btnRelayMode, CallbackData: "relays:togglemode", IconCustomEmojiID: emojiRefresh}})
		for _, r := range relays {
			stateTag := t.relaysDisabledTag
			stateIcon := "<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji>"
			if r.Enabled {
				stateTag = t.relaysEnabledTag
				stateIcon = "<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji>"
			}
			activeMark := ""
			if r.BaseURL == curBase && mode == store.RelayModeSingle {
				activeMark = " ★"
			}
			if lang == "en" {
				b.WriteString(fmt.Sprintf("• <b>%s</b> (%s)%s\n  <code>%s</code>\n",
					html.EscapeString(r.Name), stateTag, activeMark, html.EscapeString(r.BaseURL)))
			} else {
				b.WriteString(fmt.Sprintf("%s <b>%s</b> (%s)%s\n  <code>%s</code>\n",
					stateIcon, html.EscapeString(r.Name), stateTag, activeMark, html.EscapeString(r.BaseURL)))
			}

			shortName := truncateLabel(r.Name, 14)
			toggleLabel := t.relaysDisabledTag
			toggleIcon := emojiNoEntry
			if !r.Enabled {
				toggleLabel = t.relaysEnabledTag
				toggleIcon = emojiGreenDot
			}
			rows = append(rows, []InlineKeyboardButton{
				{Text: t.btnRelayUse + " (" + shortName + ")", CallbackData: fmt.Sprintf("relays:use:%d", r.ID), IconCustomEmojiID: emojiPlay},
				{Text: toggleLabel, CallbackData: fmt.Sprintf("relays:toggle:%d", r.ID), IconCustomEmojiID: toggleIcon},
				{Text: t.btnRemoveAdmin, CallbackData: fmt.Sprintf("relays:del:%d", r.ID), IconCustomEmojiID: emojiTrash},
			})
		}
	}

	rows = append(rows, []InlineKeyboardButton{
		{Text: t.btnRefresh, CallbackData: "menu:relays", IconCustomEmojiID: emojiRefresh},
		{Text: t.btnBack, CallbackData: "menu:settings", IconCustomEmojiID: emojiHome},
	})
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (m *Manager) sendRelaysCheck(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	relays, _ := m.store.ListRelays(ctx)

	type probeResult struct {
		label  string
		ok     bool
		lat    time.Duration
		detail string
	}
	results := make([]probeResult, 1+len(relays))
	probeCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ok, lat, detail := m.probeRelayHealth(probeCtx, m.baseURL)
		results[0] = probeResult{label: t.relaysOriginTag + " (" + m.baseURL + ")", ok: ok, lat: lat, detail: detail}
	}()
	for i, r := range relays {
		wg.Add(1)
		go func(idx int, node store.RelayNode) {
			defer wg.Done()
			ok, lat, detail := m.probeRelayHealth(probeCtx, node.BaseURL)
			results[idx+1] = probeResult{label: node.Name + " (" + node.BaseURL + ")", ok: ok, lat: lat, detail: detail}
		}(i, r)
	}
	wg.Wait()

	var b strings.Builder
	if lang == "en" {
		b.WriteString(t.relaysCheckTitle + "\n\n")
	} else {
		b.WriteString(t.relaysCheckTitle + "\n‏ <b>« ════════════════════════ »</b>\n")
	}
	for _, r := range results {
		status := fmt.Sprintf(t.relaysOffline, html.EscapeString(r.detail))
		icon := "<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji>"
		if r.ok {
			status = fmt.Sprintf(t.relaysOnline, r.lat.Milliseconds())
			icon = "<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji>"
		}
		if lang == "en" {
			b.WriteString(fmt.Sprintf("• <b>%s</b>\n  %s\n", html.EscapeString(r.label), status))
		} else {
			b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5447410659077661506\">🌐</tg-emoji> <b>%s</b>\n%s <b>وضعیت :</b> %s\n‏ <b>« ════════════════════════ »</b>\n", html.EscapeString(r.label), icon, status))
		}
	}
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), backMenuMarkup(t, "menu:relays"))
}

func (m *Manager) sendAdminsMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	primaries := m.primaryAdminIDs()
	extras, err := m.store.ExtraAllowedUsers(ctx)
	if err != nil {
		m.log.Error("read extra allowed users failed", "err", err)
	}

	var b strings.Builder
	b.WriteString(t.adminsTitle)
	if lang == "en" {
		b.WriteString("\n\n")
		for _, id := range primaries {
			b.WriteString(fmt.Sprintf("• <code>%d</code> — %s\n", id, t.adminsPrimaryTag))
		}
	} else {
		b.WriteString("\n‏ <b>« ════════════════════════ »</b> \n")
		for _, id := range primaries {
			b.WriteString(fmt.Sprintf("‏<tg-emoji emoji-id=\"5427168083074628963\">💎</tg-emoji> <code>%d</code> — %s\n", id, t.adminsPrimaryTag))
		}
		b.WriteString("‏ <b>« ════════════════════════ »</b> \n")
	}
	var rows [][]InlineKeyboardButton
	if len(extras) == 0 {
		b.WriteString(t.adminsExtraEmpty)
	} else {
		for _, id := range extras {
			if lang == "en" {
				b.WriteString(fmt.Sprintf("• <code>%d</code>\n", id))
			} else {
				b.WriteString(fmt.Sprintf("‏<tg-emoji emoji-id=\"5427168083074628963\">💎</tg-emoji> <code>%d</code>\n", id))
			}
			rows = append(rows, []InlineKeyboardButton{{
				Text:              fmt.Sprintf("%s %d", t.btnRemoveAdmin, id),
				CallbackData:      fmt.Sprintf("admins:del:%d", id),
				IconCustomEmojiID: emojiTrash,
			}})
		}
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: t.btnAddAdmin, CallbackData: "admins:add", IconCustomEmojiID: emojiPlus},
		{Text: t.btnBack, CallbackData: "menu:settings", IconCustomEmojiID: emojiHome},
	})
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (m *Manager) sendStatus(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	now := m.now().UTC()
	uptime := formatUptime(lang, now.Sub(m.startedAt))

	var b strings.Builder
	if lang == "en" {
		b.WriteString(t.statusTitle + "\n\n")
		b.WriteString(fmt.Sprintf("<b>%s:</b> %s\n", t.statusUptimeLabel, html.EscapeString(uptime)))
	} else {
		b.WriteString(t.statusTitle + "\n‏ <b>« ════════════════════════ »</b> \n")
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji> <b>%s :</b> %s\n‏ <b>« ════════════════════════ »</b> \n\n", t.statusUptimeLabel, html.EscapeString(uptime)))
	}

	if m.gateway != nil {
		gm := m.gateway.Metrics()
		limit := m.gateway.MaxActiveStreams()
		limitStr := formatLimitLabel(t, limit)
		if lang == "en" {
			b.WriteString("\n" + t.statusStreamHdr + "\n")
			b.WriteString(fmt.Sprintf("• Viewers: %d active (peak %d, cap %s)\n• Speed: %s | Served: %s\n• Rejected (503): %d | Upstream errors: %d\n",
				gm.ActiveStreams, gm.PeakStreams, limitStr, formatMbps(gm.BytesPerSec), formatBytes(gm.BytesServed), gm.RejectedLimit, gm.UpstreamErrors))
		} else {
			b.WriteString(t.statusStreamHdr + "\n‏ <b>« ════════════════════════ »</b> \n")
			b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5210956306952758910\">👀</tg-emoji> <b>بیننده‌ها : </b>%d فعال (<b>اوج</b> %d، سقف %s)\n"+
				"<tg-emoji emoji-id=\"5224607267797606837\">☄️</tg-emoji> <b>سرعت خروجی :</b> %s\n "+
				"<tg-emoji emoji-id=\"5206607081334906820\">✔️</tg-emoji> <b>ارسال‌شده :</b> %s\n"+
				"<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>ردشده</b> (<code>503</code>) <b>: </b>%d \n"+
				"<tg-emoji emoji-id=\"5420323339723881652\">⚠️</tg-emoji> <b>خطای تلگرام : </b>%d\n‏ <b>« ════════════════════════ »</b> \n\n",
				gm.ActiveStreams, gm.PeakStreams, limitStr, formatMbps(gm.BytesPerSec), formatBytes(gm.BytesServed), gm.RejectedLimit, gm.UpstreamErrors))
		}
	}

	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	if lang == "en" {
		b.WriteString("\n" + t.statusProcRAMHdr + "\n")
		b.WriteString(fmt.Sprintf("• Go Heap: %s (Sys: %s)\n", formatBytes(int64(ms.HeapAlloc)), formatBytes(int64(ms.Sys))))
		if m.cache != nil {
			if avail, total, err := m.cache.DiskSpace(); err == nil && total > 0 {
				b.WriteString(fmt.Sprintf("• Disk Free: %s / %s\n", formatBytes(avail), formatBytes(total)))
			}
		}
	} else {
		b.WriteString(t.statusProcRAMHdr + "\n‏ <b>« ════════════════════════ »</b> \n")
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>Go Heap :</b> %s (Sys : %s)\n", formatBytes(int64(ms.HeapAlloc)), formatBytes(int64(ms.Sys))))
		if m.cache != nil {
			if avail, total, err := m.cache.DiskSpace(); err == nil && total > 0 {
				b.WriteString(fmt.Sprintf("\n<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>فضای آزاد دیسک :</b> %s <b>از</b> %s\n", formatBytes(avail), formatBytes(total)))
			}
		}
		b.WriteString("‏ <b>« ════════════════════════ »</b> \n")
	}

	statuses := m.inspector.Statuses()
	stats := m.inspector.Stats()
	statsByID := map[int64]tgpool.BotStats{}
	for _, st := range stats {
		statsByID[st.ID] = st
	}
	if lang == "en" {
		b.WriteString("\n" + t.statusBotsHeader + "\n")
	} else {
		b.WriteString(t.statusBotsHeader + "\n")
	}
	for _, bs := range statuses {
		state := t.statusBotOffline
		botIcon := "<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji>"
		if bs.Ready {
			state = t.statusBotReady
			botIcon = "<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji>"
		}
		name := fmt.Sprintf("#%d", bs.ID)
		if bs.Username != "" {
			name = "@" + bs.Username
		}
		st := statsByID[bs.ID]
		if lang == "en" {
			b.WriteString(fmt.Sprintf("• <code>%s</code> — %s | reads: %d (%s) | floods: %d\n",
				html.EscapeString(name), state, st.Reads, formatBytes(st.ReadBytes), st.Floods))
		} else {
			b.WriteString(fmt.Sprintf("%s <code>%s</code> — %s | خواندن : %d (%s) | Flood : %d\n",
				botIcon, html.EscapeString(name), state, st.Reads, formatBytes(st.ReadBytes), st.Floods))
		}
	}
	if lang != "en" {
		b.WriteString("\n‏ <b>« ════════════════════════ »</b> \n\n")
	}

	if lang == "en" {
		b.WriteString("\n" + t.statusCacheHeader + "\n")
	} else {
		b.WriteString(t.statusCacheHeader + "\n‏ <b>« ════════════════════════ »</b> \n")
	}
	if m.cache == nil {
		b.WriteString("• " + t.statusCacheOff + "\n")
	} else {
		cs := m.cache.Stats()
		totalLookups := cs.Hits + cs.Misses
		hitPct := 0
		if totalLookups > 0 {
			hitPct = int((cs.Hits * 100) / totalLookups)
		}
		if lang == "en" {
			b.WriteString(fmt.Sprintf("• Disk: %s / %s (%d blocks) %s\n• RAM: %s / %s (%d blocks) | Hit ratio: %d%%\n",
				formatBytes(cs.DiskUsed), formatBytes(cs.DiskMax), cs.DiskBlocks, renderProgressBar(lang, cs.DiskUsed, cs.DiskMax),
				formatBytes(cs.RAMUsed), formatCapLabel(t, cs.RAMMax), cs.RAMBlocks, hitPct))
		} else {
			b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5467538555158943525\">💭</tg-emoji> <b>دیسک : </b>%s / %s (%d بلوک) %s\n"+
				"<tg-emoji emoji-id=\"5323442290708985472\">©</tg-emoji> <b>رم :</b> %s / %s (%d بلوک)\n"+
				"<tg-emoji emoji-id=\"5451882707875276247\">🕯</tg-emoji> <b>نرخ اصابت :</b> %d%%\n‏ <b>« ════════════════════════ »</b> \n\n",
				formatBytes(cs.DiskUsed), formatBytes(cs.DiskMax), cs.DiskBlocks, renderProgressBar(lang, cs.DiskUsed, cs.DiskMax),
				formatBytes(cs.RAMUsed), formatCapLabel(t, cs.RAMMax), cs.RAMBlocks, hitPct))
		}
	}

	linkStats, err := m.store.LinkStats(ctx, now)
	if err == nil {
		if lang == "en" {
			b.WriteString("\n" + t.statusLinksHeader + "\n")
			b.WriteString(fmt.Sprintf("• Active: %d | Expired: %d | Revoked: %d | Total: %d",
				linkStats.Active, linkStats.Expired, linkStats.Revoked, linkStats.Total))
		} else {
			b.WriteString(t.statusLinksHeader + "\n ‏ <b>« ════════════════════════ »</b> \n")
			b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji> <b>فعال :</b> %d\n"+
				"<tg-emoji emoji-id=\"5411225014148014586\">🔴</tg-emoji> <b>منقضی :</b> %d\n"+
				"<tg-emoji emoji-id=\"5210952531676504517\">❌</tg-emoji> <b>لغوشده :</b> %d\n"+
				"<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>کل :</b> %d",
				linkStats.Active, linkStats.Expired, linkStats.Revoked, linkStats.Total))
		}
	}

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnRefresh, CallbackData: "menu:status", IconCustomEmojiID: emojiRefresh},
				{Text: t.btnCache, CallbackData: "menu:cache", IconCustomEmojiID: emojiChart},
			},
			{
				{Text: t.btnBots, CallbackData: "menu:bots", IconCustomEmojiID: emojiBot},
				{Text: t.btnBack, CallbackData: "menu:home", IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), kb)
}

func (m *Manager) sendMainMenu(ctx context.Context, chatID int64, lang string) {
	m.deliverHTML(ctx, chatID, 0, m.renderMainMenuText(ctx, lang), m.mainMenuMarkup(ctx, getTexts(lang)))
}

func (m *Manager) editMainMenu(ctx context.Context, chatID int64, msgID int, lang string) {
	m.deliverHTML(ctx, chatID, msgID, m.renderMainMenuText(ctx, lang), m.mainMenuMarkup(ctx, getTexts(lang)))
}

func (m *Manager) renderMainMenuText(ctx context.Context, lang string) string {
	t := getTexts(lang)
	ch, ok := m.currentChannel(ctx)
	statuses := m.inspector.Statuses()
	stats, err := m.store.LinkStats(ctx, m.now().UTC())
	activeCount := 0
	if err == nil {
		activeCount = stats.Active
	}

	var b strings.Builder
	if lang == "en" {
		b.WriteString(t.menuTitle + "\n\n")
		b.WriteString(fmt.Sprintf("<b>%s:</b> %s\n", t.menuChannelLabel, renderChannelLabel(t, ch, ok)))
		if m.gateway != nil {
			gm := m.gateway.Metrics()
			b.WriteString(fmt.Sprintf("<b>%s:</b> %d (%s)\n", t.menuViewersLabel, gm.ActiveStreams, formatMbps(gm.BytesPerSec)))
		}
		b.WriteString(fmt.Sprintf("<b>%s:</b> %d / %d\n", t.menuBotsLabel, m.inspector.ReadyCount(), len(statuses)))
		if m.cache != nil {
			cs := m.cache.Stats()
			b.WriteString(fmt.Sprintf("<b>%s:</b> %s (%s / %s)\n", t.menuCacheLabel, renderProgressBar(lang, cs.DiskUsed, cs.DiskMax), formatBytes(cs.DiskUsed), formatCapLabel(t, cs.DiskMax)))
		}
		b.WriteString(fmt.Sprintf("<b>%s:</b> %d\n", t.menuLinksLabel, activeCount))
		b.WriteString(fmt.Sprintf("<b>%s:</b> <code>%s</code>\n\n", t.menuDomainLabel, html.EscapeString(m.currentBaseURL(ctx))))
		b.WriteString(t.menuHint)
		return b.String()
	}

	viewersVal := "0 (0.0 Mbps)"
	if m.gateway != nil {
		gm := m.gateway.Metrics()
		viewersVal = fmt.Sprintf("%d (%s)", gm.ActiveStreams, formatMbps(gm.BytesPerSec))
	}
	cacheVal := t.statusCacheOff
	if m.cache != nil {
		cs := m.cache.Stats()
		cacheVal = fmt.Sprintf("%s (%s / %s)", renderProgressBar(lang, cs.DiskUsed, cs.DiskMax), formatBytes(cs.DiskUsed), formatCapLabel(t, cs.DiskMax))
	}
	sepMenu := "‏<b> 《 ═══════════════════════ 》</b>"
	b.WriteString(t.menuTitle + "\n\n" + sepMenu + "\n")
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5424818078833715060\">📣</tg-emoji> <b>%s :</b> %s\n%s\n", t.menuChannelLabel, renderChannelLabel(t, ch, ok), sepMenu))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5210956306952758910\">👀</tg-emoji> <b>%s :</b> %s\n‏<b> 《 ═══════════════════════</b> <b>》</b>\n", t.menuViewersLabel, viewersVal))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5906719881960628094\">🤖</tg-emoji> <b>%s :</b> %d / %d\n%s\n", t.menuBotsLabel, m.inspector.ReadyCount(), len(statuses), sepMenu))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5334544901428229844\">ℹ️</tg-emoji> <b>%s :</b> %s\n%s\n", t.menuCacheLabel, cacheVal, sepMenu))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5447410659077661506\">🌐</tg-emoji> <b>%s :</b> %d\n%s\n", t.menuLinksLabel, activeCount, sepMenu))
	b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5282843764451195532\">🖥</tg-emoji>  <b>%s :</b> <code>%s</code>\n%s\n\n", t.menuDomainLabel, html.EscapeString(m.currentBaseURL(ctx)), sepMenu))
	b.WriteString(t.menuHint)
	return b.String()
}

func (m *Manager) mainMenuMarkup(ctx context.Context, t texts) *InlineKeyboardMarkup {
	stats, err := m.store.LinkStats(ctx, m.now().UTC())
	linksLabel := t.btnActiveLinks
	if err == nil && stats.Active > 0 {
		linksLabel = fmt.Sprintf("%s (%d)", t.btnActiveLinks, stats.Active)
	}
	botsLabel := fmt.Sprintf("%s (%d/%d)", t.btnBots, m.inspector.ReadyCount(), len(m.inspector.Statuses()))

	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnNewLink, CallbackData: "menu:newlink", IconCustomEmojiID: emojiLink},
				{Text: linksLabel, CallbackData: "links:page:0", IconCustomEmojiID: emojiGlobe},
			},
			{
				{Text: botsLabel, CallbackData: "menu:bots", IconCustomEmojiID: emojiBot},
				{Text: t.btnCache, CallbackData: "menu:cache", IconCustomEmojiID: emojiChart},
			},
			{
				{Text: t.btnSettings, CallbackData: "menu:settings", IconCustomEmojiID: emojiGear},
				{Text: t.btnStatus, CallbackData: "menu:status", IconCustomEmojiID: emojiCandle},
			},
			{
				{Text: t.btnAPIKeys, CallbackData: "menu:api", IconCustomEmojiID: emojiGame},
				{Text: t.btnHelp, CallbackData: "menu:help", IconCustomEmojiID: emojiBookmark},
			},
		},
	}
}

func (m *Manager) botDisplayLabel(botID int64) string {
	for _, st := range m.inspector.Statuses() {
		if st.ID == botID && st.Username != "" {
			return "@" + st.Username
		}
	}
	return fmt.Sprintf("#%d", botID)
}

func formatCapLabel(t texts, bytes int64) string {
	if bytes <= 0 {
		return t.settingsOffLabel
	}
	return formatBytes(bytes)
}

func formatLimitLabel(t texts, limit int) string {
	if limit <= 0 {
		return t.settingsUnlimLabel
	}
	return strconv.Itoa(limit)
}

func stripHTML(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	inTag := false
	for _, r := range s {
		switch r {
		case '<':
			inTag = true
		case '>':
			inTag = false
		default:
			if !inTag {
				b.WriteRune(r)
			}
		}
	}
	return strings.TrimSpace(b.String())
}

func (m *Manager) deliverHTML(ctx context.Context, chatID int64, editMsgID int, text string, kb *InlineKeyboardMarkup) {
	if editMsgID > 0 {
		m.editHTML(ctx, chatID, editMsgID, text, kb)
	} else {
		m.sendHTML(ctx, chatID, text, kb)
	}
}

func (m *Manager) sendHTML(ctx context.Context, chatID int64, text string, kb *InlineKeyboardMarkup) {
	if _, err := m.api.SendMessage(ctx, SendMessageRequest{
		ChatID:                chatID,
		Text:                  text,
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
		ReplyMarkup:           kb,
	}); err != nil {
		m.log.Warn("sendMessage failed", "err", err)
	}
}

func (m *Manager) editHTML(ctx context.Context, chatID int64, msgID int, text string, kb *InlineKeyboardMarkup) {
	if err := m.api.EditMessageText(ctx, EditMessageRequest{
		ChatID:                chatID,
		MessageID:             msgID,
		Text:                  text,
		ParseMode:             "HTML",
		DisableWebPagePreview: true,
		ReplyMarkup:           kb,
	}); err != nil {
		m.log.Warn("editMessageText failed", "err", err)
	}
}

func (m *Manager) setSession(userID int64, s userSession) {
	s.expiresAt = m.now().UTC().Add(stateTTL)
	m.mu.Lock()
	m.sessions[userID] = s
	m.mu.Unlock()
}

func (m *Manager) getSession(userID int64) (userSession, bool) {
	now := m.now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[userID]
	if !ok || now.After(s.expiresAt) {
		delete(m.sessions, userID)
		return userSession{}, false
	}
	return s, true
}

func (m *Manager) clearSession(userID int64) {
	m.mu.Lock()
	delete(m.sessions, userID)
	m.mu.Unlock()
}

func (m *Manager) putPending(userID int64, f media.File) string {
	var raw [8]byte
	_, _ = rand.Read(raw[:])
	nonce := hex.EncodeToString(raw[:])
	now := m.now().UTC()
	m.mu.Lock()
	for k, v := range m.pending {
		if now.After(v.expiresAt) {
			delete(m.pending, k)
		}
	}
	m.pending[nonce] = pendingSelection{
		userID:    userID,
		file:      f,
		expiresAt: now.Add(pendingTTL),
	}
	m.mu.Unlock()
	return nonce
}

func (m *Manager) getPending(nonce string, userID int64) (pendingSelection, bool) {
	now := m.now().UTC()
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.pending[nonce]
	if !ok || s.userID != userID || now.After(s.expiresAt) {
		if ok && now.After(s.expiresAt) {
			delete(m.pending, nonce)
		}
		return pendingSelection{}, false
	}
	return s, true
}

func (m *Manager) deletePending(nonce string) {
	m.mu.Lock()
	delete(m.pending, nonce)
	m.mu.Unlock()
}

func langKeyboard(t texts) *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "فارسی", CallbackData: "lang:fa", IconCustomEmojiID: emojiSparkles},
				{Text: "English", CallbackData: "lang:en", IconCustomEmojiID: emojiGlobe},
			},
			{
				{Text: t.btnBack, CallbackData: "menu:settings", IconCustomEmojiID: emojiHome},
			},
		},
	}
}

func expiryKeyboard(t texts, nonce string) *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnExp1H, CallbackData: "exp:" + nonce + ":1h", IconCustomEmojiID: emojiHourglass},
				{Text: t.btnExp2H, CallbackData: "exp:" + nonce + ":2h", IconCustomEmojiID: emojiHourglass},
			},
			{
				{Text: t.btnExpCustom, CallbackData: "exp:" + nonce + ":custom", IconCustomEmojiID: emojiPencil},
				{Text: t.btnExpNever, CallbackData: "exp:" + nonce + ":never", IconCustomEmojiID: emojiComet},
			},
			{
				{Text: t.btnCancel, CallbackData: "exp:" + nonce + ":cancel", IconCustomEmojiID: emojiCross},
			},
		},
	}
}

func issuedLinkKeyboard(t texts, linkID string) *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{{Text: t.btnRevoke, CallbackData: "rev:" + linkID, IconCustomEmojiID: emojiTrash}},
			{{Text: t.btnActiveLinks, CallbackData: "links:page:0", IconCustomEmojiID: emojiGlobe}, {Text: t.btnBack, CallbackData: "menu:home", IconCustomEmojiID: emojiHome}},
		},
	}
}

func confirmKeyboard(t texts, yesCallback, noCallback string) *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnConfirmYes, CallbackData: yesCallback, IconCustomEmojiID: emojiCheck},
				{Text: t.btnConfirmNo, CallbackData: noCallback, IconCustomEmojiID: emojiCross},
			},
		},
	}
}

func cancelKeyboard(t texts) *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{{Text: t.btnCancel, CallbackData: "action:cancel", IconCustomEmojiID: emojiCross}},
		},
	}
}

func backMenuMarkup(t texts, target string) *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{{Text: t.btnBack, CallbackData: target, IconCustomEmojiID: emojiHome}},
		},
	}
}

func splitCommand(text string) (cmd, arg string) {
	first, rest, _ := strings.Cut(strings.TrimSpace(text), " ")
	cmd = strings.TrimPrefix(first, "/")
	if at := strings.IndexByte(cmd, '@'); at >= 0 {
		cmd = cmd[:at]
	}
	return strings.ToLower(strings.TrimSpace(cmd)), strings.TrimSpace(rest)
}

func truncateLabel(s string, maxRunes int) string {
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	return string(r[:maxRunes-1]) + "…"
}

func sleepCtx(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
	case <-ctx.Done():
	}
}
