package gateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"time"

	"space-stream-bot/internal/config"
	"space-stream-bot/internal/media"
	"space-stream-bot/internal/store"
)

// MediaUploader abstracts Telegram channel inspection and video upload for the HTTP API.
type MediaUploader interface {
	InspectMessage(ctx context.Context, channelID int64, messageID int) (media.Message, error)
	UploadVideo(ctx context.Context, channelID int64, filePath, fileName, mime, caption string) (media.File, error)
}

var errByteQuotaExceeded = errors.New("byte quota exceeded")

type quotaLimitedWriter struct {
	w       io.Writer
	written int64
	max     int64 // -1 means unlimited
}

func (q *quotaLimitedWriter) Write(p []byte) (int, error) {
	if q.max >= 0 && q.written+int64(len(p)) > q.max {
		return 0, errByteQuotaExceeded
	}
	n, err := q.w.Write(p)
	q.written += int64(n)
	return n, err
}

func (s *server) apiPrefix(ctx context.Context) string {
	if s.opts.Store != nil {
		return s.opts.Store.APIPrefix(ctx)
	}
	if s.opts.APIPrefix != "" {
		return s.opts.APIPrefix
	}
	return store.DefaultAPIPrefix
}

func (s *server) matchAPIRoute(r *http.Request) (subPath string, ok bool) {
	prefix := s.apiPrefix(r.Context())
	p := r.URL.Path
	base := strings.TrimRight(s.opts.BasePath, "/")
	if base != "" && base != "/" && strings.HasPrefix(p, base+"/") {
		p = strings.TrimPrefix(p, base)
	}
	if p == prefix {
		return "/", true
	}
	if strings.HasPrefix(p, prefix+"/") {
		return strings.TrimPrefix(p, prefix), true
	}
	return "", false
}

func (s *server) serveAPI(w http.ResponseWriter, r *http.Request, subPath string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if subPath == "/health" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":         true,
			"service":    "space-stream-api",
			"api_prefix": s.apiPrefix(r.Context()),
		})
		return
	}

	if s.opts.Store == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "api_disabled", "API store not configured")
		return
	}

	rawKey := extractAPIKey(r)
	if rawKey == "" {
		writeJSONError(w, http.StatusUnauthorized, "unauthorized", "missing API key (use Authorization: Bearer ssk_... or X-API-Key)")
		return
	}

	now := s.opts.Now().UTC()
	apiKey, err := s.opts.Store.AuthenticateAPIKey(r.Context(), rawKey, now)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrAPIKeyBanned):
			writeJSONError(w, http.StatusForbidden, "api_key_banned", "this API key has been permanently banned")
		case errors.Is(err, store.ErrAPIKeyFrozen):
			writeJSON(w, http.StatusLocked, map[string]any{
				"ok":           false,
				"error":        "api_key_frozen",
				"message":      "this API key is temporarily frozen",
				"frozen_until": apiKey.FrozenUntil,
			})
		default:
			writeJSONError(w, http.StatusUnauthorized, "invalid_api_key", "invalid API key")
		}
		return
	}

	switch {
	case (subPath == "/usage" || subPath == "/me") && r.Method == http.MethodGet:
		usage, qErr := s.opts.Store.ConsumeAPIQuota(r.Context(), apiKey.ID, 1, 0, 0, now)
		if qErr != nil {
			s.handleQuotaOrErr(w, qErr)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":     true,
			"key":    apiKey,
			"usage":  usage,
			"limits": apiKey.Limits,
		})

	case subPath == "/upload" && r.Method == http.MethodPost:
		s.handleAPIUploadMultipart(w, r, apiKey, now)

	case subPath == "/upload-url" && r.Method == http.MethodPost:
		s.handleAPIUploadURL(w, r, apiKey, now)

	case (subPath == "/links" || subPath == "/link") && r.Method == http.MethodPost:
		s.handleAPICreateLinkFromMessage(w, r, apiKey, now)

	case subPath == "/links" && r.Method == http.MethodGet:
		usage, qErr := s.opts.Store.ConsumeAPIQuota(r.Context(), apiKey.ID, 1, 0, 0, now)
		if qErr != nil {
			s.handleQuotaOrErr(w, qErr)
			return
		}
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		offset, _ := strconv.Atoi(r.URL.Query().Get("offset"))
		if limit <= 0 || limit > 100 {
			limit = 20
		}
		links, total, err := s.opts.Store.ListActiveLinks(r.Context(), now, limit, offset)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		baseURL := s.resolveStreamBase(r.Context())
		items := make([]map[string]any, 0, len(links))
		for _, l := range links {
			items = append(items, serializeLink(l, baseURL))
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":    true,
			"total": total,
			"links": items,
			"usage": usage,
		})

	case strings.HasPrefix(subPath, "/links/") && r.Method == http.MethodDelete:
		linkID := strings.TrimPrefix(subPath, "/links/")
		usage, qErr := s.opts.Store.ConsumeAPIQuota(r.Context(), apiKey.ID, 1, 0, 0, now)
		if qErr != nil {
			s.handleQuotaOrErr(w, qErr)
			return
		}
		revoked, err := s.opts.Store.RevokeLink(r.Context(), linkID, now)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
			return
		}
		if !revoked {
			writeJSONError(w, http.StatusNotFound, "not_found", "link not found or already revoked")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"revoked": true,
			"link_id": linkID,
			"usage":   usage,
		})

	default:
		writeJSONError(w, http.StatusNotFound, "not_found", "unknown API endpoint")
	}
}

func (s *server) handleAPIUploadMultipart(w http.ResponseWriter, r *http.Request, apiKey store.APIKey, now time.Time) {
	if s.opts.Uploader == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "uploader_unavailable", "MTProto uploader is not configured")
		return
	}
	if err := s.opts.Store.CheckAPIQuotaAvailable(r.Context(), apiKey, 1, 1, 0, now); err != nil {
		s.handleQuotaOrErr(w, err)
		return
	}
	usageBefore, err := s.opts.Store.GetAPIKeyUsage(r.Context(), apiKey.ID, now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	remBytes := apiKey.RemainingBytesCapacity(usageBefore)

	mr, err := r.MultipartReader()
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad_request", "expected multipart/form-data")
		return
	}

	var (
		tmpPath   string
		origName  string
		customFN  string
		caption   string
		expiryRaw string
		chanRaw   string
		fileSize  int64
		gotFile   bool
	)
	defer func() {
		if tmpPath != "" {
			_ = os.Remove(tmpPath)
		}
	}()

	for {
		part, pErr := mr.NextPart()
		if errors.Is(pErr, io.EOF) {
			break
		}
		if pErr != nil {
			writeJSONError(w, http.StatusBadRequest, "bad_request", pErr.Error())
			return
		}
		field := part.FormName()
		if field == "file" {
			gotFile = true
			origName = part.FileName()
			tmpFile, cErr := os.CreateTemp("", "space-api-up-*.bin")
			if cErr != nil {
				part.Close()
				writeJSONError(w, http.StatusInternalServerError, "internal_error", cErr.Error())
				return
			}
			tmpPath = tmpFile.Name()
			qw := &quotaLimitedWriter{w: tmpFile, max: remBytes}
			_, copyErr := io.Copy(qw, part)
			closeErr := tmpFile.Close()
			part.Close()
			if copyErr != nil {
				if errors.Is(copyErr, errByteQuotaExceeded) {
					writeJSONError(w, http.StatusTooManyRequests, "quota_exceeded", "uploaded file exceeds remaining byte space quota")
					return
				}
				writeJSONError(w, http.StatusBadRequest, "upload_read_error", copyErr.Error())
				return
			}
			if closeErr != nil {
				writeJSONError(w, http.StatusInternalServerError, "internal_error", closeErr.Error())
				return
			}
			fileSize = qw.written
		} else {
			valBytes, _ := io.ReadAll(io.LimitReader(part, 16<<10))
			part.Close()
			val := strings.TrimSpace(string(valBytes))
			switch field {
			case "filename":
				customFN = val
			case "caption":
				caption = val
			case "expiry":
				expiryRaw = val
			case "channel_id":
				chanRaw = val
			}
		}
	}

	if !gotFile || fileSize <= 0 {
		writeJSONError(w, http.StatusBadRequest, "missing_file", "non-empty 'file' form field is required")
		return
	}

	fileName := customFN
	if fileName == "" {
		fileName = origName
	}
	if fileName == "" {
		fileName = "video.mp4"
	}

	channelID, err := s.resolveTargetChannel(r.Context(), chanRaw)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_channel", err.Error())
		return
	}
	expType, expDur, err := parseAPIExpiry(expiryRaw)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_expiry", err.Error())
		return
	}

	usageAfter, err := s.opts.Store.ConsumeAPIQuota(r.Context(), apiKey.ID, 1, 1, fileSize, now)
	if err != nil {
		s.handleQuotaOrErr(w, err)
		return
	}

	uploadedFile, err := s.opts.Uploader.UploadVideo(r.Context(), channelID, tmpPath, fileName, "", caption)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "telegram_upload_failed", err.Error())
		return
	}

	link, err := s.opts.Store.CreateLink(r.Context(), store.CreateLinkParams{
		File:       uploadedFile,
		ExpiryType: expType,
		Duration:   expDur,
		CreatedBy:  apiKey.CreatedBy,
		Now:        now,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "link_create_failed", err.Error())
		return
	}

	resp := serializeLink(link, s.resolveStreamBase(r.Context()))
	resp["ok"] = true
	resp["usage"] = usageAfter
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleAPIUploadURL(w http.ResponseWriter, r *http.Request, apiKey store.APIKey, now time.Time) {
	if s.opts.Uploader == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "uploader_unavailable", "MTProto uploader is not configured")
		return
	}
	var req struct {
		URL       string `json:"url"`
		FileName  string `json:"filename"`
		Caption   string `json:"caption"`
		Expiry    string `json:"expiry"`
		ChannelID string `json:"channel_id"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	rawURL := strings.TrimSpace(req.URL)
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		writeJSONError(w, http.StatusBadRequest, "invalid_url", "valid http or https 'url' is required")
		return
	}
	if !s.opts.AllowPrivateFetch && isPrivateOrLoopbackHost(parsed.Hostname()) {
		writeJSONError(w, http.StatusBadRequest, "forbidden_url", "private or loopback target URLs are not allowed")
		return
	}

	if err := s.opts.Store.CheckAPIQuotaAvailable(r.Context(), apiKey, 1, 1, 0, now); err != nil {
		s.handleQuotaOrErr(w, err)
		return
	}
	usageBefore, err := s.opts.Store.GetAPIKeyUsage(r.Context(), apiKey.ID, now)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	remBytes := apiKey.RemainingBytesCapacity(usageBefore)

	channelID, err := s.resolveTargetChannel(r.Context(), req.ChannelID)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_channel", err.Error())
		return
	}
	expType, expDur, err := parseAPIExpiry(req.Expiry)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_expiry", err.Error())
		return
	}

	dlReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, rawURL, nil)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_url", err.Error())
		return
	}
	dlResp, err := http.DefaultClient.Do(dlReq)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "download_failed", err.Error())
		return
	}
	defer dlResp.Body.Close()

	if dlResp.StatusCode < 200 || dlResp.StatusCode >= 300 {
		writeJSONError(w, http.StatusBadGateway, "download_http_error", fmt.Sprintf("upstream returned HTTP %d", dlResp.StatusCode))
		return
	}
	if remBytes >= 0 && dlResp.ContentLength > remBytes {
		writeJSONError(w, http.StatusTooManyRequests, "quota_exceeded", "remote file size exceeds remaining space quota")
		return
	}

	tmpFile, err := os.CreateTemp("", "space-api-url-*.bin")
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	tmpPath := tmpFile.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	qw := &quotaLimitedWriter{w: tmpFile, max: remBytes}
	_, copyErr := io.Copy(qw, dlResp.Body)
	_ = tmpFile.Close()
	if copyErr != nil {
		if errors.Is(copyErr, errByteQuotaExceeded) {
			writeJSONError(w, http.StatusTooManyRequests, "quota_exceeded", "remote file size exceeded remaining space quota during download")
			return
		}
		writeJSONError(w, http.StatusBadGateway, "download_interrupted", copyErr.Error())
		return
	}
	if qw.written <= 0 {
		writeJSONError(w, http.StatusBadRequest, "empty_file", "downloaded file is empty")
		return
	}

	fileName := strings.TrimSpace(req.FileName)
	if fileName == "" {
		fileName = path.Base(parsed.Path)
	}
	if fileName == "" || fileName == "." || fileName == "/" {
		fileName = "video.mp4"
	}

	usageAfter, err := s.opts.Store.ConsumeAPIQuota(r.Context(), apiKey.ID, 1, 1, qw.written, now)
	if err != nil {
		s.handleQuotaOrErr(w, err)
		return
	}

	uploadedFile, err := s.opts.Uploader.UploadVideo(r.Context(), channelID, tmpPath, fileName, dlResp.Header.Get("Content-Type"), req.Caption)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "telegram_upload_failed", err.Error())
		return
	}

	link, err := s.opts.Store.CreateLink(r.Context(), store.CreateLinkParams{
		File:       uploadedFile,
		ExpiryType: expType,
		Duration:   expDur,
		CreatedBy:  apiKey.CreatedBy,
		Now:        now,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "link_create_failed", err.Error())
		return
	}

	resp := serializeLink(link, s.resolveStreamBase(r.Context()))
	resp["ok"] = true
	resp["usage"] = usageAfter
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) handleAPICreateLinkFromMessage(w http.ResponseWriter, r *http.Request, apiKey store.APIKey, now time.Time) {
	if s.opts.Uploader == nil {
		writeJSONError(w, http.StatusServiceUnavailable, "uploader_unavailable", "MTProto inspector is not configured")
		return
	}
	var req struct {
		Message string `json:"message"`
		Expiry  string `json:"expiry"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 32<<10)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	ref, err := config.ParseMessageRef(req.Message)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_message", err.Error())
		return
	}
	channelID := ref.ChannelID
	if !ref.HasChannel || channelID <= 0 {
		chID, chErr := s.resolveTargetChannel(r.Context(), "")
		if chErr != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid_channel", chErr.Error())
			return
		}
		channelID = chID
	}
	expType, expDur, err := parseAPIExpiry(req.Expiry)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_expiry", err.Error())
		return
	}

	usageAfter, err := s.opts.Store.ConsumeAPIQuota(r.Context(), apiKey.ID, 1, 0, 0, now)
	if err != nil {
		s.handleQuotaOrErr(w, err)
		return
	}

	msg, err := s.opts.Uploader.InspectMessage(r.Context(), channelID, ref.MessageID)
	if err != nil {
		writeJSONError(w, http.StatusBadGateway, "telegram_inspect_failed", err.Error())
		return
	}
	if !msg.Exists || !msg.IsVideo || msg.File == nil {
		writeJSONError(w, http.StatusBadRequest, "not_a_video", "target message does not contain a valid streamable video")
		return
	}

	link, err := s.opts.Store.CreateLink(r.Context(), store.CreateLinkParams{
		File:       *msg.File,
		ExpiryType: expType,
		Duration:   expDur,
		CreatedBy:  apiKey.CreatedBy,
		Now:        now,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, "link_create_failed", err.Error())
		return
	}

	resp := serializeLink(link, s.resolveStreamBase(r.Context()))
	resp["ok"] = true
	resp["usage"] = usageAfter
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) resolveTargetChannel(ctx context.Context, override string) (int64, error) {
	if strings.TrimSpace(override) != "" {
		return config.NormalizeChannelID(override)
	}
	if s.opts.Store != nil {
		if ch, ok, err := s.opts.Store.Channel(ctx); err == nil && ok && ch.ID > 0 {
			return ch.ID, nil
		}
	}
	if s.opts.DefaultChannelID > 0 {
		return s.opts.DefaultChannelID, nil
	}
	return 0, errors.New("no target channel configured; set channel in bot or pass channel_id")
}

func (s *server) resolveStreamBase(ctx context.Context) string {
	if s.opts.Store != nil {
		if u, err := s.opts.Store.PublicBaseURL(ctx, s.opts.PublicBaseURL); err == nil && u != "" {
			return u
		}
	}
	return strings.TrimRight(s.opts.PublicBaseURL, "/")
}

func parseAPIExpiry(raw string) (store.ExpiryType, time.Duration, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "", "never", "unlimited", "0":
		return store.ExpiryNever, 0, nil
	case "1h":
		return store.Expiry1H, 0, nil
	case "2h":
		return store.Expiry2H, 0, nil
	default:
		d, err := parseSimpleDuration(v)
		if err != nil {
			return "", 0, err
		}
		return store.ExpiryCustom, d, nil
	}
}

func parseSimpleDuration(raw string) (time.Duration, error) {
	s := strings.TrimSpace(config.NormalizeDigits(raw))
	if len(s) < 2 {
		return 0, errors.New("invalid duration format (use e.g. 30m, 2h, 7d)")
	}
	unit := s[len(s)-1]
	num, err := strconv.ParseInt(s[:len(s)-1], 10, 64)
	if err != nil || num <= 0 {
		return 0, errors.New("invalid duration value")
	}
	var d time.Duration
	switch unit {
	case 's', 'S':
		d = time.Duration(num) * time.Second
	case 'm', 'M':
		d = time.Duration(num) * time.Minute
	case 'h', 'H':
		d = time.Duration(num) * time.Hour
	case 'd', 'D':
		d = time.Duration(num) * 24 * time.Hour
	default:
		return 0, errors.New("unsupported duration unit (use s, m, h, d)")
	}
	if d < 5*time.Second || d > 365*24*time.Hour {
		return 0, errors.New("duration out of range (5s..365d)")
	}
	return d, nil
}

func extractAPIKey(r *http.Request) string {
	if h := strings.TrimSpace(r.Header.Get("X-API-Key")); h != "" {
		return h
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(auth) > 7 && strings.EqualFold(auth[:7], "Bearer ") {
		return strings.TrimSpace(auth[7:])
	}
	return ""
}

func serializeLink(l store.Link, baseURL string) map[string]any {
	return map[string]any{
		"link_id":     l.ID,
		"stream_url":  l.StreamURL(baseURL),
		"channel_id":  config.FormatChannelID(l.ChannelID),
		"message_id":  l.MessageID,
		"file_name":   l.FileName,
		"file_size":   l.FileSize,
		"mime":        l.MIME,
		"expiry_type": l.ExpiryType,
		"expires_at":  l.ExpiresAt,
		"created_at":  l.CreatedAt,
	}
}

func (s *server) handleQuotaOrErr(w http.ResponseWriter, err error) {
	var qe *store.QuotaExceededError
	if errors.As(err, &qe) {
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"ok":      false,
			"error":   "quota_exceeded",
			"message": qe.Error(),
			"window":  qe.Window,
			"metric":  qe.Metric,
			"used":    qe.Used,
			"limit":   qe.Limit,
		})
		return
	}
	writeJSONError(w, http.StatusInternalServerError, "internal_error", err.Error())
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeJSONError(w http.ResponseWriter, code int, errCode, msg string) {
	writeJSON(w, code, map[string]any{
		"ok":      false,
		"error":   errCode,
		"message": msg,
	})
}

func isPrivateOrLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" || strings.HasSuffix(h, ".local") {
		return true
	}
	ip := net.ParseIP(h)
	if ip == nil {
		return false
	}
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified()
}
