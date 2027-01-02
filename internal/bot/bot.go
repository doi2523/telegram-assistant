package bot

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"telegram-assistant/internal/ai"
	"telegram-assistant/internal/config"
	"telegram-assistant/internal/format"
	"telegram-assistant/internal/mention"
	"telegram-assistant/internal/styles"
	"telegram-assistant/internal/telegram"
)

const (
	telegramMaxLen   = 4096
	telegramSplitLen = 3500
	autoDeleteDelay  = 60 * time.Second
	editInterval     = 800 * time.Millisecond
)

type Bot struct {
	cfg    config.Config
	tg     *telegram.Client
	ai     *ai.Client
	styles *styles.Store
	me     *mention.User
	wg     sync.WaitGroup
}

func New(cfg config.Config) *Bot {
	return &Bot{
		cfg:    cfg,
		tg:     telegram.NewClient(cfg.TelegramBotToken),
		ai:     ai.NewClient(cfg),
		styles: styles.NewStore(cfg),
	}
}

func (b *Bot) Run(ctx context.Context) error {
	me, err := b.tg.GetMe(ctx)
	if err != nil {
		return fmt.Errorf("getMe failed: %w", err)
	}
	b.me = me
	log.Printf("Bot @%s đã sẵn sàng! (provider=%s)", me.Username, b.cfg.AIProvider)

	var offset int64
	for {
		select {
		case <-ctx.Done():
			b.wg.Wait()
			return nil
		default:
		}

		updates, err := b.tg.GetUpdates(ctx, offset, 30)
		if err != nil {
			if ctx.Err() != nil {
				b.wg.Wait()
				return nil
			}
			log.Printf("getUpdates error: %v", err)
			select {
			case <-ctx.Done():
				b.wg.Wait()
				return nil
			case <-time.After(2 * time.Second):
			}
			continue
		}

		for _, u := range updates {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			if u.Message == nil {
				continue
			}
			msg := u.Message
			b.wg.Add(1)
			go func() {
				defer b.wg.Done()
				b.handleMessage(ctx, msg)
			}()
		}
	}
}

func (b *Bot) handleMessage(ctx context.Context, msg *mention.Message) {
	if msg.From != nil && msg.From.IsBot {
		return
	}

	text := strings.TrimSpace(msg.Text)
	if text == "" {
		text = strings.TrimSpace(msg.Caption)
	}

	if strings.HasPrefix(text, "/") {
		b.handleCommand(ctx, msg, text)
		return
	}

	if !b.cfg.IsChatAllowed(msg.Chat.ID) {
		return
	}
	if !mention.ShouldRespond(msg, b.me.ID, b.me.Username) {
		return
	}
	b.handleQuestion(ctx, msg, "")
}

func (b *Bot) parseCommand(raw string) (cmd, arg string) {
	fields := strings.SplitN(strings.TrimSpace(raw), " ", 2)
	head := strings.TrimPrefix(fields[0], "/")
	if at := strings.IndexByte(head, '@'); at >= 0 {
		target := head[at+1:]
		if !strings.EqualFold(target, b.me.Username) {
			return "", ""
		}
		head = head[:at]
	}
	if len(fields) == 2 {
		arg = strings.TrimSpace(fields[1])
	}
	return strings.ToLower(head), arg
}

func (b *Bot) handleCommand(ctx context.Context, msg *mention.Message, raw string) {
	cmd, arg := b.parseCommand(raw)
	if cmd == "" {
		return
	}

	switch cmd {
	case "id":
		chatType := msg.Chat.Type
		if chatType == "" {
			chatType = "unknown"
		}
		var userID int64
		if msg.From != nil {
			userID = msg.From.ID
		}
		sent, err := b.replyFormatted(ctx, msg.Chat.ID, 0,
			fmt.Sprintf("**Chat ID:** `%d`\n**Loại chat:** `%s`\n**User ID:** `%d`", msg.Chat.ID, chatType, userID))
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, sent.MessageID)
		}
		_ = b.tg.DeleteMessage(ctx, msg.Chat.ID, msg.MessageID)
		return
	}

	if !b.cfg.IsChatAllowed(msg.Chat.ID) {
		return
	}

	switch cmd {
	case "start":
		u := b.me.Username
		sent, err := b.tg.SendMessage(ctx, msg.Chat.ID,
			fmt.Sprintf("Xin chào! Mình là @%s (AI: %s).\n\n"+
				"Cách dùng trong nhóm:\n"+
				"• @%s nội dung cần hỏi\n"+
				"• nội dung cần hỏi @%s giải thích\n"+
				"• Reply tin nhắn (chữ, ảnh, video, âm thanh, file) rồi tag @%s\n"+
				"• Reply trực tiếp tin nhắn của mình để hỏi tiếp\n"+
				"• /ask, /img, /tts, /video, /file, /send, /style, /help",
				u, b.cfg.AIProvider, u, u, u),
			telegram.SendOptions{})
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, sent.MessageID)
		}

	case "help":
		u := b.me.Username
		sent, err := b.replyFormatted(ctx, msg.Chat.ID, 0,
			fmt.Sprintf("**Hướng dẫn nhanh:**\n"+
				"1. Tag @%s ở đầu, giữa, hoặc cuối câu để hỏi AI.\n"+
				"2. Gửi hoặc reply ảnh, video, ghi âm/audio, hoặc tài liệu rồi tag @%s.\n"+
				"3. Chat riêng (DM) với bot thì không cần tag.\n"+
				"4. `/img <mô tả>` — Tạo và gửi ảnh AI.\n"+
				"5. `/tts <nội dung>` (hoặc `/voice`) — Chuyển chữ thành giọng nói.\n"+
				"6. `/video <mô tả>` — Tạo và gửi video ngắn (Gemini Veo).\n"+
				"7. `/file <tên_file> <yêu cầu>` — Tạo nội dung & gửi thành tệp tải về.\n"+
				"8. `/send <photo|video|audio|voice|doc> <url> [caption]` — Gửi media từ URL.\n"+
				"9. `/style` — Xem hoặc đổi phong cách trả lời.", u, u))
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, sent.MessageID)
		}

	case "style":
		b.handleStyle(ctx, msg, arg)

	case "ask":
		cleaned := mention.StripBotMention(arg, b.me.Username)
		if cleaned == "" && msg.ReplyToMessage == nil {
			sent, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Ví dụ: `/ask giải thích HTTP 403 là gì`", telegram.SendOptions{
				ReplyToMessageID: msg.MessageID,
			})
			if err == nil {
				b.scheduleDelete(msg.Chat.ID, sent.MessageID)
			}
			return
		}
		var prompt string
		if cleaned != "" {
			cloned := *msg
			cloned.Text = cleaned
			prompt = mention.BuildPrompt(&cloned, b.me.Username, hasAnyMedia(msg))
		} else {
			prompt = mention.BuildPrompt(msg, b.me.Username, hasAnyMedia(msg))
		}
		b.handleQuestion(ctx, msg, prompt)

	case "img", "image":
		b.handleImageGen(ctx, msg, arg)

	case "tts", "voice":
		b.handleTTS(ctx, msg, arg)

	case "video":
		b.handleVideoGen(ctx, msg, arg)

	case "file":
		b.handleFileGen(ctx, msg, arg)

	case "send":
		b.handleSendURL(ctx, msg, arg)
	}
}

func (b *Bot) handleStyle(ctx context.Context, msg *mention.Message, arg string) {
	if arg == "" {
		current := b.styles.Get(msg.Chat.ID)
		var lines []string
		for _, k := range styles.PresetOrder {
			lines = append(lines, fmt.Sprintf("• `%s`: %s", k, styles.Presets[k].Label))
		}
		sent, err := b.replyFormatted(ctx, msg.Chat.ID, 0,
			fmt.Sprintf("**Phong cách hiện tại:** `%s` (%s)\n\n"+
				"**Các phong cách có sẵn:**\n%s\n\n"+
				"**Cách đổi:**\n"+
				"• `/style chill` (chọn preset)\n"+
				"• `/style custom trả lời kiểu kiếm hiệp` (tuỳ chỉnh tự do)\n"+
				"• `/style reset` (về mặc định)",
				current.Name, current.Label, strings.Join(lines, "\n")))
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, sent.MessageID)
		}
		_ = b.tg.DeleteMessage(ctx, msg.Chat.ID, msg.MessageID)
		return
	}

	updated := b.styles.Set(msg.Chat.ID, arg)
	sent, err := b.replyFormatted(ctx, msg.Chat.ID, 0,
		fmt.Sprintf("Đã đổi phong cách sang **%s** (%s).", updated.Name, updated.Label))
	if err == nil {
		b.scheduleDelete(msg.Chat.ID, sent.MessageID)
	}
	_ = b.tg.DeleteMessage(ctx, msg.Chat.ID, msg.MessageID)
}

func (b *Bot) handleImageGen(ctx context.Context, msg *mention.Message, prompt string) {
	if prompt == "" {
		prompt = mention.GetRepliedText(msg)
	}
	if prompt == "" {
		sent, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Ví dụ: `/img một chú mèo phi hành gia trên mặt trăng`", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, sent.MessageID)
		}
		return
	}

	statusMsg, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Đang tạo ảnh, chờ tí nhé...", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
	if err != nil {
		return
	}
	_ = b.tg.SendChatAction(ctx, msg.Chat.ID, "upload_photo")

	imgBytes, fileName, err := b.ai.GenerateImage(ctx, prompt)
	if err != nil {
		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, statusMsg.MessageID, "Lỗi tạo ảnh: "+err.Error(), telegram.SendOptions{})
		return
	}

	if _, err := b.tg.SendMediaBytes(ctx, "sendPhoto", "photo", msg.Chat.ID, msg.MessageID, fileName, imgBytes, ""); err != nil {
		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, statusMsg.MessageID, "Lỗi gửi ảnh: "+err.Error(), telegram.SendOptions{})
		return
	}
	_ = b.tg.DeleteMessage(ctx, msg.Chat.ID, statusMsg.MessageID)
}

func (b *Bot) handleTTS(ctx context.Context, msg *mention.Message, text string) {
	if text == "" {
		text = mention.GetRepliedText(msg)
	}
	if text == "" {
		sent, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Ví dụ: `/tts Xin chào mọi người` hoặc reply tin nhắn rồi gõ `/tts`", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, sent.MessageID)
		}
		return
	}

	statusMsg, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Đang tạo âm thanh...", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
	if err != nil {
		return
	}
	_ = b.tg.SendChatAction(ctx, msg.Chat.ID, "upload_voice")

	audioBytes, fileName, err := b.ai.GenerateSpeech(ctx, text)
	if err != nil {
		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, statusMsg.MessageID, "Lỗi tạo âm thanh: "+err.Error(), telegram.SendOptions{})
		return
	}

	if _, err := b.tg.SendMediaBytes(ctx, "sendAudio", "audio", msg.Chat.ID, msg.MessageID, fileName, audioBytes, ""); err != nil {
		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, statusMsg.MessageID, "Lỗi gửi âm thanh: "+err.Error(), telegram.SendOptions{})
		return
	}
	_ = b.tg.DeleteMessage(ctx, msg.Chat.ID, statusMsg.MessageID)
}

func (b *Bot) handleVideoGen(ctx context.Context, msg *mention.Message, prompt string) {
	if prompt == "" {
		prompt = mention.GetRepliedText(msg)
	}
	if prompt == "" {
		sent, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Ví dụ: `/video sóng biển vỗ nhẹ lúc hoàng hôn`", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, sent.MessageID)
		}
		return
	}

	statusMsg, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Đang tạo video (có thể mất 30-90 giây)...", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
	if err != nil {
		return
	}
	_ = b.tg.SendChatAction(ctx, msg.Chat.ID, "upload_video")

	videoBytes, fileName, err := b.ai.GenerateVideo(ctx, prompt)
	if err != nil {
		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, statusMsg.MessageID, "Lỗi tạo video: "+err.Error(), telegram.SendOptions{})
		return
	}

	if _, err := b.tg.SendMediaBytes(ctx, "sendVideo", "video", msg.Chat.ID, msg.MessageID, fileName, videoBytes, ""); err != nil {
		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, statusMsg.MessageID, "Lỗi gửi video: "+err.Error(), telegram.SendOptions{})
		return
	}
	_ = b.tg.DeleteMessage(ctx, msg.Chat.ID, statusMsg.MessageID)
}

func (b *Bot) handleFileGen(ctx context.Context, msg *mention.Message, arg string) {
	parts := strings.SplitN(arg, " ", 2)
	if len(parts) < 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
		sent, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Ví dụ: `/file hello.py viết script Python đọc file CSV`", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, sent.MessageID)
		}
		return
	}
	fileName := strings.TrimSpace(parts[0])
	prompt := fmt.Sprintf("Chỉ trả về nội dung thuần túy cho tệp `%s` theo yêu cầu sau, không bọc trong markdown code fence hay giải thích thêm:\n%s", fileName, strings.TrimSpace(parts[1]))

	statusMsg, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Đang tạo tệp "+fileName+"...", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
	if err != nil {
		return
	}
	_ = b.tg.SendChatAction(ctx, msg.Chat.ID, "upload_document")

	content, err := b.ai.Ask(ctx, ai.AskRequest{Prompt: prompt}, nil)
	if err != nil {
		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, statusMsg.MessageID, "Lỗi tạo tệp: "+err.Error(), telegram.SendOptions{})
		return
	}

	if _, err := b.tg.SendMediaBytes(ctx, "sendDocument", "document", msg.Chat.ID, msg.MessageID, fileName, []byte(content), ""); err != nil {
		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, statusMsg.MessageID, "Lỗi gửi tệp: "+err.Error(), telegram.SendOptions{})
		return
	}
	_ = b.tg.DeleteMessage(ctx, msg.Chat.ID, statusMsg.MessageID)
}

func (b *Bot) handleSendURL(ctx context.Context, msg *mention.Message, arg string) {
	parts := strings.SplitN(arg, " ", 3)
	if len(parts) < 2 {
		sent, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Ví dụ: `/send photo https://example.com/a.jpg chú thích` (hỗ trợ: photo, video, audio, voice, doc)", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, sent.MessageID)
		}
		return
	}
	kind := strings.ToLower(strings.TrimSpace(parts[0]))
	mediaURL := strings.TrimSpace(parts[1])
	caption := ""
	if len(parts) == 3 {
		caption = strings.TrimSpace(parts[2])
	}

	methodMap := map[string][2]string{
		"photo": {"sendPhoto", "photo"},
		"image": {"sendPhoto", "photo"},
		"video": {"sendVideo", "video"},
		"audio": {"sendAudio", "audio"},
		"voice": {"sendVoice", "voice"},
		"doc":   {"sendDocument", "document"},
		"file":  {"sendDocument", "document"},
	}
	target, ok := methodMap[kind]
	if !ok || (!strings.HasPrefix(mediaURL, "http://") && !strings.HasPrefix(mediaURL, "https://")) {
		_, _ = b.tg.SendMessage(ctx, msg.Chat.ID, "Loại media hoặc URL không hợp lệ.", telegram.SendOptions{ReplyToMessageID: msg.MessageID})
		return
	}

	if _, err := b.tg.SendMediaURL(ctx, target[0], target[1], msg.Chat.ID, msg.MessageID, mediaURL, caption); err != nil {
		_, _ = b.tg.SendMessage(ctx, msg.Chat.ID, "Lỗi gửi media: "+err.Error(), telegram.SendOptions{ReplyToMessageID: msg.MessageID})
	}
}

func hasAnyMedia(msg *mention.Message) bool {
	if msg == nil {
		return false
	}
	has := func(m *mention.Message) bool {
		return m != nil && (len(m.Photo) > 0 || m.Video != nil || m.Audio != nil || m.Voice != nil || m.Document != nil)
	}
	return has(msg) || has(msg.ReplyToMessage)
}

func (b *Bot) collectMedia(ctx context.Context, msg *mention.Message) []ai.MediaInput {
	var out []ai.MediaInput
	collectFrom := func(m *mention.Message) {
		if m == nil {
			return
		}
		if len(m.Photo) > 0 {
			largest := m.Photo[len(m.Photo)-1]
			if data, mime, name, err := b.tg.DownloadFile(ctx, largest.FileID, "image/jpeg"); err == nil {
				out = append(out, ai.MediaInput{Data: data, MimeType: mime, FileName: name})
			}
		}
		if m.Video != nil {
			if data, mime, name, err := b.tg.DownloadFile(ctx, m.Video.FileID, m.Video.MimeType); err == nil {
				out = append(out, ai.MediaInput{Data: data, MimeType: mime, FileName: name})
			}
		}
		if m.Audio != nil {
			if data, mime, name, err := b.tg.DownloadFile(ctx, m.Audio.FileID, m.Audio.MimeType); err == nil {
				out = append(out, ai.MediaInput{Data: data, MimeType: mime, FileName: name})
			}
		}
		if m.Voice != nil {
			if data, mime, name, err := b.tg.DownloadFile(ctx, m.Voice.FileID, m.Voice.MimeType); err == nil {
				out = append(out, ai.MediaInput{Data: data, MimeType: mime, FileName: name})
			}
		}
		if m.Document != nil {
			if data, mime, name, err := b.tg.DownloadFile(ctx, m.Document.FileID, m.Document.MimeType); err == nil {
				out = append(out, ai.MediaInput{Data: data, MimeType: mime, FileName: name})
			}
		}
	}
	collectFrom(msg)
	if len(out) == 0 && msg.ReplyToMessage != nil {
		collectFrom(msg.ReplyToMessage)
	}
	return out
}

func (b *Bot) handleQuestion(ctx context.Context, msg *mention.Message, customPrompt string) {
	hasMedia := hasAnyMedia(msg)
	prompt := customPrompt
	if prompt == "" {
		prompt = mention.BuildPrompt(msg, b.me.Username, hasMedia)
	}
	if prompt == "" {
		hint, err := b.tg.SendMessage(ctx, msg.Chat.ID,
			fmt.Sprintf("Bạn hãy nhập nội dung sau khi tag @%s hoặc reply một tin nhắn rồi tag mình nhé.", b.me.Username),
			telegram.SendOptions{ReplyToMessageID: msg.MessageID})
		if err == nil {
			b.scheduleDelete(msg.Chat.ID, hint.MessageID)
		}
		return
	}

	thinkingMsg, err := b.tg.SendMessage(ctx, msg.Chat.ID, "Đang nấu câu trả lời, chờ tí nhé...", telegram.SendOptions{
		ReplyToMessageID: msg.MessageID,
	})
	if err != nil {
		return
	}
	_ = b.tg.SendChatAction(ctx, msg.Chat.ID, "typing")

	var media []ai.MediaInput
	if hasMedia {
		media = b.collectMedia(ctx, msg)
	}

	typingCtx, stopTyping := context.WithCancel(ctx)
	defer stopTyping()
	go func() {
		ticker := time.NewTicker(4 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-typingCtx.Done():
				return
			case <-ticker.C:
				_ = b.tg.SendChatAction(typingCtx, msg.Chat.ID, "typing")
			}
		}
	}()

	var mu sync.Mutex
	var lastEdit time.Time
	var lastPreview string

	style := b.styles.Get(msg.Chat.ID)
	answer, err := b.ai.Ask(ctx, ai.AskRequest{
		Prompt:       prompt,
		SystemPrompt: style.Prompt,
		Media:        media,
	}, func(partial string) {
		mu.Lock()
		now := time.Now()
		if now.Sub(lastEdit) < editInterval {
			mu.Unlock()
			return
		}
		preview := partial
		if len(preview) > telegramMaxLen-2 {
			preview = preview[:telegramMaxLen-2]
		}
		preview = strings.TrimSpace(preview)
		if preview == "" || preview == lastPreview {
			mu.Unlock()
			return
		}
		lastEdit = now
		lastPreview = preview
		mu.Unlock()

		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, thinkingMsg.MessageID, preview+" ▍", telegram.SendOptions{})
	})
	stopTyping()

	if err != nil {
		log.Printf("Error handling question: %v", err)
		_ = b.tg.EditMessageText(ctx, msg.Chat.ID, thinkingMsg.MessageID, "Có lỗi xảy ra khi xử lý: "+err.Error(), telegram.SendOptions{})
		return
	}

	chunks := splitMessage(answer, telegramSplitLen)
	b.editFormatted(ctx, msg.Chat.ID, thinkingMsg.MessageID, chunks[0])
	for i := 1; i < len(chunks); i++ {
		_, _ = b.replyFormatted(ctx, msg.Chat.ID, 0, chunks[i])
	}
}

func (b *Bot) editFormatted(ctx context.Context, chatID, messageID int64, raw string) {
	html := format.MarkdownToTelegramHTML(raw)
	if html != "" && len(html) <= telegramMaxLen {
		if err := b.tg.EditMessageText(ctx, chatID, messageID, html, telegram.SendOptions{
			ParseMode:      "HTML",
			DisablePreview: true,
		}); err == nil {
			return
		}
	}
	if len(raw) > telegramMaxLen {
		raw = raw[:telegramMaxLen]
	}
	_ = b.tg.EditMessageText(ctx, chatID, messageID, raw, telegram.SendOptions{})
}

func (b *Bot) replyFormatted(ctx context.Context, chatID, replyToID int64, raw string) (*mention.Message, error) {
	html := format.MarkdownToTelegramHTML(raw)
	if html != "" && len(html) <= telegramMaxLen {
		if msg, err := b.tg.SendMessage(ctx, chatID, html, telegram.SendOptions{
			ParseMode:        "HTML",
			DisablePreview:   true,
			ReplyToMessageID: replyToID,
		}); err == nil {
			return msg, nil
		}
	}
	if len(raw) > telegramMaxLen {
		raw = raw[:telegramMaxLen]
	}
	return b.tg.SendMessage(ctx, chatID, raw, telegram.SendOptions{ReplyToMessageID: replyToID})
}

func (b *Bot) scheduleDelete(chatID, messageID int64) {
	time.AfterFunc(autoDeleteDelay, func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = b.tg.DeleteMessage(ctx, chatID, messageID)
	})
}

func splitMessage(text string, maxLen int) []string {
	if len(text) <= maxLen {
		return []string{text}
	}
	var chunks []string
	remaining := text
	for len(remaining) > maxLen {
		splitIdx := strings.LastIndex(remaining[:maxLen], "\n")
		if splitIdx <= 0 {
			splitIdx = strings.LastIndex(remaining[:maxLen], " ")
		}
		if splitIdx <= 0 {
			splitIdx = maxLen
		}
		chunks = append(chunks, strings.TrimRight(remaining[:splitIdx], " \t\n\r"))
		remaining = strings.TrimLeft(remaining[splitIdx:], " \t\n\r")
	}
	if remaining != "" {
		chunks = append(chunks, remaining)
	}
	return chunks
}
