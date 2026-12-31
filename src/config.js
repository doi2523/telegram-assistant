import "dotenv/config";

function parseAllowedChatIds(raw) {
  if (!raw || !raw.trim()) return null;
  return new Set(
    raw
      .split(",")
      .map((id) => id.trim())
      .filter(Boolean)
  );
}

export const config = {
  telegramBotToken: process.env.TELEGRAM_BOT_TOKEN || "",
  aiProvider: (process.env.AI_PROVIDER || "gemini").toLowerCase().trim(),

  geminiApiKey: process.env.GEMINI_API_KEY || "",
  geminiModel: process.env.GEMINI_MODEL || "gemini-3.5-flash-lite",
  geminiThinkingLevel: process.env.GEMINI_THINKING_LEVEL || "minimal",

  openaiApiKey: process.env.OPENAI_API_KEY || "",
  openaiBaseUrl: process.env.OPENAI_BASE_URL || "https://api.openai.com/v1",
  openaiModel: process.env.OPENAI_MODEL || "gpt-4o-mini",

  botStyle: (process.env.BOT_STYLE || "").toLowerCase().trim(),
  systemPrompt:
    process.env.SYSTEM_PROMPT ||
    "Bạn là trợ lý AI hữu ích trên Telegram. Hãy trả lời ngắn gọn, rõ ràng, đúng trọng tâm bằng tiếng Việt (hoặc theo ngôn ngữ người dùng hỏi).",

  allowedChatIds: parseAllowedChatIds(process.env.ALLOWED_CHAT_IDS),
};

export function validateConfig() {
  if (!config.telegramBotToken) {
    throw new Error("Thiếu TELEGRAM_BOT_TOKEN trong file .env");
  }
  if (config.aiProvider === "gemini" && !config.geminiApiKey) {
    throw new Error("AI_PROVIDER=gemini nhưng thiếu GEMINI_API_KEY trong file .env");
  }
  if (config.aiProvider === "openai" && !config.openaiApiKey) {
    throw new Error("AI_PROVIDER=openai nhưng thiếu OPENAI_API_KEY trong file .env");
  }
  if (config.aiProvider !== "gemini" && config.aiProvider !== "openai") {
    throw new Error(`AI_PROVIDER không hợp lệ: "${config.aiProvider}". Chỉ hỗ trợ "gemini" hoặc "openai".`);
  }
}
