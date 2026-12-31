/**
 * Kiểm tra xem tin nhắn có tag @botUsername hay không (qua Telegram entities hoặc fallback text).
 */
export function isBotMentioned(msg, botUsername) {
  if (!msg || !botUsername) return false;
  const target = `@${botUsername.toLowerCase()}`;
  const text = msg.text || msg.caption || "";
  const entities = msg.entities || msg.caption_entities || [];

  for (const entity of entities) {
    if (entity.type === "mention") {
      const mentionText = text.slice(entity.offset, entity.offset + entity.length).toLowerCase();
      if (mentionText === target) {
        return true;
      }
    }
  }

  // Fallback nếu client không gửi kèm entities
  const escaped = botUsername.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const regex = new RegExp(`(^|\\s)@${escaped}(?=$|\\s|[.,!?:;])`, "i");
  return regex.test(text);
}

/**
 * Kiểm tra xem tin nhắn có đang reply chính tin nhắn của bot không.
 */
export function isReplyToBot(msg, botId) {
  return Boolean(msg?.reply_to_message?.from?.id && botId && msg.reply_to_message.from.id === botId);
}

/**
 * Xác định tin nhắn có nên kích hoạt bot trả lời không.
 */
export function shouldRespond(msg, botInfo) {
  if (!msg || !botInfo) return false;
  if (msg.chat?.type === "private") return true;
  if (isBotMentioned(msg, botInfo.username)) return true;
  if (isReplyToBot(msg, botInfo.id)) return true;
  return false;
}

/**
 * Xoá tất cả @botUsername (đầu, giữa, hoặc cuối câu) và chuẩn hoá khoảng trắng.
 */
export function stripBotMention(text, botUsername) {
  if (!text) return "";
  if (!botUsername) return text.trim();

  const escaped = botUsername.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  const regex = new RegExp(`@${escaped}(?=$|\\s|[.,!?:;])`, "gi");
  return text
    .replace(regex, " ")
    .replace(/\s+/g, " ")
    .trim();
}

/**
 * Lấy nội dung text hoặc caption từ tin nhắn được reply (nếu có).
 */
export function getRepliedText(msg) {
  const reply = msg?.reply_to_message;
  if (!reply) return "";
  return (reply.text || reply.caption || "").trim();
}

/**
 * Tạo prompt hoàn chỉnh gửi tới AI từ tin nhắn hiện tại và tin nhắn được reply (nếu có).
 * Trả về null nếu cả hai đều không có nội dung text và không có ảnh.
 */
export function buildPrompt(msg, botUsername, hasImage = false) {
  const rawText = msg?.text || msg?.caption || "";
  const userText = stripBotMention(rawText, botUsername);
  const repliedText = getRepliedText(msg);

  if (!userText && !repliedText && !hasImage) {
    return null;
  }

  if (repliedText) {
    const senderName =
      msg.reply_to_message?.from?.first_name ||
      msg.reply_to_message?.from?.username ||
      "Người dùng";
    const question = userText || "Hãy giải thích hoặc trả lời nội dung tin nhắn trên.";
    return `[Tin nhắn được reply từ ${senderName}]\n${repliedText}\n\n[Yêu cầu]\n${question}`;
  }

  if (!userText && hasImage) {
    return "Hãy mô tả hoặc giải thích hình ảnh này.";
  }

  return userText;
}
