import { Bot } from "grammy";
import { config, validateConfig } from "./config.js";
import { askAI } from "./ai.js";
import { markdownToTelegramHtml } from "./format.js";
import { buildPrompt, shouldRespond, stripBotMention } from "./mention.js";
import { getChatStyleInfo, setChatStyle, STYLE_PRESETS } from "./styles.js";

validateConfig();

const bot = new Bot(config.telegramBotToken);
const TELEGRAM_MAX_LENGTH = 4096;
const TELEGRAM_SPLIT_LENGTH = 3500;
const AUTO_DELETE_MS = 60 * 1000;

function scheduleDelete(api, chatId, messageId, delayMs = AUTO_DELETE_MS) {
  const timer = setTimeout(() => {
    api.deleteMessage(chatId, messageId).catch(() => {});
  }, delayMs);
  if (typeof timer.unref === "function") {
    timer.unref();
  }
}

function isChatAllowed(chatId) {
  if (!config.allowedChatIds) return true;
  return config.allowedChatIds.has(String(chatId));
}

/**
 * Chia nhỏ câu trả lời nếu vượt quá giới hạn 4096 ký tự của Telegram.
 */
function splitMessage(text, maxLength = TELEGRAM_MAX_LENGTH) {
  if (text.length <= maxLength) return [text];
  const chunks = [];
  let remaining = text;

  while (remaining.length > maxLength) {
    let splitIdx = remaining.lastIndexOf("\n", maxLength);
    if (splitIdx <= 0) {
      splitIdx = remaining.lastIndexOf(" ", maxLength);
    }
    if (splitIdx <= 0) {
      splitIdx = maxLength;
    }
    chunks.push(remaining.slice(0, splitIdx).trimEnd());
    remaining = remaining.slice(splitIdx).trimStart();
  }

  if (remaining) {
    chunks.push(remaining);
  }
  return chunks;
}

async function editWithFormatting(api, chatId, messageId, rawText) {
  const html = markdownToTelegramHtml(rawText);
  if (html && html.length <= TELEGRAM_MAX_LENGTH) {
    try {
      await api.editMessageText(chatId, messageId, html, {
        parse_mode: "HTML",
        link_preview_options: { is_disabled: true },
      });
      return;
    } catch {
      // Fallback sang plain text nếu Telegram từ chối parse HTML
    }
  }
  await api.editMessageText(chatId, messageId, rawText.slice(0, TELEGRAM_MAX_LENGTH));
}

async function replyWithFormatting(ctx, rawText, extra = {}) {
  const html = markdownToTelegramHtml(rawText);
  if (html && html.length <= TELEGRAM_MAX_LENGTH) {
    try {
      return await ctx.reply(html, {
        ...extra,
        parse_mode: "HTML",
        link_preview_options: { is_disabled: true },
      });
    } catch {
      // Fallback sang plain text nếu Telegram từ chối parse HTML
    }
  }
  return ctx.reply(rawText.slice(0, TELEGRAM_MAX_LENGTH), extra);
}

async function downloadPhotoAsBase64(ctx, photos) {
  if (!photos || photos.length === 0) return null;
  const largest = photos[photos.length - 1];
  const file = await ctx.api.getFile(largest.file_id);
  if (!file.file_path) return null;

  const url = `https://api.telegram.org/file/bot${config.telegramBotToken}/${file.file_path}`;
  const res = await fetch(url);
  if (!res.ok) return null;

  const buffer = Buffer.from(await res.arrayBuffer());
  return {
    base64: buffer.toString("base64"),
    mimeType: file.file_path.endsWith(".png") ? "image/png" : "image/jpeg",
  };
}

async function handleQuestion(ctx, customPrompt = null) {
  const msg = ctx.message;
  if (!msg || !isChatAllowed(msg.chat.id)) return;

  const photos = msg.photo || msg.reply_to_message?.photo || null;
  const hasImage = Boolean(photos && photos.length > 0);
  const prompt = customPrompt ?? buildPrompt(msg, ctx.me.username, hasImage);

  if (!prompt) {
    const hintMsg = await ctx.reply(
      `Bạn hãy nhập nội dung sau khi tag @${ctx.me.username} hoặc reply một tin nhắn rồi tag mình nhé.`,
      { reply_parameters: { message_id: msg.message_id } }
    );
    scheduleDelete(ctx.api, msg.chat.id, hintMsg.message_id);
    return;
  }

  const [thinkingMsg, imageData] = await Promise.all([
    ctx.reply("Đang nấu câu trả lời, chờ tí nhé...", {
      reply_parameters: { message_id: msg.message_id },
    }),
    ctx.replyWithChatAction("typing").catch(() => {}),
    hasImage
      ? downloadPhotoAsBase64(ctx, photos).catch((err) => {
          console.warn("Không tải được ảnh:", err.message);
          return null;
        })
      : Promise.resolve(null),
  ]).then(([replyMsg, , downloadedImage]) => [replyMsg, downloadedImage]);

  const typingTimer = setInterval(() => {
    ctx.replyWithChatAction("typing").catch(() => {});
  }, 4000);

  let lastEditAt = 0;
  let lastEditedText = "";
  const EDIT_INTERVAL_MS = 800;

  try {
    const style = getChatStyleInfo(msg.chat.id);
    const answer = await askAI({
      prompt,
      imageBase64: imageData?.base64 || null,
      imageMimeType: imageData?.mimeType || "image/jpeg",
      systemPrompt: style.prompt,
      onChunk: async (partialText) => {
        const now = Date.now();
        if (now - lastEditAt < EDIT_INTERVAL_MS) return;
        const preview = partialText.slice(0, TELEGRAM_MAX_LENGTH - 2).trim();
        if (!preview || preview === lastEditedText) return;
        lastEditAt = now;
        lastEditedText = preview;
        await ctx.api
          .editMessageText(msg.chat.id, thinkingMsg.message_id, `${preview} ▍`)
          .catch(() => {});
      },
    });

    const chunks = splitMessage(answer, TELEGRAM_SPLIT_LENGTH);
    await editWithFormatting(ctx.api, msg.chat.id, thinkingMsg.message_id, chunks[0]);
    for (let i = 1; i < chunks.length; i++) {
      await replyWithFormatting(ctx, chunks[i]);
    }
  } catch (err) {
    console.error("Error handling question:", err);
    await ctx.api
      .editMessageText(
        msg.chat.id,
        thinkingMsg.message_id,
        `Có lỗi xảy ra khi xử lý: ${err?.message || "Unknown error"}`
      )
      .catch(() => {});
  } finally {
    clearInterval(typingTimer);
  }
}

bot.command("start", async (ctx) => {
  if (!isChatAllowed(ctx.chat.id)) return;
  const username = ctx.me.username;
  const sent = await ctx.reply(
    `Xin chào! Mình là @${username} (AI: ${config.aiProvider}).\n\n` +
      `Cách dùng trong nhóm:\n` +
      `• @${username} nội dung cần hỏi\n` +
      `• nội dung cần hỏi @${username} giải thích\n` +
      `• Reply một tin nhắn bất kỳ rồi tag @${username} giải thích / tóm tắt / dịch...\n` +
      `• Reply trực tiếp tin nhắn của mình để hỏi tiếp\n` +
      `• /ask nội dung cần hỏi`
  );
  scheduleDelete(ctx.api, ctx.chat.id, sent.message_id);
});

bot.command("help", async (ctx) => {
  if (!isChatAllowed(ctx.chat.id)) return;
  const username = ctx.me.username;
  const sent = await replyWithFormatting(
    ctx,
    `**Hướng dẫn nhanh:**\n` +
      `1. Tag @${username} ở đầu, giữa, hoặc cuối câu đều được.\n` +
      `2. Reply tin nhắn (chữ hoặc ảnh) rồi tag @${username} kèm yêu cầu.\n` +
      `3. Chat riêng (DM) với bot thì không cần tag.\n` +
      `4. Đổi phong cách chat: \`/style\` hoặc \`/style chill\``
  );
  scheduleDelete(ctx.api, ctx.chat.id, sent.message_id);
});

bot.command("style", async (ctx) => {
  if (!isChatAllowed(ctx.chat.id)) return;
  const arg = (ctx.match || "").trim();

  if (!arg) {
    const current = getChatStyleInfo(ctx.chat.id);
    const list = Object.entries(STYLE_PRESETS)
      .map(([k, v]) => `• \`${k}\`: ${v.label}`)
      .join("\n");
    const sent = await replyWithFormatting(
      ctx,
      `**Phong cách hiện tại:** \`${current.name}\` (${current.label})\n\n` +
        `**Các phong cách có sẵn:**\n${list}\n\n` +
        `**Cách đổi:**\n` +
        `• \`/style chill\` (chọn preset)\n` +
        `• \`/style custom trả lời kiểu kiếm hiệp\` (tuỳ chỉnh tự do)\n` +
        `• \`/style reset\` (về mặc định)`
    );
    scheduleDelete(ctx.api, ctx.chat.id, sent.message_id);
    await ctx.deleteMessage().catch(() => {});
    return;
  }

  const updated = setChatStyle(ctx.chat.id, arg);
  const sent = await replyWithFormatting(
    ctx,
    `Đã đổi phong cách sang **${updated.name}** (${updated.label}).`
  );
  scheduleDelete(ctx.api, ctx.chat.id, sent.message_id);
  await ctx.deleteMessage().catch(() => {});
});

bot.command("id", async (ctx) => {
  const chatId = ctx.chat?.id;
  const userId = ctx.from?.id;
  const chatType = ctx.chat?.type || "unknown";
  const sent = await replyWithFormatting(
    ctx,
    `**Chat ID:** \`${chatId}\`\n**Loại chat:** \`${chatType}\`\n**User ID:** \`${userId}\``
  );
  scheduleDelete(ctx.api, ctx.chat.id, sent.message_id);
  await ctx.deleteMessage().catch(() => {});
});

bot.command("ask", async (ctx) => {
  const raw = ctx.match || "";
  const cleaned = stripBotMention(raw, ctx.me.username);
  if (!cleaned && !ctx.message?.reply_to_message) {
    const sent = await ctx.reply("Ví dụ: `/ask giải thích HTTP 403 là gì`", {
      reply_parameters: { message_id: ctx.message.message_id },
    });
    scheduleDelete(ctx.api, ctx.chat.id, sent.message_id);
    return;
  }
  const prompt = cleaned
    ? buildPrompt({ ...ctx.message, text: cleaned }, ctx.me.username, false)
    : buildPrompt(ctx.message, ctx.me.username, Boolean(ctx.message?.reply_to_message?.photo));

  await handleQuestion(ctx, prompt);
});

bot.on(["message:text", "message:photo"], async (ctx) => {
  const msg = ctx.message;
  if (!msg || msg.from?.is_bot) return;
  if ((msg.text || "").startsWith("/")) return;
  if (!shouldRespond(msg, ctx.me)) return;

  await handleQuestion(ctx);
});

bot.catch((err) => {
  console.error("Bot error:", err.error || err);
});

console.log(`Đang khởi động ask-bot (provider=${config.aiProvider})...`);
bot.start({
  onStart: (botInfo) => {
    console.log(`Bot @${botInfo.username} đã sẵn sàng!`);
  },
});
