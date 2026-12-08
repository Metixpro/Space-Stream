// Package bot implements the bilingual (Persian/English) Telegram management bot
// for Space Stream Bot using the Telegram Bot API over HTTPS long polling.
package bot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"space-stream-bot/internal/config"
)

var (
	// ErrConflict indicates another getUpdates poller is running on the same bot token (HTTP 409).
	ErrConflict = errors.New("telegram bot conflict: another instance is polling this bot token")
)

// RetryAfterError represents a Telegram HTTP 429 rate-limit response.
type RetryAfterError struct {
	After time.Duration
	Desc  string
}

func (e *RetryAfterError) Error() string {
	return fmt.Sprintf("telegram rate limit: retry after %s (%s)", e.After, e.Desc)
}

// APIError is a Telegram Bot API error with secrets scrubbed.
type APIError struct {
	Code        int
	Description string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("telegram bot api error %d: %s", e.Code, e.Description)
}

// User represents a Telegram user or bot account.
type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

// Chat represents a Telegram chat.
type Chat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"` // "private", "group", "supergroup", "channel"
	Title string `json:"title"`
}

// MessageOrigin describes the source of a forwarded message (Bot API 7.0+).
type MessageOrigin struct {
	Type      string `json:"type"`
	Chat      *Chat  `json:"chat,omitempty"`
	MessageID int    `json:"message_id,omitempty"`
}

// Message represents a Telegram message.
type Message struct {
	MessageID            int            `json:"message_id"`
	From                 *User          `json:"from"`
	Chat                 Chat           `json:"chat"`
	Text                 string         `json:"text"`
	ForwardOrigin        *MessageOrigin `json:"forward_origin,omitempty"`
	ForwardFromChat      *Chat          `json:"forward_from_chat,omitempty"`
	ForwardFromMessageID int            `json:"forward_from_message_id,omitempty"`
}

// CallbackQuery represents an inline button click.
type CallbackQuery struct {
	ID      string   `json:"id"`
	From    User     `json:"from"`
	Message *Message `json:"message"`
	Data    string   `json:"data"`
}

// Update represents one Bot API update.
type Update struct {
	UpdateID      int64          `json:"update_id"`
	Message       *Message       `json:"message"`
	CallbackQuery *CallbackQuery `json:"callback_query"`
}

// InlineKeyboardButton is one button in an inline keyboard row.
type InlineKeyboardButton struct {
	Text              string `json:"text"`
	CallbackData      string `json:"callback_data,omitempty"`
	IconCustomEmojiID string `json:"icon_custom_emoji_id,omitempty"`
}

// InlineKeyboardMarkup is an inline keyboard attached to a bot message.
type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

// BotCommand registers a slash command in Telegram's command menu.
type BotCommand struct {
	Command     string `json:"command"`
	Description string `json:"description"`
}

// SendMessageRequest configures a sendMessage call.
type SendMessageRequest struct {
	ChatID                int64                 `json:"chat_id"`
	Text                  string                `json:"text"`
	ParseMode             string                `json:"parse_mode,omitempty"`
	DisableWebPagePreview bool                  `json:"disable_web_page_preview,omitempty"`
	ReplyMarkup           *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
}

// EditMessageRequest configures an editMessageText call.
type EditMessageRequest struct {
	ChatID                int64                 `json:"chat_id"`
	MessageID             int                   `json:"message_id"`
	Text                  string                `json:"text"`
	ParseMode             string                `json:"parse_mode,omitempty"`
	DisableWebPagePreview bool                  `json:"disable_web_page_preview,omitempty"`
	ReplyMarkup           *InlineKeyboardMarkup `json:"reply_markup,omitempty"`
}

// API is the Bot API client interface used by Manager (mockable in tests).
type API interface {
	GetMe(ctx context.Context) (User, error)
	GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error)
	SendMessage(ctx context.Context, req SendMessageRequest) (Message, error)
	EditMessageText(ctx context.Context, req EditMessageRequest) error
	DeleteMessage(ctx context.Context, chatID int64, messageID int) error
	AnswerCallbackQuery(ctx context.Context, callbackID, text string, showAlert bool) error
	SetMyCommands(ctx context.Context, commands []BotCommand) error
}

// Client calls the Telegram Bot API over HTTP(S) and redacts the bot token from all errors.
type Client struct {
	baseURL string
	token   string
	http    *http.Client
}

// NewClient creates a Bot API client. baseURL defaults to https://api.telegram.org.
func NewClient(baseURL, token string, httpClient *http.Client) *Client {
	if strings.TrimSpace(baseURL) == "" {
		baseURL = "https://api.telegram.org"
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 65 * time.Second}
	}
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		token:   strings.TrimSpace(token),
		http:    httpClient,
	}
}

type apiEnvelope struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	ErrorCode   int             `json:"error_code"`
	Description string          `json:"description"`
	Parameters  *struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

func (c *Client) call(ctx context.Context, method string, payload any, out any) error {
	var body io.Reader
	if payload != nil {
		raw, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	endpoint := fmt.Sprintf("%s/bot%s/%s", c.baseURL, c.token, method)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return errors.New(config.RedactSecrets(err.Error(), c.token))
	}
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return errors.New(config.RedactSecrets(err.Error(), c.token))
	}
	defer resp.Body.Close()

	rawResp, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return errors.New(config.RedactSecrets(err.Error(), c.token))
	}
	var env apiEnvelope
	if err := json.Unmarshal(rawResp, &env); err != nil {
		if resp.StatusCode == http.StatusConflict {
			return ErrConflict
		}
		return fmt.Errorf("telegram bot api %s HTTP %d: invalid JSON response", method, resp.StatusCode)
	}
	if !env.OK {
		desc := config.RedactSecrets(env.Description, c.token)
		if env.ErrorCode == http.StatusConflict || resp.StatusCode == http.StatusConflict {
			return ErrConflict
		}
		if (env.ErrorCode == http.StatusTooManyRequests || resp.StatusCode == http.StatusTooManyRequests) &&
			env.Parameters != nil && env.Parameters.RetryAfter > 0 {
			return &RetryAfterError{
				After: time.Duration(env.Parameters.RetryAfter) * time.Second,
				Desc:  desc,
			}
		}
		return &APIError{Code: env.ErrorCode, Description: desc}
	}
	if out != nil && len(env.Result) > 0 {
		if err := json.Unmarshal(env.Result, out); err != nil {
			return fmt.Errorf("decode %s result: %w", method, err)
		}
	}
	return nil
}

// GetMe verifies the bot token and returns bot account info.
func (c *Client) GetMe(ctx context.Context) (User, error) {
	var u User
	err := c.call(ctx, "getMe", nil, &u)
	return u, err
}

// GetUpdates fetches pending Bot API updates via long polling.
func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	req := map[string]any{
		"offset":          offset,
		"timeout":         timeoutSec,
		"allowed_updates": []string{"message", "callback_query"},
	}
	var updates []Update
	err := c.call(ctx, "getUpdates", req, &updates)
	return updates, err
}

// SendMessage sends a message to a chat.
func (c *Client) SendMessage(ctx context.Context, req SendMessageRequest) (Message, error) {
	var msg Message
	err := c.call(ctx, "sendMessage", req, &msg)
	return msg, err
}

// EditMessageText edits an existing bot message; ignores "message is not modified".
func (c *Client) EditMessageText(ctx context.Context, req EditMessageRequest) error {
	err := c.call(ctx, "editMessageText", req, nil)
	var apiErr *APIError
	if errors.As(err, &apiErr) && strings.Contains(strings.ToLower(apiErr.Description), "message is not modified") {
		return nil
	}
	return err
}

// DeleteMessage deletes a message from a chat (used to scrub pasted bot tokens immediately).
func (c *Client) DeleteMessage(ctx context.Context, chatID int64, messageID int) error {
	req := map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
	}
	return c.call(ctx, "deleteMessage", req, nil)
}

// AnswerCallbackQuery acknowledges an inline keyboard click.
func (c *Client) AnswerCallbackQuery(ctx context.Context, callbackID, text string, showAlert bool) error {
	req := map[string]any{
		"callback_query_id": callbackID,
		"text":              text,
		"show_alert":        showAlert,
	}
	return c.call(ctx, "answerCallbackQuery", req, nil)
}

// SetMyCommands configures Telegram's slash command list for private chats.
func (c *Client) SetMyCommands(ctx context.Context, commands []BotCommand) error {
	req := map[string]any{
		"commands": commands,
		"scope":    map[string]string{"type": "all_private_chats"},
	}
	return c.call(ctx, "setMyCommands", req, nil)
}
