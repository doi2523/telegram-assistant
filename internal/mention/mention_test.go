package mention

import (
	"strings"
	"testing"
)

func TestMentionAndPrompt(t *testing.T) {
	botID := int64(999)
	botUsername := "AskHelperBot"

	t.Run("tag bot at start", func(t *testing.T) {
		msg := &Message{
			Text:     "@AskHelperBot giải thích async/await",
			Chat:     Chat{Type: "supergroup"},
			Entities: []Entity{{Type: "mention", Offset: 0, Length: 13}},
		}
		if !IsBotMentioned(msg, botUsername) || !ShouldRespond(msg, botID, botUsername) {
			t.Fatal("expected mention")
		}
		if got := BuildPrompt(msg, botUsername, false); got != "giải thích async/await" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("tag bot in middle", func(t *testing.T) {
		msg := &Message{
			Text:     "đoạn code này @AskHelperBot giải thích giúp mình",
			Chat:     Chat{Type: "group"},
			Entities: []Entity{{Type: "mention", Offset: 14, Length: 13}},
		}
		if !IsBotMentioned(msg, botUsername) {
			t.Fatal("expected mention")
		}
		if got := StripBotMention(msg.Text, botUsername); got != "đoạn code này giải thích giúp mình" {
			t.Fatalf("got %q", got)
		}
	})

	t.Run("reply and tag", func(t *testing.T) {
		msg := &Message{
			Text:     "@AskHelperBot giải thích ngắn gọn",
			Chat:     Chat{Type: "supergroup"},
			Entities: []Entity{{Type: "mention", Offset: 0, Length: 13}},
			ReplyToMessage: &Message{
				From: &User{ID: 123, FirstName: "An"},
				Text: "Zero-knowledge proof là gì?",
			},
		}
		prompt := BuildPrompt(msg, botUsername, false)
		if !strings.Contains(prompt, "[Tin nhắn được reply từ An]") ||
			!strings.Contains(prompt, "Zero-knowledge proof là gì?") ||
			!strings.Contains(prompt, "giải thích ngắn gọn") {
			t.Fatalf("unexpected prompt: %s", prompt)
		}
	})

	t.Run("reply and tag only", func(t *testing.T) {
		msg := &Message{
			Text:     "@AskHelperBot",
			Chat:     Chat{Type: "group"},
			Entities: []Entity{{Type: "mention", Offset: 0, Length: 13}},
			ReplyToMessage: &Message{
				From: &User{ID: 123, FirstName: "Bình"},
				Text: "429 Too Many Requests",
			},
		}
		prompt := BuildPrompt(msg, botUsername, false)
		if !strings.Contains(prompt, "429 Too Many Requests") ||
			!strings.Contains(prompt, "Hãy giải thích hoặc trả lời nội dung tin nhắn trên") {
			t.Fatalf("unexpected prompt: %s", prompt)
		}
	})

	t.Run("reply directly to bot", func(t *testing.T) {
		msg := &Message{
			Text: "cho mình ví dụ cụ thể hơn",
			Chat: Chat{Type: "group"},
			ReplyToMessage: &Message{
				From: &User{ID: 999, IsBot: true, FirstName: "AskHelperBot"},
				Text: "Câu trả lời trước đó...",
			},
		}
		if !ShouldRespond(msg, botID, botUsername) {
			t.Fatal("expected respond")
		}
	})

	t.Run("ignore unrelated group message", func(t *testing.T) {
		msg := &Message{
			Text: "hôm nay ăn gì mọi người",
			Chat: Chat{Type: "supergroup"},
		}
		if ShouldRespond(msg, botID, botUsername) {
			t.Fatal("expected ignore")
		}
	})
}
