// Package telegram is a deliberately small Telegram Bot API client: only the
// calls the ingest pipeline needs, with hard timeouts and no token leakage in
// returned errors.
package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// APIBase is a variable so tests can point at a local stub server.
var APIBase = "https://api.telegram.org"

// Client talks to the Bot API with a fixed, non-redirecting HTTP client.
type Client struct {
	token string
	http  *http.Client
}

// New returns a client. An empty token yields a client whose Enabled() is false
// and whose methods fail fast — callers must check Enabled() before use.
func New(token string) *Client {
	return &Client{
		token: strings.TrimSpace(token),
		http: &http.Client{
			// The path to api.telegram.org is slow from some networks, and a
			// short timeout here drops the reply while the update is already
			// consumed, which leaves the bot looking dead.
			Timeout: 25 * time.Second,
			Transport: &http.Transport{
				// This network's IPv6 route to Telegram fails while IPv4
				// answers. Forcing IPv4 is what makes the bot answer at all.
				DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
					return (&net.Dialer{Timeout: 8 * time.Second}).DialContext(ctx, "tcp4", addr)
				},
			},
			// A redirect could be used to bounce the request (and the token in
			// the URL path) to an attacker-controlled host.
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// Enabled reports whether a token was configured.
func (c *Client) Enabled() bool { return c != nil && c.token != "" }

// ---------- wire types (only the fields we act on) ----------

type Update struct {
	UpdateID int64    `json:"update_id"`
	Message  *Message `json:"message"`
}

type Message struct {
	MessageID int64     `json:"message_id"`
	Date      int64     `json:"date"`
	Chat      Chat      `json:"chat"`
	From      *User     `json:"from"`
	Text      string    `json:"text"`
	Caption   string    `json:"caption"`
	Photo     []Photo   `json:"photo"`
	Document  *Document `json:"document"`
	Location  *Location `json:"location"`
}

type Chat struct {
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Title string `json:"title"`
}

type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

type Photo struct {
	FileID   string `json:"file_id"`
	FileSize int64  `json:"file_size"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

type Document struct {
	FileID   string `json:"file_id"`
	FileName string `json:"file_name"`
	MimeType string `json:"mime_type"`
	FileSize int64  `json:"file_size"`
}

type Location struct {
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

type BotInfo struct {
	ID       int64  `json:"id"`
	IsBot    bool   `json:"is_bot"`
	Username string `json:"username"`
	Name     string `json:"first_name"`
}

type WebhookInfo struct {
	URL                  string   `json:"url"`
	HasCustomCertificate bool     `json:"has_custom_certificate"`
	PendingUpdateCount   int      `json:"pending_update_count"`
	LastErrorDate        int64    `json:"last_error_date"`
	LastErrorMessage     string   `json:"last_error_message"`
	MaxConnections       int      `json:"max_connections"`
	AllowedUpdates       []string `json:"allowed_updates"`
}

type apiResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
	ErrorCode   int             `json:"error_code"`
}

// errFor builds an error that never contains the token or the request URL.
func errFor(op string, resp *apiResponse) error {
	if resp == nil {
		return fmt.Errorf("telegram %s: empty response", op)
	}
	desc := strings.TrimSpace(resp.Description)
	if len(desc) > 200 {
		desc = desc[:200]
	}
	if desc == "" {
		return fmt.Errorf("telegram %s: error %d", op, resp.ErrorCode)
	}
	return fmt.Errorf("telegram %s: %d %s", op, resp.ErrorCode, desc)
}

func (c *Client) call(ctx context.Context, method string, payload any, out any) error {
	if !c.Enabled() {
		return errors.New("telegram: bot token not configured")
	}
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	// The token lives in the URL path; it is never echoed in returned errors.
	endpoint := APIBase + "/bot" + c.token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, body)
	if err != nil {
		return fmt.Errorf("telegram %s: build request failed", method)
	}
	req.Header.Set("Content-Type", "application/json")

	// The route to api.telegram.org is slow and occasionally drops the first
	// attempt, which would swallow the user's message. Try once more before
	// giving up. The request body is a bytes.Reader, so it can be rewound.
	var resp *http.Response
	for attempt := 0; attempt < 2; attempt++ {
		if body != nil {
			if seeker, ok := body.(io.Seeker); ok {
				_, _ = seeker.Seek(0, io.SeekStart)
			}
		}
		resp, err = c.http.Do(req)
		if err == nil {
			break
		}
	}
	if err != nil {
		// Deliberately drop the underlying error: url.Error includes the URL,
		// which includes the token.
		return fmt.Errorf("telegram %s: network error", method)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("telegram %s: read error", method)
	}

	var api apiResponse
	if err := json.Unmarshal(raw, &api); err != nil {
		return fmt.Errorf("telegram %s: malformed response (http %d)", method, resp.StatusCode)
	}
	if !api.OK {
		return errFor(method, &api)
	}
	if out != nil && len(api.Result) > 0 {
		if err := json.Unmarshal(api.Result, out); err != nil {
			return fmt.Errorf("telegram %s: unexpected result shape", method)
		}
	}
	return nil
}

// GetMe verifies the token and returns the bot identity.
func (c *Client) GetMe(ctx context.Context) (*BotInfo, error) {
	var info BotInfo
	if err := c.call(ctx, "getMe", nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// SetWebhook registers the HTTPS endpoint plus the secret token Telegram will
// echo back in X-Telegram-Bot-Api-Secret-Token on every delivery.
func (c *Client) SetWebhook(ctx context.Context, webhookURL, secret string) error {
	payload := map[string]any{
		"url":             webhookURL,
		"secret_token":    secret,
		"allowed_updates": []string{"message"},
		// Drop anything queued while the endpoint was down; stale reports are
		// worse than no reports, and the queue can hold days of spam.
		"drop_pending_updates": true,
		"max_connections":      20,
	}
	return c.call(ctx, "setWebhook", payload, nil)
}

// DeleteWebhook detaches the endpoint.
func (c *Client) DeleteWebhook(ctx context.Context) error {
	return c.call(ctx, "deleteWebhook", map[string]any{"drop_pending_updates": true}, nil)
}

// GetWebhookInfo reports the current registration state.
func (c *Client) GetWebhookInfo(ctx context.Context) (*WebhookInfo, error) {
	var info WebhookInfo
	if err := c.call(ctx, "getWebhookInfo", nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// SendMessage replies to a chat as plain text. No parse_mode: a citizen's own
// text must never be interpreted as Telegram markup.
func (c *Client) SendMessage(ctx context.Context, chatID int64, text string) error {
	return c.SendMessageKeyboard(ctx, chatID, text, nil)
}

// SendChannelMessage posts a plain-text alert to a public channel or group
// (accepts either a numeric chat ID such as "-1001234567890" or "@channel").
func (c *Client) SendChannelMessage(ctx context.Context, chatTarget, text string) error {
	chatTarget = strings.TrimSpace(chatTarget)
	if chatTarget == "" {
		return errors.New("telegram: empty broadcast target")
	}
	var target any = chatTarget
	if id, err := strconv.ParseInt(chatTarget, 10, 64); err == nil {
		target = id
	}
	if len(text) > 3500 {
		text = text[:3500]
	}
	payload := map[string]any{
		"chat_id":                  target,
		"text":                     text,
		"disable_web_page_preview": false,
	}
	return c.call(ctx, "sendMessage", payload, nil)
}

// SendMessageKeyboard replies with a custom keyboard. The buttons only send
// their text back as the user's next message, so the bot's existing text
// handling understands a tap exactly the way it understands typing.
//
// Passing nil or an empty keyboard removes the keyboard instead of leaving the
// previous step's buttons on screen.
func (c *Client) SendMessageKeyboard(ctx context.Context, chatID int64, text string, rows [][]string) error {
	payload := map[string]any{
		"chat_id": chatID,
		"text":    text,
		// Telegram caps messages at 4096 chars; be well under it.
		"disable_web_page_preview": true,
	}
	if len(text) > 3500 {
		payload["text"] = text[:3500]
	}
	if len(rows) == 0 {
		payload["reply_markup"] = map[string]any{"remove_keyboard": true}
	} else {
		keyboard := make([][]map[string]string, 0, len(rows))
		for _, row := range rows {
			buttons := make([]map[string]string, 0, len(row))
			for _, label := range row {
				buttons = append(buttons, map[string]string{"text": label})
			}
			keyboard = append(keyboard, buttons)
		}
		payload["reply_markup"] = map[string]any{
			"keyboard":          keyboard,
			"resize_keyboard":   true,
			"one_time_keyboard": true,
		}
	}
	return c.call(ctx, "sendMessage", payload, nil)
}

// FilePath resolves a file_id to a download path plus its size.
func (c *Client) FilePath(ctx context.Context, fileID string) (path string, size int64, err error) {
	var f struct {
		FileID   string `json:"file_id"`
		FileSize int64  `json:"file_size"`
		FilePath string `json:"file_path"`
	}
	if err := c.call(ctx, "getFile", map[string]any{"file_id": fileID}, &f); err != nil {
		return "", 0, err
	}
	return f.FilePath, f.FileSize, nil
}

// Download fetches a file previously resolved with FilePath, refusing anything
// larger than maxBytes. The result is still untrusted bytes: callers must
// validate and re-encode before storing.
func (c *Client) Download(ctx context.Context, filePath string, maxBytes int64) ([]byte, error) {
	if !c.Enabled() {
		return nil, errors.New("telegram: bot token not configured")
	}
	// file_path comes from Telegram, but treat it as hostile anyway: no
	// traversal, no query injection, no absolute URLs.
	if filePath == "" || strings.Contains(filePath, "..") ||
		strings.HasPrefix(filePath, "/") || strings.ContainsAny(filePath, "?#") {
		return nil, errors.New("telegram: unsafe file path")
	}

	endpoint := APIBase + "/file/bot" + c.token + "/" + url.PathEscape(filePath)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, errors.New("telegram: build download failed")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, errors.New("telegram: download network error")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("telegram: download http %d", resp.StatusCode)
	}
	if resp.ContentLength > maxBytes {
		return nil, fmt.Errorf("telegram: file too large (%d bytes)", resp.ContentLength)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, errors.New("telegram: download read error")
	}
	if int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf("telegram: file exceeds %s", ByteSize(maxBytes))
	}
	return raw, nil
}

// ByteSize renders a byte count for human-facing messages.
func ByteSize(n int64) string {
	switch {
	case n >= 1<<20:
		return strconv.FormatInt(n>>20, 10) + "MB"
	case n >= 1<<10:
		return strconv.FormatInt(n>>10, 10) + "KB"
	default:
		return strconv.FormatInt(n, 10) + "B"
	}
}
