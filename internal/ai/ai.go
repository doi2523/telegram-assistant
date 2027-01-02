package ai

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"telegram-assistant/internal/config"
)

type MediaInput struct {
	Data     []byte
	MimeType string
	FileName string
}

type AskRequest struct {
	Prompt       string
	SystemPrompt string
	Media        []MediaInput
}

type Client struct {
	cfg        config.Config
	httpClient *http.Client
}

func NewClient(cfg config.Config) *Client {
	return &Client{
		cfg: cfg,
		httpClient: &http.Client{
			Timeout: 120 * time.Second,
		},
	}
}

func (c *Client) Ask(ctx context.Context, req AskRequest, onChunk func(partial string)) (string, error) {
	if c.cfg.AIProvider == "openai" {
		return c.askOpenAI(ctx, req, onChunk)
	}
	return c.askGemini(ctx, req, onChunk)
}

func geminiInputPartType(mimeType string) string {
	switch {
	case strings.HasPrefix(mimeType, "image/"):
		return "image"
	case strings.HasPrefix(mimeType, "audio/"):
		return "audio"
	case strings.HasPrefix(mimeType, "video/"):
		return "video"
	default:
		return "document"
	}
}

func (c *Client) askGemini(ctx context.Context, req AskRequest, onChunk func(partial string)) (string, error) {
	sys := req.SystemPrompt
	if sys == "" {
		sys = c.cfg.SystemPrompt
	}

	var input any = req.Prompt
	if len(req.Media) > 0 {
		parts := []map[string]any{
			{"type": "text", "text": req.Prompt},
		}
		for _, m := range req.Media {
			parts = append(parts, map[string]any{
				"type":      geminiInputPartType(m.MimeType),
				"data":      base64.StdEncoding.EncodeToString(m.Data),
				"mime_type": m.MimeType,
			})
		}
		input = parts
	}

	payload := map[string]any{
		"model":              c.cfg.GeminiModel,
		"input":              input,
		"system_instruction": sys,
		"store":              false,
		"generation_config": map[string]any{
			"thinking_level": c.cfg.GeminiThinkingLevel,
		},
	}
	if onChunk != nil {
		payload["stream"] = true
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	endpoint := "https://generativelanguage.googleapis.com/v1beta/interactions"
	if onChunk != nil {
		endpoint += "?alt=sse"
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-goog-api-key", c.cfg.GeminiAPIKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("gemini error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	if onChunk != nil {
		var full strings.Builder
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if dataStr == "" || dataStr == "[DONE]" {
				continue
			}
			var ev struct {
				EventType string `json:"event_type"`
				Delta     *struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"delta"`
			}
			if json.Unmarshal([]byte(dataStr), &ev) == nil {
				if ev.EventType == "step.delta" && ev.Delta != nil && ev.Delta.Type == "text" && ev.Delta.Text != "" {
					full.WriteString(ev.Delta.Text)
					onChunk(full.String())
				}
			}
		}
		if err := scanner.Err(); err != nil {
			return "", err
		}
		out := strings.TrimSpace(full.String())
		if out == "" {
			return "Mình chưa tạo được câu trả lời.", nil
		}
		return out, nil
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var out struct {
		OutputText string `json:"output_text"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	txt := strings.TrimSpace(out.OutputText)
	if txt == "" {
		return "Mình chưa tạo được câu trả lời.", nil
	}
	return txt, nil
}

func (c *Client) askOpenAI(ctx context.Context, req AskRequest, onChunk func(partial string)) (string, error) {
	sys := req.SystemPrompt
	if sys == "" {
		sys = c.cfg.SystemPrompt
	}

	var userContent any = req.Prompt
	if len(req.Media) > 0 {
		parts := []map[string]any{
			{"type": "text", "text": req.Prompt},
		}
		for _, m := range req.Media {
			if strings.HasPrefix(m.MimeType, "image/") {
				parts = append(parts, map[string]any{
					"type": "image_url",
					"image_url": map[string]string{
						"url": fmt.Sprintf("data:%s;base64,%s", m.MimeType, base64.StdEncoding.EncodeToString(m.Data)),
					},
				})
			} else if strings.HasPrefix(m.MimeType, "text/") {
				parts = append(parts, map[string]any{
					"type": "text",
					"text": fmt.Sprintf("[Tệp %s]\n%s", m.FileName, string(m.Data)),
				})
			}
		}
		userContent = parts
	}

	payload := map[string]any{
		"model": c.cfg.OpenAIModel,
		"messages": []map[string]any{
			{"role": "system", "content": sys},
			{"role": "user", "content": userContent},
		},
	}
	if onChunk != nil {
		payload["stream"] = true
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.OpenAIBaseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.cfg.OpenAIAPIKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("openai error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	if onChunk != nil {
		var full strings.Builder
		scanner := bufio.NewScanner(resp.Body)
		scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
		for scanner.Scan() {
			line := scanner.Text()
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			dataStr := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if dataStr == "" || dataStr == "[DONE]" {
				continue
			}
			var chunk struct {
				Choices []struct {
					Delta struct {
						Content string `json:"content"`
					} `json:"delta"`
				} `json:"choices"`
			}
			if json.Unmarshal([]byte(dataStr), &chunk) == nil && len(chunk.Choices) > 0 {
				if delta := chunk.Choices[0].Delta.Content; delta != "" {
					full.WriteString(delta)
					onChunk(full.String())
				}
			}
		}
		if err := scanner.Err(); err != nil {
			return "", err
		}
		out := strings.TrimSpace(full.String())
		if out == "" {
			return "Mình chưa tạo được câu trả lời.", nil
		}
		return out, nil
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "Mình chưa tạo được câu trả lời.", nil
	}
	return strings.TrimSpace(out.Choices[0].Message.Content), nil
}

// GenerateImage generates an image using Gemini or OpenAI and returns (bytes, filename, error).
func (c *Client) GenerateImage(ctx context.Context, prompt string) ([]byte, string, error) {
	if c.cfg.AIProvider == "openai" || (c.cfg.GeminiAPIKey == "" && c.cfg.OpenAIAPIKey != "") {
		return c.generateOpenAIImage(ctx, prompt)
	}
	return c.generateGeminiImage(ctx, prompt)
}

func (c *Client) generateGeminiImage(ctx context.Context, prompt string) ([]byte, string, error) {
	payload := map[string]any{
		"contents": []map[string]any{
			{"parts": []map[string]any{{"text": prompt}}},
		},
		"generationConfig": map[string]any{
			"responseModalities": []string{"IMAGE", "TEXT"},
		},
	}
	body, _ := json.Marshal(payload)
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", c.cfg.GeminiImageModel)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.cfg.GeminiAPIKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("gemini image error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, "", err
	}
	for _, cand := range parsed.Candidates {
		for _, p := range cand.Content.Parts {
			if p.InlineData != nil && p.InlineData.Data != "" {
				imgBytes, err := base64.StdEncoding.DecodeString(p.InlineData.Data)
				if err != nil {
					return nil, "", err
				}
				ext := "png"
				if strings.Contains(p.InlineData.MimeType, "jpeg") {
					ext = "jpg"
				}
				return imgBytes, "generated." + ext, nil
			}
		}
	}
	return nil, "", fmt.Errorf("không nhận được ảnh từ Gemini")
}

func (c *Client) generateOpenAIImage(ctx context.Context, prompt string) ([]byte, string, error) {
	payload := map[string]any{
		"model":           c.cfg.OpenAIImageModel,
		"prompt":          prompt,
		"n":               1,
		"response_format": "b64_json",
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.OpenAIBaseURL+"/images/generations", bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.OpenAIAPIKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("openai image error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed struct {
		Data []struct {
			B64JSON string `json:"b64_json"`
			URL     string `json:"url"`
		} `json:"data"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, "", err
	}
	if len(parsed.Data) == 0 {
		return nil, "", fmt.Errorf("không nhận được ảnh từ OpenAI")
	}
	if parsed.Data[0].B64JSON != "" {
		b, err := base64.StdEncoding.DecodeString(parsed.Data[0].B64JSON)
		return b, "generated.png", err
	}
	if parsed.Data[0].URL != "" {
		r, err := http.NewRequestWithContext(ctx, http.MethodGet, parsed.Data[0].URL, nil)
		if err != nil {
			return nil, "", err
		}
		dl, err := c.httpClient.Do(r)
		if err != nil {
			return nil, "", err
		}
		defer dl.Body.Close()
		b, err := io.ReadAll(io.LimitReader(dl.Body, 20<<20))
		return b, "generated.png", err
	}
	return nil, "", fmt.Errorf("dữ liệu ảnh trống")
}

// GenerateSpeech synthesizes speech audio using Gemini TTS or OpenAI TTS.
func (c *Client) GenerateSpeech(ctx context.Context, text string) ([]byte, string, error) {
	if c.cfg.AIProvider == "openai" || (c.cfg.GeminiAPIKey == "" && c.cfg.OpenAIAPIKey != "") {
		return c.generateOpenAISpeech(ctx, text)
	}
	return c.generateGeminiSpeech(ctx, text)
}

func (c *Client) generateOpenAISpeech(ctx context.Context, text string) ([]byte, string, error) {
	payload := map[string]any{
		"model":           c.cfg.OpenAITTSModel,
		"input":           text,
		"voice":           c.cfg.OpenAITTSVoice,
		"response_format": "mp3",
	}
	body, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.OpenAIBaseURL+"/audio/speech", bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.cfg.OpenAIAPIKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 25<<20))
	if err != nil {
		return nil, "", err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("openai tts error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	return raw, "speech.mp3", nil
}

func (c *Client) generateGeminiSpeech(ctx context.Context, text string) ([]byte, string, error) {
	payload := map[string]any{
		"contents": []map[string]any{
			{"parts": []map[string]any{{"text": text}}},
		},
		"generationConfig": map[string]any{
			"responseModalities": []string{"AUDIO"},
			"speechConfig": map[string]any{
				"voiceConfig": map[string]any{
					"prebuiltVoiceConfig": map[string]any{
						"voiceName": c.cfg.GeminiTTSVoice,
					},
				},
			},
		},
	}
	body, _ := json.Marshal(payload)
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", c.cfg.GeminiTTSModel)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.cfg.GeminiAPIKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("gemini tts error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					InlineData *struct {
						MimeType string `json:"mimeType"`
						Data     string `json:"data"`
					} `json:"inlineData"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, "", err
	}
	for _, cand := range parsed.Candidates {
		for _, p := range cand.Content.Parts {
			if p.InlineData != nil && p.InlineData.Data != "" {
				audioBytes, err := base64.StdEncoding.DecodeString(p.InlineData.Data)
				if err != nil {
					return nil, "", err
				}
				if strings.Contains(p.InlineData.MimeType, "L16") || strings.Contains(p.InlineData.MimeType, "pcm") {
					return wrapPCMAsWAV(audioBytes, 24000, 1, 16), "speech.wav", nil
				}
				return audioBytes, "speech.mp3", nil
			}
		}
	}
	return nil, "", fmt.Errorf("không nhận được âm thanh từ Gemini")
}

func wrapPCMAsWAV(pcm []byte, sampleRate, channels, bitsPerSample int) []byte {
	byteRate := sampleRate * channels * bitsPerSample / 8
	blockAlign := channels * bitsPerSample / 8
	dataSize := len(pcm)
	buf := make([]byte, 44+dataSize)
	copy(buf[0:4], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:8], uint32(36+dataSize))
	copy(buf[8:12], "WAVE")
	copy(buf[12:16], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:20], 16)
	binary.LittleEndian.PutUint16(buf[20:22], 1)
	binary.LittleEndian.PutUint16(buf[22:24], uint16(channels))
	binary.LittleEndian.PutUint32(buf[24:28], uint32(sampleRate))
	binary.LittleEndian.PutUint32(buf[28:32], uint32(byteRate))
	binary.LittleEndian.PutUint16(buf[32:34], uint16(blockAlign))
	binary.LittleEndian.PutUint16(buf[34:36], uint16(bitsPerSample))
	copy(buf[36:40], "data")
	binary.LittleEndian.PutUint32(buf[40:44], uint32(dataSize))
	copy(buf[44:], pcm)
	return buf
}

// GenerateVideo generates a short video using Gemini Veo predictLongRunning.
func (c *Client) GenerateVideo(ctx context.Context, prompt string) ([]byte, string, error) {
	if c.cfg.GeminiAPIKey == "" {
		return nil, "", fmt.Errorf("tạo video yêu cầu GEMINI_API_KEY")
	}
	payload := map[string]any{
		"instances": []map[string]any{
			{"prompt": prompt},
		},
	}
	body, _ := json.Marshal(payload)
	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:predictLongRunning", c.cfg.GeminiVideoModel)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", c.cfg.GeminiAPIKey)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()

	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", fmt.Errorf("gemini video error (%d): %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var op struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &op); err != nil || op.Name == "" {
		return nil, "", fmt.Errorf("không tạo được tác vụ video: %s", string(raw))
	}

	pollURL := "https://generativelanguage.googleapis.com/v1beta/" + strings.TrimLeft(op.Name, "/")
	for i := 0; i < 60; i++ {
		select {
		case <-ctx.Done():
			return nil, "", ctx.Err()
		case <-time.After(3 * time.Second):
		}

		pReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, pollURL, nil)
		pReq.Header.Set("x-goog-api-key", c.cfg.GeminiAPIKey)
		pResp, err := c.httpClient.Do(pReq)
		if err != nil {
			continue
		}
		pRaw, _ := io.ReadAll(pResp.Body)
		pResp.Body.Close()

		var status struct {
			Done     bool `json:"done"`
			Error    *struct {
				Message string `json:"message"`
			} `json:"error"`
			Response *struct {
				GenerateVideoResponse struct {
					GeneratedSamples []struct {
						Video struct {
							URI string `json:"uri"`
						} `json:"video"`
					} `json:"generatedSamples"`
				} `json:"generateVideoResponse"`
			} `json:"response"`
		}
		if json.Unmarshal(pRaw, &status) != nil || !status.Done {
			continue
		}
		if status.Error != nil {
			return nil, "", fmt.Errorf("tạo video thất bại: %s", status.Error.Message)
		}
		samples := status.Response.GenerateVideoResponse.GeneratedSamples
		if len(samples) == 0 || samples[0].Video.URI == "" {
			return nil, "", fmt.Errorf("không có video trả về")
		}

		dlReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, samples[0].Video.URI, nil)
		dlReq.Header.Set("x-goog-api-key", c.cfg.GeminiAPIKey)
		dlResp, err := c.httpClient.Do(dlReq)
		if err != nil {
			return nil, "", err
		}
		videoBytes, err := io.ReadAll(io.LimitReader(dlResp.Body, 50<<20))
		dlResp.Body.Close()
		return videoBytes, "generated.mp4", err
	}
	return nil, "", fmt.Errorf("quá thời gian chờ tạo video")
}
