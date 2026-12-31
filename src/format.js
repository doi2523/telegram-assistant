function escapeHtml(text) {
  return text
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;");
}

function escapeAttr(url) {
  return escapeHtml(url).replace(/"/g, "&quot;");
}

/**
 * Chuyển Markdown phổ biến (từ AI) sang Telegram HTML an toàn.
 * Hỗ trợ: code block, inline code, link, heading, blockquote, bold, italic, strikethrough, bullet list.
 */
export function markdownToTelegramHtml(markdown) {
  if (!markdown) return "";

  const placeholders = [];
  const hold = (html) => {
    const token = `\x00PH${placeholders.length}\x00`;
    placeholders.push(html);
    return token;
  };

  // 1. Giữ nguyên fenced code blocks (```lang\n...\n```)
  let text = markdown.replace(/```([a-zA-Z0-9_+-]*)\n?([\s\S]*?)```/g, (_, lang, code) => {
    const escaped = escapeHtml(code.replace(/\n$/, ""));
    const cls = lang ? ` class="language-${escapeAttr(lang)}"` : "";
    return hold(`<pre><code${cls}>${escaped}</code></pre>`);
  });

  // 2. Giữ nguyên inline code (`...`)
  text = text.replace(/`([^`\n]+)`/g, (_, code) => {
    return hold(`<code>${escapeHtml(code)}</code>`);
  });

  // 3. Escape HTML cho phần văn bản còn lại
  text = escapeHtml(text);

  // 4. Links [label](url) - url đã được escapeHtml ở bước 3, chỉ cần escape thêm dấu "
  text = text.replace(/\[([^\]]+)\]\((https?:\/\/[^\s)]+|tg:\/\/[^\s)]+)\)/g, (_, label, url) => {
    return hold(`<a href="${url.replace(/"/g, "&quot;")}">${label}</a>`);
  });

  // 5. Blockquotes (> ...)
  text = text.replace(/(?:^&gt;[ \t]?.*(?:\n|$))+/gm, (block) => {
    const inner = block
      .replace(/^&gt;[ \t]?/gm, "")
      .trimEnd();
    return `<blockquote>${inner}</blockquote>\n`;
  });

  // 6. Headings (# Title -> <b>Title</b>)
  text = text.replace(/^#{1,6}[ \t]+(.+)$/gm, "<b>$1</b>");

  // 7. Bullet lists (- item / * item -> • item)
  text = text.replace(/^[ \t]*[-*][ \t]+/gm, "• ");

  // 8. Bold (**text** hoặc __text__)
  text = text.replace(/\*\*(.+?)\*\*/g, "<b>$1</b>");
  text = text.replace(/(^|[^\w])__([^_\n]+?)__(?=[^\w]|$)/g, "$1<b>$2</b>");

  // 9. Strikethrough (~~text~~)
  text = text.replace(/~~(.+?)~~/g, "<s>$1</s>");

  // 10. Italic (*text* hoặc _text_ - không cắt nhầm snake_case)
  text = text.replace(/(^|[^*\w])\*([^*\n]+?)\*(?!\*)/g, "$1<i>$2</i>");
  text = text.replace(/(^|[^\w])_([^_\n]+?)_(?=[^\w]|$)/g, "$1<i>$2</i>");

  // 11. Khôi phục placeholders (link, inline code, code block)
  // Chạy 2 vòng phòng trường hợp link chứa inline code bên trong
  for (let pass = 0; pass < 2; pass++) {
    text = text.replace(/\x00PH(\d+)\x00/g, (_, idx) => placeholders[Number(idx)] ?? "");
  }

  return text.trim();
}
