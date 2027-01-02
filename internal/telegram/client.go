package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"telegram-assistant/internal/mention"
)

type Update struct {
	UpdateID int64            `json:"update_id"`
	Message  *mention.Message `json:"message"`
}

type FileInfo struct {
	FileID   string `json:"file_id"`
	FilePath string `json:"file_path"`
	FileSize int64  `json:"file_size"`
}

type Client struct {
	token      string
	baseURL    string
	fileURL    string
	httpClient *http.Client
}

func NewClient(token string) *Client {
	return &Client{
		token:   token,
		baseURL: "https://api.telegram.org/bot" + token,
		fileURL: "https://api.telegram.org/file/bot" + token,
		httpClient: &http.Client{
			Timeout: 60 * time.Second,
		},
	}
}

type apiEnvelope struct {
	OK          bool            `json:"ok"`
	Description string          `json:"description"`
	Result      json.RawMessage `json:"result"`
}

func (c *Client) callJSON(ctx context.Context, method string, payload any, out any) error {
	var body io.Reader
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/"+method, body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}

	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("telegram %s decode error (status %d): %w", method, resp.StatusCode, err)
	}
	if !env.OK {
		return fmt.Errorf("telegram %s error: %s", method, env.Description)
	}
	if out != nil && len(env.Result) > 0 {
		return json.Unmarshal(env.Result, out)
	}
	return nil
}

func (c *Client) callMultipart(ctx context.Context, method string, fields map[string]string, fileField, fileName string, fileData []byte, out any) error {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if v == "" {
			continue
		}
		if err := w.WriteField(k, v); err != nil {
			return err
		}
	}
	part, err := w.CreateFormFile(fileField, fileName)
	if err != nil {
		return err
	}
	if _, err := part.Write(fileData); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/"+method, &buf)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 10<<20))
	if err != nil {
		return err
	}

	var env apiEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return fmt.Errorf("telegram %s decode error (status %d): %w", method, resp.StatusCode, err)
	}
	if !env.OK {
		return fmt.Errorf("telegram %s error: %s", method, env.Description)
	}
	if out != nil && len(env.Result) > 0 {
		return json.Unmarshal(env.Result, out)
	}
	return nil
}

func (c *Client) GetMe(ctx context.Context) (*mention.User, error) {
	var me mention.User
	if err := c.callJSON(ctx, "getMe", nil, &me); err != nil {
		return nil, err
	}
	return &me, nil
}

func (c *Client) GetUpdates(ctx context.Context, offset int64, timeoutSec int) ([]Update, error) {
	payload := map[string]any{
		"offset":          offset,
		"timeout":         timeoutSec,
		"allowed_updates": []string{"message"},
	}
	var updates []Update
	if err := c.callJSON(ctx, "getUpdates", payload, &updates); err != nil {
		return nil, err
	}
	return updates, nil
}

type SendOptions struct {
	ParseMode        string
	ReplyToMessageID int64
	DisablePreview   bool
}

func (c *Client) SendMessage(ctx context.Context, chatID int64, text string, opts SendOptions) (*mention.Message, error) {
	payload := map[string]any{
		"chat_id": chatID,
		"text":    text,
	}
	if opts.ParseMode != "" {
		payload["parse_mode"] = opts.ParseMode
	}
	if opts.ReplyToMessageID > 0 {
		payload["reply_parameters"] = map[string]any{"message_id": opts.ReplyToMessageID}
	}
	if opts.DisablePreview {
		payload["link_preview_options"] = map[string]any{"is_disabled": true}
	}
	var msg mention.Message
	if err := c.callJSON(ctx, "sendMessage", payload, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func (c *Client) EditMessageText(ctx context.Context, chatID, messageID int64, text string, opts SendOptions) error {
	payload := map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
		"text":       text,
	}
	if opts.ParseMode != "" {
		payload["parse_mode"] = opts.ParseMode
	}
	if opts.DisablePreview {
		payload["link_preview_options"] = map[string]any{"is_disabled": true}
	}
	return c.callJSON(ctx, "editMessageText", payload, nil)
}

func (c *Client) DeleteMessage(ctx context.Context, chatID, messageID int64) error {
	return c.callJSON(ctx, "deleteMessage", map[string]any{
		"chat_id":    chatID,
		"message_id": messageID,
	}, nil)
}

func (c *Client) SendChatAction(ctx context.Context, chatID int64, action string) error {
	return c.callJSON(ctx, "sendChatAction", map[string]any{
		"chat_id": chatID,
		"action":  action,
	}, nil)
}

func (c *Client) GetFile(ctx context.Context, fileID string) (*FileInfo, error) {
	var fi FileInfo
	if err := c.callJSON(ctx, "getFile", map[string]any{"file_id": fileID}, &fi); err != nil {
		return nil, err
	}
	return &fi, nil
}

func (c *Client) DownloadFile(ctx context.Context, fileID, fallbackMime string) ([]byte, string, string, error) {
	fi, err := c.GetFile(ctx, fileID)
	if err != nil {
		return nil, "", "", err
	}
	if fi.FilePath == "" {
		return nil, "", "", fmt.Errorf("empty file_path from Telegram")
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.fileURL+"/"+fi.FilePath, nil)
	if err != nil {
		return nil, "", "", err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", "", fmt.Errorf("telegram file download status %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
	if err != nil {
		return nil, "", "", err
	}

	mimeType := inferMimeType(fi.FilePath, fallbackMime, resp.Header.Get("Content-Type"))
	return data, mimeType, filepath.Base(fi.FilePath), nil
}

func inferMimeType(filePath, fallback, contentType string) string {
	ext := strings.ToLower(filepath.Ext(filePath))
	switch ext {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".mp4":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mp3":
		return "audio/mpeg"
	case ".ogg", ".oga":
		return "audio/ogg"
	case ".wav":
		return "audio/wav"
	case ".m4a":
		return "audio/mp4"
	case ".pdf":
		return "application/pdf"
	case ".txt", ".md", ".csv", ".json", ".log":
		return "text/plain"
	}
	if fallback != "" {
		return fallback
	}
	if contentType != "" && !strings.HasPrefix(contentType, "application/octet-stream") {
		return strings.Split(contentType, ";")[0]
	}
	return "application/octet-stream"
}

func (c *Client) SendMediaBytes(ctx context.Context, method, fileField string, chatID int64, replyToID int64, fileName string, data []byte, caption string) (*mention.Message, error) {
	fields := map[string]string{
		"chat_id": fmt.Sprintf("%d", chatID),
	}
	if caption != "" {
		fields["caption"] = caption
	}
	if replyToID > 0 {
		fields["reply_parameters"] = fmt.Sprintf(`{"message_id":%d}`, replyToID)
	}
	var msg mention.Message
	if err := c.callMultipart(ctx, method, fields, fileField, fileName, data, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}

func (c *Client) SendMediaURL(ctx context.Context, method, fileField string, chatID int64, replyToID int64, mediaURL, caption string) (*mention.Message, error) {
	payload := map[string]any{
		"chat_id": chatID,
		fileField: mediaURL,
	}
	if caption != "" {
		payload["caption"] = caption
	}
	if replyToID > 0 {
		payload["reply_parameters"] = map[string]any{"message_id": replyToID}
	}
	var msg mention.Message
	if err := c.callJSON(ctx, method, payload, &msg); err != nil {
		return nil, err
	}
	return &msg, nil
}
