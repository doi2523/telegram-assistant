import { GoogleGenAI } from "@google/genai";
import OpenAI from "openai";
import { config } from "./config.js";

let geminiClient = null;
let openaiClient = null;

function getGeminiClient() {
  if (!geminiClient) {
    geminiClient = new GoogleGenAI({ apiKey: config.geminiApiKey });
  }
  return geminiClient;
}

function getOpenAIClient() {
  if (!openaiClient) {
    openaiClient = new OpenAI({
      apiKey: config.openaiApiKey,
      baseURL: config.openaiBaseUrl,
    });
  }
  return openaiClient;
}

async function askGemini({ prompt, imageBase64, imageMimeType, onChunk, systemPrompt }) {
  const client = getGeminiClient();
  const input = imageBase64
    ? [
        { type: "text", text: prompt },
        {
          type: "image",
          data: imageBase64,
          mime_type: imageMimeType || "image/jpeg",
        },
      ]
    : prompt;

  const params = {
    model: config.geminiModel,
    input,
    system_instruction: systemPrompt || config.systemPrompt,
    store: false,
    generation_config: {
      thinking_level: config.geminiThinkingLevel,
    },
  };

  if (onChunk) {
    const stream = await client.interactions.create({ ...params, stream: true });
    let fullText = "";
    for await (const event of stream) {
      if (event.event_type === "step.delta" && event.delta?.type === "text" && event.delta.text) {
        fullText += event.delta.text;
        await onChunk(fullText);
      }
    }
    return fullText.trim() || "Mình chưa tạo được câu trả lời.";
  }

  const interaction = await client.interactions.create(params);
  return (interaction.output_text || "").trim() || "Mình chưa tạo được câu trả lời.";
}

async function askOpenAI({ prompt, imageBase64, imageMimeType, onChunk, systemPrompt }) {
  const client = getOpenAIClient();
  const userContent = imageBase64
    ? [
        { type: "text", text: prompt },
        {
          type: "image_url",
          image_url: {
            url: `data:${imageMimeType || "image/jpeg"};base64,${imageBase64}`,
          },
        },
      ]
    : prompt;

  const params = {
    model: config.openaiModel,
    messages: [
      { role: "system", content: systemPrompt || config.systemPrompt },
      { role: "user", content: userContent },
    ],
  };

  if (onChunk) {
    const stream = await client.chat.completions.create({ ...params, stream: true });
    let fullText = "";
    for await (const chunk of stream) {
      const delta = chunk.choices?.[0]?.delta?.content;
      if (delta) {
        fullText += delta;
        await onChunk(fullText);
      }
    }
    return fullText.trim() || "Mình chưa tạo được câu trả lời.";
  }

  const response = await client.chat.completions.create(params);
  return (response.choices?.[0]?.message?.content || "").trim() || "Mình chưa tạo được câu trả lời.";
}

/**
 * Gọi AI provider đã cấu hình trong .env ("gemini" hoặc "openai"), hỗ trợ streaming qua onChunk.
 */
export async function askAI({
  prompt,
  imageBase64 = null,
  imageMimeType = "image/jpeg",
  onChunk = null,
  systemPrompt = null,
}) {
  if (config.aiProvider === "openai") {
    return askOpenAI({ prompt, imageBase64, imageMimeType, onChunk, systemPrompt });
  }
  return askGemini({ prompt, imageBase64, imageMimeType, onChunk, systemPrompt });
}
