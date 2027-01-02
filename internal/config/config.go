package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
)

type Config struct {
	TelegramBotToken string
	AIProvider       string

	GeminiAPIKey        string
	GeminiModel         string
	GeminiThinkingLevel string
	GeminiImageModel    string
	GeminiTTSModel      string
	GeminiTTSVoice      string
	GeminiVideoModel    string

	OpenAIAPIKey     string
	OpenAIBaseURL    string
	OpenAIModel      string
	OpenAIImageModel string
	OpenAITTSModel   string
	OpenAITTSVoice   string

	BotStyle       string
	SystemPrompt   string
	AllowedChatIDs map[string]struct{}
}

func Load() Config {
	_ = godotenv.Load()

	return Config{
		TelegramBotToken:    os.Getenv("TELEGRAM_BOT_TOKEN"),
		AIProvider:          strings.ToLower(strings.TrimSpace(getEnv("AI_PROVIDER", "gemini"))),
		GeminiAPIKey:        os.Getenv("GEMINI_API_KEY"),
		GeminiModel:         getEnv("GEMINI_MODEL", "gemini-3.5-flash-lite"),
		GeminiThinkingLevel: getEnv("GEMINI_THINKING_LEVEL", "minimal"),
		GeminiImageModel:    getEnv("GEMINI_IMAGE_MODEL", "gemini-2.5-flash-image"),
		GeminiTTSModel:      getEnv("GEMINI_TTS_MODEL", "gemini-2.5-flash-preview-tts"),
		GeminiTTSVoice:      getEnv("GEMINI_TTS_VOICE", "Kore"),
		GeminiVideoModel:    getEnv("GEMINI_VIDEO_MODEL", "veo-2.0-generate-001"),
		OpenAIAPIKey:        os.Getenv("OPENAI_API_KEY"),
		OpenAIBaseURL:       strings.TrimRight(getEnv("OPENAI_BASE_URL", "https://api.openai.com/v1"), "/"),
		OpenAIModel:         getEnv("OPENAI_MODEL", "gpt-4o-mini"),
		OpenAIImageModel:    getEnv("OPENAI_IMAGE_MODEL", "dall-e-3"),
		OpenAITTSModel:      getEnv("OPENAI_TTS_MODEL", "tts-1"),
		OpenAITTSVoice:      getEnv("OPENAI_TTS_VOICE", "alloy"),
		BotStyle:            strings.ToLower(strings.TrimSpace(os.Getenv("BOT_STYLE"))),
		SystemPrompt: getEnv(
			"SYSTEM_PROMPT",
			"Bạn là trợ lý AI hữu ích trên Telegram. Hãy trả lời ngắn gọn, rõ ràng, đúng trọng tâm bằng tiếng Việt (hoặc theo ngôn ngữ người dùng hỏi).",
		),
		AllowedChatIDs: parseAllowedChatIDs(os.Getenv("ALLOWED_CHAT_IDS")),
	}
}

func (c Config) Validate() error {
	if c.TelegramBotToken == "" {
		return fmt.Errorf("Thiếu TELEGRAM_BOT_TOKEN trong file .env")
	}
	switch c.AIProvider {
	case "gemini":
		if c.GeminiAPIKey == "" {
			return fmt.Errorf("AI_PROVIDER=gemini nhưng thiếu GEMINI_API_KEY trong file .env")
		}
	case "openai":
		if c.OpenAIAPIKey == "" {
			return fmt.Errorf("AI_PROVIDER=openai nhưng thiếu OPENAI_API_KEY trong file .env")
		}
	default:
		return fmt.Errorf("AI_PROVIDER không hợp lệ: %q. Chỉ hỗ trợ \"gemini\" hoặc \"openai\".", c.AIProvider)
	}
	return nil
}

func (c Config) IsChatAllowed(chatID int64) bool {
	if c.AllowedChatIDs == nil {
		return true
	}
	_, ok := c.AllowedChatIDs[fmt.Sprintf("%d", chatID)]
	return ok
}

func getEnv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func parseAllowedChatIDs(raw string) map[string]struct{} {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	out := make(map[string]struct{})
	for _, part := range strings.Split(raw, ",") {
		if id := strings.TrimSpace(part); id != "" {
			out[id] = struct{}{}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
