# Telegram Assistant (Go)

Bot Telegram AI viết bằng Go, hỗ trợ Gemini & OpenAI, giữ nguyên toàn bộ tính năng cũ và bổ sung nhận/gửi ảnh, video, âm thanh, tài liệu.

## Tính năng

- **Nhắc tên & Reply**: Tag `@bot`, reply tin nhắn của bot hoặc reply tin nhắn bất kỳ (chữ, ảnh, video, âm thanh, voice, tài liệu) rồi tag `@bot`.
- **Streaming & Định dạng**: Cập nhật câu trả lời theo thời gian thực, tự động chuyển Markdown sang Telegram HTML và tách tin nhắn dài.
- **Phong cách (`/style`)**: `default`, `chill`, `pro`, `teacher`, `savage`, `custom <prompt>`, `reset`.
- **Tạo & gửi media**:
  - `/img <mô tả>` (hoặc `/image`): Tạo và gửi ảnh bằng AI.
  - `/tts <nội dung>` (hoặc `/voice`): Chuyển văn bản thành giọng nói và gửi file âm thanh.
  - `/video <mô tả>`: Tạo và gửi video ngắn (Gemini Veo).
  - `/file <tên_file> <yêu cầu>`: Tạo nội dung và gửi thành file tải về.
  - `/send <photo|video|audio|voice|doc> <url> [caption]`: Gửi media trực tiếp từ URL.
- **Tiện ích**: `/ask`, `/id`, `/help`, `/start`, `ALLOWED_CHAT_IDS`.

## Chạy cục bộ & Kiểm tra

```sh
go test -race -v ./...
go run ./cmd/bot
```
