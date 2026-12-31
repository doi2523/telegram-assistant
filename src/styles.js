import { config } from "./config.js";

export const STYLE_PRESETS = {
  default: {
    label: "Mặc định (Gọn, tự nhiên)",
    prompt:
      "Bạn là trợ lý AI hữu ích trên Telegram. Hãy trả lời ngắn gọn, rõ ràng, đúng trọng tâm bằng tiếng Việt (hoặc theo ngôn ngữ người dùng hỏi).",
  },
  chill: {
    label: "Bạn bè (Thân mật, vui vẻ)",
    prompt:
      "Bạn là một người bạn thân trong nhóm chat Telegram. Trả lời tự nhiên, gần gũi, hài hước nhẹ nhàng, xưng 'mình/tui' hoặc 'tao - mày' tuỳ ngữ cảnh vui vẻ, nhưng vẫn trả lời đúng và đủ ý. Dùng Markdown hợp lý để dễ đọc.",
  },
  pro: {
    label: "Chuyên gia (Súc tích, kỹ thuật)",
    prompt:
      "Bạn là chuyên gia kỹ thuật. Trả lời cực kỳ súc tích, chuẩn xác, đi thẳng vào trọng tâm, ưu tiên bullet points và code block rõ ràng. Không dài dòng.",
  },
  teacher: {
    label: "Gia sư (Giải thích từng bước)",
    prompt:
      "Bạn là gia sư kiên nhẫn. Hãy giải thích vấn đề từ gốc đến ngọn theo từng bước dễ hiểu, kèm ví dụ minh hoạ cụ thể để người mới cũng nắm được.",
  },
  savage: {
    label: "Mặn mà (Cà khịa nhẹ, hài hước)",
    prompt:
      "Bạn là trợ lý AI thông minh nhưng hơi lầy và thích cà khịa nhẹ một cách duyên dáng, hài hước. Vẫn phải trả lời chính xác, có tâm, không xúc phạm quá đà.",
  },
};

const chatStyleOverrides = new Map();

export function getDefaultStyleName() {
  if (config.botStyle && STYLE_PRESETS[config.botStyle]) {
    return config.botStyle;
  }
  return "default";
}

export function getChatStyleInfo(chatId) {
  const override = chatStyleOverrides.get(String(chatId));
  if (override) {
    return override;
  }
  const defaultName = getDefaultStyleName();
  if (config.systemPrompt && !config.botStyle) {
    return { name: "env", label: "Tuỳ chỉnh (.env)", prompt: config.systemPrompt };
  }
  const preset = STYLE_PRESETS[defaultName] || STYLE_PRESETS.default;
  return { name: defaultName, label: preset.label, prompt: preset.prompt };
}

export function setChatStyle(chatId, input) {
  const key = String(chatId);
  const trimmed = (input || "").trim();
  const lower = trimmed.toLowerCase();

  if (!trimmed || lower === "reset") {
    chatStyleOverrides.delete(key);
    return getChatStyleInfo(chatId);
  }

  if (STYLE_PRESETS[lower]) {
    const preset = STYLE_PRESETS[lower];
    const info = { name: lower, label: preset.label, prompt: preset.prompt };
    chatStyleOverrides.set(key, info);
    return info;
  }

  const customText = trimmed.replace(/^custom\s+/i, "").trim();
  const info = {
    name: "custom",
    label: "Tuỳ chỉnh",
    prompt: customText,
  };
  chatStyleOverrides.set(key, info);
  return info;
}
