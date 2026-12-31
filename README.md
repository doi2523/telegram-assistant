# ask-bot

Bot Telegram hỏi đáp AI bằng cách tag `@bot` ở bất kỳ vị trí nào trong câu hoặc reply tin nhắn rồi tag `@bot`.

## Tính năng
- Tag bot linh hoạt: `@bot câu hỏi`, `nội dung @bot giải thích`, hoặc `câu hỏi @bot`.
- Reply tin nhắn (text hoặc ảnh) rồi tag `@bot` (hoặc chỉ tag `@bot` không cần gõ thêm) để bot đọc nội dung tin nhắn được reply và trả lời.
- Reply trực tiếp tin nhắn của bot để hỏi tiếp mà không cần tag lại.
- Hỗ trợ cả **Google Gemini** (`@google/genai`) và **OpenAI / OpenAI-compatible** (cấu hình qua `.env`).

## Cài đặt & chạy
```bash
npm install
cp .env.example .env
# Điền TELEGRAM_BOT_TOKEN và GEMINI_API_KEY (hoặc OPENAI_API_KEY) vào .env
npm start
```

> Lưu ý: Nếu dùng bot trong Group Telegram, hãy tắt **Group Privacy** trong `@BotFather` (`/mybots` → Bot Settings → Group Privacy → Turn off) hoặc cấp quyền Admin cho bot để bot đọc được tin nhắn tag.
