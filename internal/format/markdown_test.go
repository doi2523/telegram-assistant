package format

import "testing"

func TestMarkdownToTelegramHTML(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "bold italic strikethrough",
			in:   "**đậm** *nghiêng* __đậm2__ _nghiêng2_ ~~gạch~~",
			want: "<b>đậm</b> <i>nghiêng</i> <b>đậm2</b> <i>nghiêng2</i> <s>gạch</s>",
		},
		{
			name: "preserve snake_case",
			in:   "biến my_var_name và _nghiêng_",
			want: "biến my_var_name và <i>nghiêng</i>",
		},
		{
			name: "links and html escaping",
			in:   "Xem [Google](https://google.com?a=1&b=2) & <test>",
			want: `Xem <a href="https://google.com?a=1&amp;b=2">Google</a> &amp; &lt;test&gt;`,
		},
		{
			name: "inline code and code block",
			in:   "Dùng `*a*` và:\n```js\nconst x = 1 < 2;\n```",
			want: "Dùng <code>*a*</code> và:\n<pre><code class=\"language-js\">const x = 1 &lt; 2;</code></pre>",
		},
		{
			name: "heading list blockquote",
			in:   "# Tiêu đề\n- Mục 1\n> Ghi chú",
			want: "<b>Tiêu đề</b>\n• Mục 1\n<blockquote>Ghi chú</blockquote>",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MarkdownToTelegramHTML(tc.in); got != tc.want {
				t.Fatalf("got:\n%s\nwant:\n%s", got, tc.want)
			}
		})
	}
}
