import test from "node:test";
import assert from "node:assert/strict";
import { markdownToTelegramHtml } from "../src/format.js";

test("in đậm, in nghiêng, gạch ngang", () => {
  const out = markdownToTelegramHtml("**đậm** *nghiêng* __đậm2__ _nghiêng2_ ~~gạch~~");
  assert.equal(out, "<b>đậm</b> <i>nghiêng</i> <b>đậm2</b> <i>nghiêng2</i> <s>gạch</s>");
});

test("không làm hỏng snake_case trong tên biến", () => {
  const out = markdownToTelegramHtml("biến my_var_name và _nghiêng_");
  assert.equal(out, "biến my_var_name và <i>nghiêng</i>");
});

test("chuyển link markdown và escape ký tự HTML", () => {
  const out = markdownToTelegramHtml("Xem [Google](https://google.com?a=1&b=2) & <test>");
  assert.equal(out, 'Xem <a href="https://google.com?a=1&amp;b=2">Google</a> &amp; &lt;test&gt;');
});

test("giữ nguyên nội dung trong inline code và code block", () => {
  const out = markdownToTelegramHtml("Dùng `*a*` và:\n```js\nconst x = 1 < 2;\n```");
  assert.equal(
    out,
    'Dùng <code>*a*</code> và:\n<pre><code class="language-js">const x = 1 &lt; 2;</code></pre>'
  );
});

test("heading, list và blockquote", () => {
  const out = markdownToTelegramHtml("# Tiêu đề\n- Mục 1\n> Ghi chú");
  assert.equal(out, "<b>Tiêu đề</b>\n• Mục 1\n<blockquote>Ghi chú</blockquote>");
});
