import test from "node:test";
import assert from "node:assert/strict";
import {
  isBotMentioned,
  shouldRespond,
  stripBotMention,
  buildPrompt,
} from "../src/mention.js";

const botInfo = { id: 999, username: "AskHelperBot" };

test("tag bot ở đầu câu: @bot content", () => {
  const msg = {
    text: "@AskHelperBot giải thích async/await",
    chat: { type: "supergroup" },
    entities: [{ type: "mention", offset: 0, length: 13 }],
  };
  assert.equal(isBotMentioned(msg, botInfo.username), true);
  assert.equal(shouldRespond(msg, botInfo), true);
  assert.equal(buildPrompt(msg, botInfo.username), "giải thích async/await");
});

test("tag bot ở cuối câu: content @bot giải thích", () => {
  const msg = {
    text: "đoạn code này @AskHelperBot giải thích giúp mình",
    chat: { type: "group" },
    entities: [{ type: "mention", offset: 14, length: 13 }],
  };
  assert.equal(isBotMentioned(msg, botInfo.username), true);
  assert.equal(stripBotMention(msg.text, botInfo.username), "đoạn code này giải thích giúp mình");
});

test("reply tin nhắn rồi tag bot: @bot giải thích", () => {
  const msg = {
    text: "@AskHelperBot giải thích ngắn gọn",
    chat: { type: "supergroup" },
    entities: [{ type: "mention", offset: 0, length: 13 }],
    reply_to_message: {
      from: { id: 123, first_name: "An" },
      text: "Zero-knowledge proof là gì?",
    },
  };
  const prompt = buildPrompt(msg, botInfo.username);
  assert.match(prompt, /\[Tin nhắn được reply từ An\]/);
  assert.match(prompt, /Zero-knowledge proof là gì\?/);
  assert.match(prompt, /giải thích ngắn gọn/);
});

test("reply tin nhắn chỉ tag @bot không ghi thêm chữ", () => {
  const msg = {
    text: "@AskHelperBot",
    chat: { type: "group" },
    entities: [{ type: "mention", offset: 0, length: 13 }],
    reply_to_message: {
      from: { id: 123, first_name: "Bình" },
      text: "429 Too Many Requests",
    },
  };
  const prompt = buildPrompt(msg, botInfo.username);
  assert.match(prompt, /429 Too Many Requests/);
  assert.match(prompt, /Hãy giải thích hoặc trả lời nội dung tin nhắn trên/);
});

test("reply trực tiếp tin nhắn của bot không cần tag", () => {
  const msg = {
    text: "cho mình ví dụ cụ thể hơn",
    chat: { type: "group" },
    reply_to_message: {
      from: { id: 999, is_bot: true, first_name: "AskHelperBot" },
      text: "Câu trả lời trước đó...",
    },
  };
  assert.equal(shouldRespond(msg, botInfo), true);
});

test("không tag và không reply bot trong group thì bỏ qua", () => {
  const msg = {
    text: "hôm nay ăn gì mọi người",
    chat: { type: "supergroup" },
  };
  assert.equal(shouldRespond(msg, botInfo), false);
});
