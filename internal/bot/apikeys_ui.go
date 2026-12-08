package bot

import (
	"context"
	"fmt"
	"html"
	"strconv"
	"strings"
	"time"

	"space-stream-bot/internal/config"
	"space-stream-bot/internal/store"
)

const apiKeysPerPage = 5

func (m *Manager) currentAPIEndpoint(ctx context.Context) (baseURL, prefix, fullURL string) {
	baseURL, err := m.store.APIBaseURL(ctx, m.baseURL)
	if err != nil || baseURL == "" {
		baseURL = m.currentBaseURL(ctx)
	}
	prefix = m.store.APIPrefix(ctx)
	return baseURL, prefix, strings.TrimRight(baseURL, "/") + prefix
}

func cancelAPIKeyboard(t texts) *InlineKeyboardMarkup {
	return &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{{Text: t.btnCancel, CallbackData: "menu:api", IconCustomEmojiID: emojiCross}},
		},
	}
}

func (m *Manager) handleAPICallback(ctx context.Context, cb *CallbackQuery, chatID int64, msgID int, userID int64, lang, data string) {
	t := getTexts(lang)
	switch {
	case data == "menu:api":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendAPIMenu(ctx, chatID, msgID, lang)

	case data == "api:create":
		m.setSession(userID, userSession{mode: modeAwaitAPIKeyName})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.apiCreatePrompt, cancelAPIKeyboard(t))

	case strings.HasPrefix(data, "api:list:"):
		page, _ := strconv.Atoi(strings.TrimPrefix(data, "api:list:"))
		if page < 0 {
			page = 0
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendAPIKeysList(ctx, chatID, msgID, lang, page)

	case data == "api:endpoint":
		m.clearSession(userID)
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendAPIEndpointMenu(ctx, chatID, msgID, lang)

	case data == "api:seturl":
		m.setSession(userID, userSession{mode: modeAwaitAPIBaseURL})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.apiBaseURLPrompt, cancelAPIKeyboard(t))

	case data == "api:reseturl":
		m.clearSession(userID)
		if err := m.store.SetAPIBaseURL(ctx, ""); err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.internalError), true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiEndpointReset), false)
		m.sendAPIEndpointMenu(ctx, chatID, msgID, lang)

	case data == "api:setprefix":
		m.setSession(userID, userSession{mode: modeAwaitAPIPrefix})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.apiPrefixPrompt, cancelAPIKeyboard(t))

	case strings.HasPrefix(data, "apikey:view:"):
		keyID := strings.TrimPrefix(data, "apikey:view:")
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendAPIKeyDetail(ctx, chatID, msgID, lang, keyID)

	case strings.HasPrefix(data, "apikey:reveal:"):
		keyID := strings.TrimPrefix(data, "apikey:reveal:")
		secret, err := m.store.RevealAPIKeySecret(ctx, keyID)
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		kb := backMenuMarkup(t, "apikey:view:"+keyID)
		var revText string
		if lang == "en" {
			revText = fmt.Sprintf("<code>%s</code>", html.EscapeString(secret))
		} else {
			revText = fmt.Sprintf("<tg-emoji emoji-id=\"5296369303661067030\">🔒</tg-emoji> <b>کلید کامل API :</b>\n‏ <b>« ════════════════════════ »</b>\n<code>%s</code>\n‏ <b>« ════════════════════════ »</b>", html.EscapeString(secret))
		}
		m.editHTML(ctx, chatID, msgID, revText, kb)

	case strings.HasPrefix(data, "apikey:ban:"):
		keyID := strings.TrimPrefix(data, "apikey:ban:")
		ok, err := m.store.SetAPIKeyBanned(ctx, keyID, true)
		if err != nil || !ok {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiBannedDone), false)
		m.sendAPIKeyDetail(ctx, chatID, msgID, lang, keyID)

	case strings.HasPrefix(data, "apikey:unban:"):
		keyID := strings.TrimPrefix(data, "apikey:unban:")
		ok, err := m.store.SetAPIKeyBanned(ctx, keyID, false)
		if err != nil || !ok {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiUnbannedDone), false)
		m.sendAPIKeyDetail(ctx, chatID, msgID, lang, keyID)

	case strings.HasPrefix(data, "apikey:freeze:"):
		keyID := strings.TrimPrefix(data, "apikey:freeze:")
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendAPIKeyFreezeMenu(ctx, chatID, msgID, lang, keyID)

	case strings.HasPrefix(data, "apikey:setfreeze:"):
		rest := strings.TrimPrefix(data, "apikey:setfreeze:")
		keyID, durStr, ok := strings.Cut(rest, ":")
		if !ok {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		if durStr == "custom" {
			m.setSession(userID, userSession{mode: modeAwaitAPIFreezeCustom, apiKeyID: keyID})
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
			m.editHTML(ctx, chatID, msgID, t.apiFreezeCustomPrmpt, cancelAPIKeyboard(t))
			return
		}
		dur, err := ParseCustomDuration(durStr)
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.customDurationInvalid), true)
			return
		}
		until := m.now().UTC().Add(dur)
		updated, err := m.store.SetAPIKeyFrozen(ctx, keyID, &until)
		if err != nil || !updated {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, fmt.Sprintf(stripHTML(t.apiFrozenDone), until.Format("2006-01-02 15:04 UTC")), false)
		m.sendAPIKeyDetail(ctx, chatID, msgID, lang, keyID)

	case strings.HasPrefix(data, "apikey:unfreeze:"):
		keyID := strings.TrimPrefix(data, "apikey:unfreeze:")
		updated, err := m.store.SetAPIKeyFrozen(ctx, keyID, nil)
		if err != nil || !updated {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiUnfrozenDone), false)
		m.sendAPIKeyDetail(ctx, chatID, msgID, lang, keyID)

	case strings.HasPrefix(data, "apikey:limits:"):
		keyID := strings.TrimPrefix(data, "apikey:limits:")
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendAPIKeyLimitsMenu(ctx, chatID, msgID, lang, keyID)

	case strings.HasPrefix(data, "apikey:limwin:"):
		rest := strings.TrimPrefix(data, "apikey:limwin:")
		keyID, win, ok := strings.Cut(rest, ":")
		if !ok {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.sendAPIKeyWindowLimitsMenu(ctx, chatID, msgID, lang, keyID, win)

	case strings.HasPrefix(data, "apikey:limask:"):
		rest := strings.TrimPrefix(data, "apikey:limask:")
		parts := strings.Split(rest, ":")
		if len(parts) != 3 {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		m.setSession(userID, userSession{
			mode:      modeAwaitAPILimitValue,
			apiKeyID:  parts[0],
			apiWin:    parts[1],
			apiMetric: parts[2],
		})
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, t.apiLimitValPrompt, cancelAPIKeyboard(t))

	case strings.HasPrefix(data, "apikey:askdel:"):
		keyID := strings.TrimPrefix(data, "apikey:askdel:")
		k, err := m.store.GetAPIKey(ctx, keyID)
		if err != nil {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
		m.editHTML(ctx, chatID, msgID, fmt.Sprintf(t.apiDelConfirm, html.EscapeString(k.Name)), confirmKeyboard(t, "apikey:del:"+keyID, "apikey:view:"+keyID))

	case strings.HasPrefix(data, "apikey:del:"):
		keyID := strings.TrimPrefix(data, "apikey:del:")
		deleted, err := m.store.DeleteAPIKey(ctx, keyID)
		if err != nil || !deleted {
			_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiKeyNotFound), true)
			return
		}
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, stripHTML(t.apiDeletedDone), false)
		m.sendAPIKeysList(ctx, chatID, msgID, lang, 0)

	default:
		_ = m.api.AnswerCallbackQuery(ctx, cb.ID, "", false)
	}
}

func (m *Manager) sendAPIMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	now := m.now().UTC()
	_, _, fullURL := m.currentAPIEndpoint(ctx)
	sum, err := m.store.APIKeySummaryStats(ctx, now)
	if err != nil {
		m.log.Error("api summary failed", "err", err)
	}

	var b strings.Builder
	if lang == "en" {
		b.WriteString(t.apiTitle + "\n\n")
		b.WriteString(fmt.Sprintf("<b>%s:</b>\n<code>%s</code>\n\n", t.apiEndpointLabel, html.EscapeString(fullURL)))
		b.WriteString(fmt.Sprintf("<b>%s:</b> %d total (Active: %d, Frozen: %d, Banned: %d)\n",
			t.apiKeysCountLabel, sum.TotalKeys, sum.ActiveKeys, sum.FrozenKeys, sum.BannedKeys))
		b.WriteString(fmt.Sprintf("<b>%s:</b> %d requests (rebs) • %d files • %s\n",
			t.apiTotalUsageLabel, sum.TotalReqs, sum.TotalFiles, formatBytes(sum.TotalBytes)))
	} else {
		b.WriteString(fmt.Sprintf(
			"<tg-emoji emoji-id=\"5361741454685256344\">🎮</tg-emoji> <b>پنل اتوماسیون و مدیریت API</b>\n"+
				"‏ <b>« ════════════════════════ »</b>\n"+
				"<b>اندپوینت فعال API :</b>\n<code>%s</code>\n"+
				"‏ <b>« ════════════════════════ »</b>\n"+
				"<tg-emoji emoji-id=\"5451882707875276247\">🕯</tg-emoji> <b>کلیدهای API</b>\n"+
				"<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>کل</b> : %d\n"+
				"<tg-emoji emoji-id=\"5416081784641168838\">🟢</tg-emoji> <b>فعال</b> : %d\n"+
				"<tg-emoji emoji-id=\"5431895003821513760\">❄️</tg-emoji> <b>فریز</b> : %d\n"+
				"<tg-emoji emoji-id=\"5260293700088511294\">⛔️</tg-emoji> <b>مسدود</b> : %d\n"+
				"<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>مصرف کل :</b> %d درخواست (Rebs) • %d فایل • %s\n"+
				"‏ <b>« ════════════════════════ »</b>",
			html.EscapeString(fullURL),
			sum.TotalKeys, sum.ActiveKeys, sum.FrozenKeys, sum.BannedKeys,
			sum.TotalReqs, sum.TotalFiles, formatBytes(sum.TotalBytes),
		))
	}

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnAPICreate, CallbackData: "api:create", IconCustomEmojiID: emojiPlus},
				{Text: fmt.Sprintf("%s (%d)", t.btnAPIUsageList, sum.TotalKeys), CallbackData: "api:list:0", IconCustomEmojiID: emojiChartUp},
			},
			{
				{Text: t.btnAPIEndpoint, CallbackData: "api:endpoint", IconCustomEmojiID: emojiMonitor},
				{Text: t.btnRefresh, CallbackData: "menu:api", IconCustomEmojiID: emojiRefresh},
			},
			{
				{Text: t.btnBack, CallbackData: "menu:home", IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), kb)
}

func (m *Manager) sendAPIEndpointMenu(ctx context.Context, chatID int64, editMsgID int, lang string) {
	t := getTexts(lang)
	baseURL, prefix, fullURL := m.currentAPIEndpoint(ctx)
	var text string
	if lang == "en" {
		text = fmt.Sprintf(
			"%s\n\n<b>%s:</b>\n<code>%s</code>\n\n<b>%s:</b> <code>%s</code>",
			t.apiEndpointTitle,
			t.apiEndpointLabel, html.EscapeString(fullURL),
			t.apiPrefixLabel, html.EscapeString(prefix),
		)
	} else {
		text = fmt.Sprintf(
			"%s\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5271604874419647061\">🔗</tg-emoji> <b>%s :</b>\n<code>%s</code>\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5397782960512444700\">📌</tg-emoji> <b>%s :</b> <code>%s</code>\n‏ <b>« ════════════════════════ »</b>",
			t.apiEndpointTitle,
			t.apiEndpointLabel, html.EscapeString(fullURL),
			t.apiPrefixLabel, html.EscapeString(prefix),
		)
	}
	row1 := []InlineKeyboardButton{
		{Text: t.btnAPISetBaseURL, CallbackData: "api:seturl", IconCustomEmojiID: emojiPencil},
		{Text: t.btnAPISetPrefix, CallbackData: "api:setprefix", IconCustomEmojiID: emojiPin},
	}
	rows := [][]InlineKeyboardButton{row1}
	if baseURL != m.currentBaseURL(ctx) {
		rows = append(rows, []InlineKeyboardButton{{Text: t.btnAPIResetURL, CallbackData: "api:reseturl", IconCustomEmojiID: emojiRefresh}})
	}
	rows = append(rows, []InlineKeyboardButton{{Text: t.btnBack, CallbackData: "menu:api", IconCustomEmojiID: emojiHome}})
	m.deliverHTML(ctx, chatID, editMsgID, text, &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (m *Manager) processCreateAPIKeyInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	name := strings.TrimSpace(raw)
	if name == "" {
		m.sendHTML(ctx, chatID, t.apiCreatePrompt, cancelAPIKeyboard(t))
		return
	}
	k, plain, err := m.store.CreateAPIKey(ctx, store.CreateAPIKeyParams{
		Name:      name,
		CreatedBy: userID,
		Now:       m.now().UTC(),
	})
	if err != nil {
		m.log.Error("create api key failed", "err", err)
		m.sendHTML(ctx, chatID, t.internalError, backMenuMarkup(t, "menu:api"))
		return
	}
	m.clearSession(userID)
	_, _, fullURL := m.currentAPIEndpoint(ctx)
	msg := fmt.Sprintf(
		t.apiCreatedSuccess,
		html.EscapeString(k.Name),
		html.EscapeString(plain),
		html.EscapeString(fullURL),
		html.EscapeString(fullURL),
		html.EscapeString(plain),
	)
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnAPILimits, CallbackData: "apikey:limits:" + k.ID, IconCustomEmojiID: emojiWarn},
				{Text: t.btnAPIUsageList, CallbackData: "api:list:0", IconCustomEmojiID: emojiChartUp},
			},
			{
				{Text: t.btnBack, CallbackData: "menu:api", IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.sendHTML(ctx, chatID, msg, kb)
}

func (m *Manager) processAPIBaseURLInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	cleaned := strings.TrimRight(strings.TrimSpace(raw), "/")
	if cleaned == "" {
		m.sendHTML(ctx, chatID, t.apiEndpointInvalid, cancelAPIKeyboard(t))
		return
	}
	if err := m.store.SetAPIBaseURL(ctx, cleaned); err != nil {
		m.sendHTML(ctx, chatID, t.apiEndpointInvalid, cancelAPIKeyboard(t))
		return
	}
	m.clearSession(userID)
	_, _, fullURL := m.currentAPIEndpoint(ctx)
	m.sendHTML(ctx, chatID, fmt.Sprintf(t.apiEndpointUpdated, html.EscapeString(fullURL)), backMenuMarkup(t, "api:endpoint"))
}

func (m *Manager) processAPIPrefixInput(ctx context.Context, chatID, userID int64, lang, raw string) {
	t := getTexts(lang)
	if _, err := m.store.SetAPIPrefix(ctx, raw); err != nil {
		m.sendHTML(ctx, chatID, t.apiEndpointInvalid, cancelAPIKeyboard(t))
		return
	}
	m.clearSession(userID)
	_, _, fullURL := m.currentAPIEndpoint(ctx)
	m.sendHTML(ctx, chatID, fmt.Sprintf(t.apiEndpointUpdated, html.EscapeString(fullURL)), backMenuMarkup(t, "api:endpoint"))
}

func (m *Manager) sendAPIKeysList(ctx context.Context, chatID int64, editMsgID int, lang string, page int) {
	t := getTexts(lang)
	now := m.now().UTC()
	keys, err := m.store.ListAPIKeys(ctx)
	if err != nil {
		m.deliverHTML(ctx, chatID, editMsgID, t.internalError, backMenuMarkup(t, "menu:api"))
		return
	}
	if len(keys) == 0 {
		kb := &InlineKeyboardMarkup{
			InlineKeyboard: [][]InlineKeyboardButton{
				{{Text: t.btnAPICreate, CallbackData: "api:create", IconCustomEmojiID: emojiPlus}},
				{{Text: t.btnBack, CallbackData: "menu:api", IconCustomEmojiID: emojiHome}},
			},
		}
		m.deliverHTML(ctx, chatID, editMsgID, t.apiEmpty, kb)
		return
	}

	totalPages := (len(keys) + apiKeysPerPage - 1) / apiKeysPerPage
	if page >= totalPages {
		page = totalPages - 1
	}
	start := page * apiKeysPerPage
	end := min(start+apiKeysPerPage, len(keys))

	var b strings.Builder
	if lang == "en" {
		b.WriteString(fmt.Sprintf("%s (%d)\n\n", t.apiTitle, len(keys)))
	} else {
		b.WriteString(fmt.Sprintf("%s (%d)\n‏ <b>« ════════════════════════ »</b>\n", t.apiTitle, len(keys)))
	}
	var rows [][]InlineKeyboardButton
	for i := start; i < end; i++ {
		k := keys[i]
		u, _ := m.store.GetAPIKeyUsage(ctx, k.ID, now)
		stLabel := formatAPIKeyStatus(t, k, now)
		prefixShort := k.KeyPrefix
		if len(prefixShort) > 8 {
			prefixShort = prefixShort[:8]
		}
		if lang == "en" {
			b.WriteString(fmt.Sprintf("<b>%d. %s</b> (<code>%s</code>)\n   • Status: %s\n   • Today: %d reqs, %d files, %s | Total: %d reqs, %s\n\n",
				i+1, html.EscapeString(k.Name), html.EscapeString(k.KeyPrefix), stLabel,
				u.Daily.Requests, u.Daily.Files, formatBytes(u.Daily.Bytes), u.Total.Requests, formatBytes(u.Total.Bytes)))
		} else {
			b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>%d. %s</b> (<code>%s</code>)\n   • <b>وضعیت :</b> %s\n   • <b>امروز :</b> %d درخواست، %d فایل، %s | <b>کل :</b> %d درخواست، %s\n‏ <b>« ════════════════════════ »</b>\n",
				i+1, html.EscapeString(k.Name), html.EscapeString(k.KeyPrefix), stLabel,
				u.Daily.Requests, u.Daily.Files, formatBytes(u.Daily.Bytes), u.Total.Requests, formatBytes(u.Total.Bytes)))
		}
		btnIcon := emojiGreenDot
		if k.Banned {
			btnIcon = emojiNoEntry
		} else if k.IsFrozen(now) {
			btnIcon = emojiSnow
		}
		rows = append(rows, []InlineKeyboardButton{{
			Text:              fmt.Sprintf("%d. %s (%s)", i+1, truncateLabel(k.Name, 18), prefixShort),
			CallbackData:      "apikey:view:" + k.ID,
			IconCustomEmojiID: btnIcon,
		}})
	}

	var nav []InlineKeyboardButton
	if page > 0 {
		nav = append(nav, InlineKeyboardButton{Text: t.btnPrevPage, CallbackData: fmt.Sprintf("api:list:%d", page-1), IconCustomEmojiID: emojiUp})
	}
	if page+1 < totalPages {
		nav = append(nav, InlineKeyboardButton{Text: t.btnNextPage, CallbackData: fmt.Sprintf("api:list:%d", page+1), IconCustomEmojiID: emojiDown})
	}
	if len(nav) > 0 {
		rows = append(rows, nav)
	}
	rows = append(rows, []InlineKeyboardButton{
		{Text: t.btnAPICreate, CallbackData: "api:create", IconCustomEmojiID: emojiPlus},
		{Text: t.btnBack, CallbackData: "menu:api", IconCustomEmojiID: emojiHome},
	})
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), &InlineKeyboardMarkup{InlineKeyboard: rows})
}

func (m *Manager) sendAPIKeyDetail(ctx context.Context, chatID int64, editMsgID int, lang, keyID string) {
	t := getTexts(lang)
	now := m.now().UTC()
	k, err := m.store.GetAPIKey(ctx, keyID)
	if err != nil {
		m.deliverHTML(ctx, chatID, editMsgID, t.apiKeyNotFound, backMenuMarkup(t, "api:list:0"))
		return
	}
	u, _ := m.store.GetAPIKeyUsage(ctx, k.ID, now)
	stLabel := formatAPIKeyStatus(t, k, now)

	fmtCap := func(used, lim int64, isBytes bool) string {
		usedStr := strconv.FormatInt(used, 10)
		limStr := "∞"
		if isBytes {
			usedStr = formatBytes(used)
			if lim > 0 {
				limStr = formatBytes(lim)
			}
		} else if lim > 0 {
			limStr = strconv.FormatInt(lim, 10)
		}
		return usedStr + "/" + limStr
	}

	var b strings.Builder
	if lang == "en" {
		b.WriteString(fmt.Sprintf("<b>API Key: %s</b>\n", html.EscapeString(k.Name)))
		b.WriteString(fmt.Sprintf("<code>%s</code> • %s\n\n", html.EscapeString(k.KeyPrefix), stLabel))
		b.WriteString("<b>Usage & Quotas (Used / Limit):</b>\n")
		b.WriteString(fmt.Sprintf("• <b>Daily:</b> Rebs %s | Files %s | Space %s\n",
			fmtCap(u.Daily.Requests, k.Limits.DailyRequests, false),
			fmtCap(u.Daily.Files, k.Limits.DailyFiles, false),
			fmtCap(u.Daily.Bytes, k.Limits.DailyBytes, true)))
		b.WriteString(fmt.Sprintf("• <b>Weekly:</b> Rebs %s | Files %s | Space %s\n",
			fmtCap(u.Weekly.Requests, k.Limits.WeeklyRequests, false),
			fmtCap(u.Weekly.Files, k.Limits.WeeklyFiles, false),
			fmtCap(u.Weekly.Bytes, k.Limits.WeeklyBytes, true)))
		b.WriteString(fmt.Sprintf("• <b>Monthly:</b> Rebs %s | Files %s | Space %s\n",
			fmtCap(u.Monthly.Requests, k.Limits.MonthlyRequests, false),
			fmtCap(u.Monthly.Files, k.Limits.MonthlyFiles, false),
			fmtCap(u.Monthly.Bytes, k.Limits.MonthlyBytes, true)))
		b.WriteString(fmt.Sprintf("• <b>All-Time:</b> %d rebs | %d files | %s\n",
			u.Total.Requests, u.Total.Files, formatBytes(u.Total.Bytes)))
	} else {
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5296369303661067030\">🔒</tg-emoji> <b>کلید API : %s</b>\n", html.EscapeString(k.Name)))
		b.WriteString(fmt.Sprintf("<code>%s</code> • %s\n‏ <b>« ════════════════════════ »</b>\n", html.EscapeString(k.KeyPrefix), stLabel))
		b.WriteString("<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>مصرف و محدودیت‌ها (مصرف‌شده / سقف مجاز) :</b>\n")
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5413879192267805083\">🗓</tg-emoji> <b>روزانه :</b> درخواست %s | فایل %s | فضا %s\n",
			fmtCap(u.Daily.Requests, k.Limits.DailyRequests, false),
			fmtCap(u.Daily.Files, k.Limits.DailyFiles, false),
			fmtCap(u.Daily.Bytes, k.Limits.DailyBytes, true)))
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5413879192267805083\">🗓</tg-emoji> <b>هفتگی :</b> درخواست %s | فایل %s | فضا %s\n",
			fmtCap(u.Weekly.Requests, k.Limits.WeeklyRequests, false),
			fmtCap(u.Weekly.Files, k.Limits.WeeklyFiles, false),
			fmtCap(u.Weekly.Bytes, k.Limits.WeeklyBytes, true)))
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5413879192267805083\">🗓</tg-emoji> <b>ماهانه :</b> درخواست %s | فایل %s | فضا %s\n‏ <b>« ════════════════════════ »</b>\n",
			fmtCap(u.Monthly.Requests, k.Limits.MonthlyRequests, false),
			fmtCap(u.Monthly.Files, k.Limits.MonthlyFiles, false),
			fmtCap(u.Monthly.Bytes, k.Limits.MonthlyBytes, true)))
		b.WriteString(fmt.Sprintf("<tg-emoji emoji-id=\"5244837092042750681\">📈</tg-emoji> <b>کل مصرف :</b> %d درخواست | %d فایل | %s\n‏ <b>« ════════════════════════ »</b>",
			u.Total.Requests, u.Total.Files, formatBytes(u.Total.Bytes)))
	}

	banBtn := InlineKeyboardButton{Text: t.btnAPIBan, CallbackData: "apikey:ban:" + k.ID, IconCustomEmojiID: emojiNoEntry}
	if k.Banned {
		banBtn = InlineKeyboardButton{Text: t.btnAPIUnban, CallbackData: "apikey:unban:" + k.ID, IconCustomEmojiID: emojiGreenDot}
	}
	freezeBtn := InlineKeyboardButton{Text: t.btnAPIFreeze, CallbackData: "apikey:freeze:" + k.ID, IconCustomEmojiID: emojiSnow}
	if k.IsFrozen(now) {
		freezeBtn = InlineKeyboardButton{Text: t.btnAPIUnfreeze, CallbackData: "apikey:unfreeze:" + k.ID, IconCustomEmojiID: emojiGreenDot}
	}

	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnAPILimits, CallbackData: "apikey:limits:" + k.ID, IconCustomEmojiID: emojiWarn},
				{Text: t.btnAPIReveal, CallbackData: "apikey:reveal:" + k.ID, IconCustomEmojiID: emojiLock},
			},
			{
				freezeBtn,
				banBtn,
			},
			{
				{Text: t.btnAPIDelete, CallbackData: "apikey:askdel:" + k.ID, IconCustomEmojiID: emojiTrash},
				{Text: t.btnBack, CallbackData: "api:list:0", IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, strings.TrimSpace(b.String()), kb)
}

func (m *Manager) sendAPIKeyFreezeMenu(ctx context.Context, chatID int64, editMsgID int, lang, keyID string) {
	t := getTexts(lang)
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: "1h", CallbackData: "apikey:setfreeze:" + keyID + ":1h", IconCustomEmojiID: emojiHourglass},
				{Text: "6h", CallbackData: "apikey:setfreeze:" + keyID + ":6h", IconCustomEmojiID: emojiHourglass},
				{Text: "24h", CallbackData: "apikey:setfreeze:" + keyID + ":24h", IconCustomEmojiID: emojiHourglass},
			},
			{
				{Text: "7d", CallbackData: "apikey:setfreeze:" + keyID + ":7d", IconCustomEmojiID: emojiCalendar},
				{Text: t.btnCustomValue, CallbackData: "apikey:setfreeze:" + keyID + ":custom", IconCustomEmojiID: emojiPencil},
			},
			{
				{Text: t.btnBack, CallbackData: "apikey:view:" + keyID, IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, t.apiFreezeTitle, kb)
}

func (m *Manager) processAPIFreezeCustomInput(ctx context.Context, chatID, userID int64, lang, keyID, raw string) {
	t := getTexts(lang)
	dur, err := ParseCustomDuration(raw)
	if err != nil {
		m.sendHTML(ctx, chatID, t.customDurationInvalid, cancelAPIKeyboard(t))
		return
	}
	until := m.now().UTC().Add(dur)
	updated, err := m.store.SetAPIKeyFrozen(ctx, keyID, &until)
	if err != nil || !updated {
		m.clearSession(userID)
		m.sendHTML(ctx, chatID, t.apiKeyNotFound, backMenuMarkup(t, "api:list:0"))
		return
	}
	m.clearSession(userID)
	m.sendHTML(ctx, chatID, fmt.Sprintf(t.apiFrozenDone, until.Format("2006-01-02 15:04 UTC")), backMenuMarkup(t, "apikey:view:"+keyID))
}

func (m *Manager) sendAPIKeyLimitsMenu(ctx context.Context, chatID int64, editMsgID int, lang, keyID string) {
	t := getTexts(lang)
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{
				{Text: t.btnWinDaily, CallbackData: "apikey:limwin:" + keyID + ":daily", IconCustomEmojiID: emojiCalendar},
				{Text: t.btnWinWeekly, CallbackData: "apikey:limwin:" + keyID + ":weekly", IconCustomEmojiID: emojiCalendar},
			},
			{
				{Text: t.btnWinMonthly, CallbackData: "apikey:limwin:" + keyID + ":monthly", IconCustomEmojiID: emojiCalendar},
				{Text: t.btnBack, CallbackData: "apikey:view:" + keyID, IconCustomEmojiID: emojiHome},
			},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, t.apiLimitsTitle, kb)
}

func (m *Manager) sendAPIKeyWindowLimitsMenu(ctx context.Context, chatID int64, editMsgID int, lang, keyID, win string) {
	t := getTexts(lang)
	k, err := m.store.GetAPIKey(ctx, keyID)
	if err != nil {
		m.deliverHTML(ctx, chatID, editMsgID, t.apiKeyNotFound, backMenuMarkup(t, "api:list:0"))
		return
	}
	var (
		winLabel string
		reqLim   int64
		fileLim  int64
		bytesLim int64
	)
	switch win {
	case "daily":
		winLabel = t.btnWinDaily
		reqLim, fileLim, bytesLim = k.Limits.DailyRequests, k.Limits.DailyFiles, k.Limits.DailyBytes
	case "weekly":
		winLabel = t.btnWinWeekly
		reqLim, fileLim, bytesLim = k.Limits.WeeklyRequests, k.Limits.WeeklyFiles, k.Limits.WeeklyBytes
	default:
		win = "monthly"
		winLabel = t.btnWinMonthly
		reqLim, fileLim, bytesLim = k.Limits.MonthlyRequests, k.Limits.MonthlyFiles, k.Limits.MonthlyBytes
	}

	fmtNum := func(v int64) string {
		if v <= 0 {
			return t.settingsUnlimLabel
		}
		return strconv.FormatInt(v, 10)
	}
	fmtSpace := func(v int64) string {
		if v <= 0 {
			return t.settingsUnlimLabel
		}
		return formatBytes(v)
	}

	var text string
	if lang == "en" {
		text = fmt.Sprintf(
			"%s\n\n• <b>%s:</b> %s\n• <b>%s:</b> %s\n• <b>%s:</b> %s",
			fmt.Sprintf(t.apiLimitWinTitle, html.EscapeString(winLabel)),
			t.btnMetricReqs, fmtNum(reqLim),
			t.btnMetricFiles, fmtNum(fileLim),
			t.btnMetricSpace, fmtSpace(bytesLim),
		)
	} else {
		text = fmt.Sprintf(
			"%s\n‏ <b>« ════════════════════════ »</b>\n<tg-emoji emoji-id=\"5456140674028019486\">⚡️</tg-emoji> <b>%s :</b> %s\n<tg-emoji emoji-id=\"5222444124698853913\">🔖</tg-emoji> <b>%s :</b> %s\n<tg-emoji emoji-id=\"5231200819986047254\">📊</tg-emoji> <b>%s :</b> %s\n‏ <b>« ════════════════════════ »</b>",
			fmt.Sprintf(t.apiLimitWinTitle, html.EscapeString(winLabel)),
			t.btnMetricReqs, fmtNum(reqLim),
			t.btnMetricFiles, fmtNum(fileLim),
			t.btnMetricSpace, fmtSpace(bytesLim),
		)
	}
	kb := &InlineKeyboardMarkup{
		InlineKeyboard: [][]InlineKeyboardButton{
			{{Text: t.btnMetricReqs, CallbackData: fmt.Sprintf("apikey:limask:%s:%s:req", keyID, win), IconCustomEmojiID: emojiBolt}},
			{{Text: t.btnMetricFiles, CallbackData: fmt.Sprintf("apikey:limask:%s:%s:files", keyID, win), IconCustomEmojiID: emojiBookmark}},
			{{Text: t.btnMetricSpace, CallbackData: fmt.Sprintf("apikey:limask:%s:%s:bytes", keyID, win), IconCustomEmojiID: emojiChart}},
			{{Text: t.btnBack, CallbackData: "apikey:limits:" + keyID, IconCustomEmojiID: emojiHome}},
		},
	}
	m.deliverHTML(ctx, chatID, editMsgID, text, kb)
}

func (m *Manager) processAPILimitValueInput(ctx context.Context, chatID, userID int64, lang, keyID, win, metric, raw string) {
	t := getTexts(lang)
	k, err := m.store.GetAPIKey(ctx, keyID)
	if err != nil {
		m.clearSession(userID)
		m.sendHTML(ctx, chatID, t.apiKeyNotFound, backMenuMarkup(t, "api:list:0"))
		return
	}

	var val int64
	if metric == "bytes" {
		val, err = parseSizeInput(raw, 1<<30)
		if err != nil || val < 0 {
			m.sendHTML(ctx, chatID, t.apiLimitInvalid, cancelAPIKeyboard(t))
			return
		}
	} else {
		norm := strings.TrimSpace(config.NormalizeDigits(raw))
		val, err = strconv.ParseInt(norm, 10, 64)
		if err != nil || val < 0 {
			m.sendHTML(ctx, chatID, t.apiLimitInvalid, cancelAPIKeyboard(t))
			return
		}
	}

	lim := k.Limits
	switch win + ":" + metric {
	case "daily:req":
		lim.DailyRequests = val
	case "weekly:req":
		lim.WeeklyRequests = val
	case "monthly:req":
		lim.MonthlyRequests = val
	case "daily:files":
		lim.DailyFiles = val
	case "weekly:files":
		lim.WeeklyFiles = val
	case "monthly:files":
		lim.MonthlyFiles = val
	case "daily:bytes":
		lim.DailyBytes = val
	case "weekly:bytes":
		lim.WeeklyBytes = val
	case "monthly:bytes":
		lim.MonthlyBytes = val
	}

	if _, err := m.store.UpdateAPIKeyLimits(ctx, keyID, lim); err != nil {
		m.log.Error("update api key limits failed", "err", err)
		m.sendHTML(ctx, chatID, t.internalError, backMenuMarkup(t, "apikey:view:"+keyID))
		return
	}
	m.clearSession(userID)
	m.sendHTML(ctx, chatID, t.apiLimitUpdated, backMenuMarkup(t, "apikey:limwin:"+keyID+":"+win))
}

func formatAPIKeyStatus(t texts, k store.APIKey, now time.Time) string {
	if k.Banned {
		return t.apiStatusBanned
	}
	if k.IsFrozen(now) {
		return fmt.Sprintf(t.apiStatusFrozen, k.FrozenUntil.UTC().Format("2006-01-02 15:04 UTC"))
	}
	return t.apiStatusActive
}
