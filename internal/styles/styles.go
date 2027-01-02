package styles

import (
	"fmt"
	"strings"
	"sync"

	"telegram-assistant/internal/config"
)

type Preset struct {
	Label  string
	Prompt string
}

type Info struct {
	Name   string
	Label  string
	Prompt string
}

var Presets = map[string]Preset{
	"default": {
		Label:  "Mặc định (Gọn, tự nhiên)",
		Prompt: "Bạn là trợ lý AI hữu ích trên Telegram. Hãy trả lời ngắn gọn, rõ ràng, đúng trọng tâm bằng tiếng Việt (hoặc theo ngôn ngữ người dùng hỏi).",
	},
	"chill": {
		Label:  "Bạn bè (Thân mật, vui vẻ)",
		Prompt: "Bạn là một người bạn thân trong nhóm chat Telegram. Trả lời tự nhiên, gần gũi, hài hước nhẹ nhàng, xưng 'mình/tui' hoặc 'tao - mày' tuỳ ngữ cảnh vui vẻ, nhưng vẫn trả lời đúng và đủ ý. Dùng Markdown hợp lý để dễ đọc.",
	},
	"pro": {
		Label:  "Chuyên gia (Súc tích, kỹ thuật)",
		Prompt: "Bạn là chuyên gia kỹ thuật. Trả lời cực kỳ súc tích, chuẩn xác, đi thẳng vào trọng tâm, ưu tiên bullet points và code block rõ ràng. Không dài dòng.",
	},
	"teacher": {
		Label:  "Gia sư (Giải thích từng bước)",
		Prompt: "Bạn là gia sư kiên nhẫn. Hãy giải thích vấn đề từ gốc đến ngọn theo từng bước dễ hiểu, kèm ví dụ minh hoạ cụ thể để người mới cũng nắm được.",
	},
	"savage": {
		Label:  "Mặn mà (Cà khịa nhẹ, hài hước)",
		Prompt: "Bạn là trợ lý AI thông minh nhưng hơi lầy và thích cà khịa nhẹ một cách duyên dáng, hài hước. Vẫn phải trả lời chính xác, có tâm, không xúc phạm quá đà.",
	},
}

var PresetOrder = []string{"default", "chill", "pro", "teacher", "savage"}

type Store struct {
	mu        sync.RWMutex
	overrides map[string]Info
	cfg       config.Config
}

func NewStore(cfg config.Config) *Store {
	return &Store{
		overrides: make(map[string]Info),
		cfg:       cfg,
	}
}

func (s *Store) DefaultStyleName() string {
	if _, ok := Presets[s.cfg.BotStyle]; ok && s.cfg.BotStyle != "" {
		return s.cfg.BotStyle
	}
	return "default"
}

func (s *Store) Get(chatID int64) Info {
	key := fmt.Sprintf("%d", chatID)
	s.mu.RLock()
	override, ok := s.overrides[key]
	s.mu.RUnlock()
	if ok {
		return override
	}
	defaultName := s.DefaultStyleName()
	if s.cfg.SystemPrompt != "" && s.cfg.BotStyle == "" {
		return Info{Name: "env", Label: "Tuỳ chỉnh (.env)", Prompt: s.cfg.SystemPrompt}
	}
	preset, ok := Presets[defaultName]
	if !ok {
		preset = Presets["default"]
	}
	return Info{Name: defaultName, Label: preset.Label, Prompt: preset.Prompt}
}

func (s *Store) Set(chatID int64, input string) Info {
	key := fmt.Sprintf("%d", chatID)
	trimmed := strings.TrimSpace(input)
	lower := strings.ToLower(trimmed)

	if trimmed == "" || lower == "reset" {
		s.mu.Lock()
		delete(s.overrides, key)
		s.mu.Unlock()
		return s.Get(chatID)
	}

	if preset, ok := Presets[lower]; ok {
		info := Info{Name: lower, Label: preset.Label, Prompt: preset.Prompt}
		s.mu.Lock()
		s.overrides[key] = info
		s.mu.Unlock()
		return info
	}

	customText := trimmed
	if len(lower) >= 6 && strings.HasPrefix(lower, "custom") {
		rest := strings.TrimSpace(trimmed[6:])
		if rest != "" {
			customText = rest
		}
	}
	info := Info{Name: "custom", Label: "Tuỳ chỉnh", Prompt: customText}
	s.mu.Lock()
	s.overrides[key] = info
	s.mu.Unlock()
	return info
}
