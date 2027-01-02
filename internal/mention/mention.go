package mention

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"
)

type User struct {
	ID        int64  `json:"id"`
	IsBot     bool   `json:"is_bot"`
	FirstName string `json:"first_name"`
	Username  string `json:"username"`
}

type Chat struct {
	ID   int64  `json:"id"`
	Type string `json:"type"`
}

type Entity struct {
	Type   string `json:"type"`
	Offset int    `json:"offset"`
	Length int    `json:"length"`
}

type PhotoSize struct {
	FileID   string `json:"file_id"`
	FileSize int    `json:"file_size"`
	Width    int    `json:"width"`
	Height   int    `json:"height"`
}

type Video struct {
	FileID   string `json:"file_id"`
	MimeType string `json:"mime_type"`
	FileName string `json:"file_name"`
}

type Audio struct {
	FileID   string `json:"file_id"`
	MimeType string `json:"mime_type"`
	FileName string `json:"file_name"`
}

type Voice struct {
	FileID   string `json:"file_id"`
	MimeType string `json:"mime_type"`
}

type Document struct {
	FileID   string `json:"file_id"`
	MimeType string `json:"mime_type"`
	FileName string `json:"file_name"`
}

type Message struct {
	MessageID       int64       `json:"message_id"`
	From            *User       `json:"from"`
	Chat            Chat        `json:"chat"`
	Text            string      `json:"text"`
	Caption         string      `json:"caption"`
	Entities        []Entity    `json:"entities"`
	CaptionEntities []Entity    `json:"caption_entities"`
	Photo           []PhotoSize `json:"photo"`
	Video           *Video      `json:"video"`
	Audio           *Audio      `json:"audio"`
	Voice           *Voice      `json:"voice"`
	Document        *Document   `json:"document"`
	ReplyToMessage  *Message    `json:"reply_to_message"`
}

var multiSpace = regexp.MustCompile(`\s+`)

func sliceUTF16(text string, offset, length int) string {
	u := utf16.Encode([]rune(text))
	if offset < 0 || length < 0 || offset+length > len(u) {
		return ""
	}
	return string(utf16.Decode(u[offset : offset+length]))
}

// IsBotMentioned checks whether msg tags @botUsername via entities or text fallback.
func IsBotMentioned(msg *Message, botUsername string) bool {
	if msg == nil || botUsername == "" {
		return false
	}
	target := "@" + strings.ToLower(botUsername)
	text := msg.Text
	if text == "" {
		text = msg.Caption
	}
	entities := msg.Entities
	if len(entities) == 0 {
		entities = msg.CaptionEntities
	}
	for _, e := range entities {
		if e.Type == "mention" {
			if strings.ToLower(sliceUTF16(text, e.Offset, e.Length)) == target {
				return true
			}
		}
	}
	escaped := regexp.QuoteMeta(botUsername)
	re := regexp.MustCompile(`(?i)(^|\s)@` + escaped + `($|\s|[.,!?:;])`)
	return re.MatchString(text)
}

func IsReplyToBot(msg *Message, botID int64) bool {
	return msg != nil && msg.ReplyToMessage != nil && msg.ReplyToMessage.From != nil &&
		botID != 0 && msg.ReplyToMessage.From.ID == botID
}

func ShouldRespond(msg *Message, botID int64, botUsername string) bool {
	if msg == nil {
		return false
	}
	if msg.Chat.Type == "private" {
		return true
	}
	if IsBotMentioned(msg, botUsername) {
		return true
	}
	return IsReplyToBot(msg, botID)
}

func StripBotMention(text, botUsername string) string {
	if text == "" {
		return ""
	}
	if botUsername == "" {
		return strings.TrimSpace(text)
	}
	escaped := regexp.QuoteMeta(botUsername)
	re := regexp.MustCompile(`(?i)@` + escaped + `($|\s|[.,!?:;])`)
	cleaned := re.ReplaceAllString(text, "$1")
	cleaned = multiSpace.ReplaceAllString(cleaned, " ")
	return strings.TrimSpace(cleaned)
}

func GetRepliedText(msg *Message) string {
	if msg == nil || msg.ReplyToMessage == nil {
		return ""
	}
	t := msg.ReplyToMessage.Text
	if t == "" {
		t = msg.ReplyToMessage.Caption
	}
	return strings.TrimSpace(t)
}

// BuildPrompt constructs the prompt for AI from the message and optional replied message.
func BuildPrompt(msg *Message, botUsername string, hasMedia bool) string {
	if msg == nil {
		return ""
	}
	rawText := msg.Text
	if rawText == "" {
		rawText = msg.Caption
	}
	userText := StripBotMention(rawText, botUsername)
	repliedText := GetRepliedText(msg)

	if userText == "" && repliedText == "" && !hasMedia {
		return ""
	}

	if repliedText != "" {
		senderName := "Người dùng"
		if msg.ReplyToMessage != nil && msg.ReplyToMessage.From != nil {
			if msg.ReplyToMessage.From.FirstName != "" {
				senderName = msg.ReplyToMessage.From.FirstName
			} else if msg.ReplyToMessage.From.Username != "" {
				senderName = msg.ReplyToMessage.From.Username
			}
		}
		question := userText
		if question == "" {
			question = "Hãy giải thích hoặc trả lời nội dung tin nhắn trên."
		}
		return fmt.Sprintf("[Tin nhắn được reply từ %s]\n%s\n\n[Yêu cầu]\n%s", senderName, repliedText, question)
	}

	if userText == "" && hasMedia {
		return "Hãy mô tả, phân tích hoặc giải thích nội dung media/tệp này."
	}

	return userText
}
