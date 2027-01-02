package format

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	reCodeBlock     = regexp.MustCompile("(?s)```([a-zA-Z0-9_+-]*)\\n?(.*?)```")
	reInlineCode    = regexp.MustCompile("`([^`\n]+)`")
	reLink          = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^\s)]+|tg://[^\s)]+)\)`)
	reBlockquote    = regexp.MustCompile(`(?m)(?:^&gt;[ \t]?.*(?:\n|$))+`)
	reBlockquotePre = regexp.MustCompile(`(?m)^&gt;[ \t]?`)
	reHeading       = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(.+)$`)
	reBullet        = regexp.MustCompile(`(?m)^[ \t]*[-*][ \t]+`)
	reBoldStar      = regexp.MustCompile(`\*\*(.+?)\*\*`)
	reStrike        = regexp.MustCompile(`~~(.+?)~~`)
	rePlaceholder   = regexp.MustCompile("\x00PH(\\d+)\x00")
)

func escapeHTML(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}

func escapeAttr(url string) string {
	return strings.ReplaceAll(escapeHTML(url), `"`, "&quot;")
}

// MarkdownToTelegramHTML converts common Markdown into safe Telegram HTML.
func MarkdownToTelegramHTML(markdown string) string {
	if markdown == "" {
		return ""
	}

	var placeholders []string
	hold := func(html string) string {
		token := fmt.Sprintf("\x00PH%d\x00", len(placeholders))
		placeholders = append(placeholders, html)
		return token
	}

	text := reCodeBlock.ReplaceAllStringFunc(markdown, func(m string) string {
		parts := reCodeBlock.FindStringSubmatch(m)
		lang, code := parts[1], strings.TrimSuffix(parts[2], "\n")
		cls := ""
		if lang != "" {
			cls = fmt.Sprintf(` class="language-%s"`, escapeAttr(lang))
		}
		return hold(fmt.Sprintf("<pre><code%s>%s</code></pre>", cls, escapeHTML(code)))
	})

	text = reInlineCode.ReplaceAllStringFunc(text, func(m string) string {
		parts := reInlineCode.FindStringSubmatch(m)
		return hold(fmt.Sprintf("<code>%s</code>", escapeHTML(parts[1])))
	})

	text = escapeHTML(text)

	text = reLink.ReplaceAllStringFunc(text, func(m string) string {
		parts := reLink.FindStringSubmatch(m)
		return hold(fmt.Sprintf(`<a href="%s">%s</a>`, strings.ReplaceAll(parts[2], `"`, "&quot;"), parts[1]))
	})

	text = reBlockquote.ReplaceAllStringFunc(text, func(block string) string {
		inner := strings.TrimRight(reBlockquotePre.ReplaceAllString(block, ""), "\n ")
		return "<blockquote>" + inner + "</blockquote>\n"
	})

	text = reHeading.ReplaceAllString(text, "<b>$1</b>")
	text = reBullet.ReplaceAllString(text, "• ")
	text = reBoldStar.ReplaceAllString(text, "<b>$1</b>")
	text = replaceDelimited(text, "__", "<b>", "</b>", true)
	text = reStrike.ReplaceAllString(text, "<s>$1</s>")
	text = replaceSingleStarItalic(text)
	text = replaceDelimited(text, "_", "<i>", "</i>", true)

	for pass := 0; pass < 2; pass++ {
		text = rePlaceholder.ReplaceAllStringFunc(text, func(m string) string {
			parts := rePlaceholder.FindStringSubmatch(m)
			idx, err := strconv.Atoi(parts[1])
			if err != nil || idx < 0 || idx >= len(placeholders) {
				return ""
			}
			return placeholders[idx]
		})
	}

	return strings.TrimSpace(text)
}

func isWordByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// replaceDelimited replaces __text__ or _text_ without breaking snake_case identifiers.
func replaceDelimited(s, delim, openTag, closeTag string, wordBoundary bool) string {
	var out strings.Builder
	i := 0
	for i < len(s) {
		idx := strings.Index(s[i:], delim)
		if idx < 0 {
			out.WriteString(s[i:])
			break
		}
		start := i + idx
		if wordBoundary && start > 0 && isWordByte(s[start-1]) {
			out.WriteString(s[i : start+len(delim)])
			i = start + len(delim)
			continue
		}
		afterOpen := start + len(delim)
		// Find closing delimiter on the same line
		lineEnd := strings.IndexByte(s[afterOpen:], '\n')
		searchSlice := s[afterOpen:]
		if lineEnd >= 0 {
			searchSlice = s[afterOpen : afterOpen+lineEnd]
		}
		closeIdx := strings.Index(searchSlice, delim)
		if closeIdx <= 0 {
			out.WriteString(s[i : start+len(delim)])
			i = start + len(delim)
			continue
		}
		end := afterOpen + closeIdx
		afterClose := end + len(delim)
		if wordBoundary && afterClose < len(s) && isWordByte(s[afterClose]) {
			out.WriteString(s[i : start+len(delim)])
			i = start + len(delim)
			continue
		}
		out.WriteString(s[i:start])
		out.WriteString(openTag)
		out.WriteString(s[afterOpen:end])
		out.WriteString(closeTag)
		i = afterClose
	}
	return out.String()
}

func replaceSingleStarItalic(s string) string {
	var out strings.Builder
	i := 0
	for i < len(s) {
		idx := strings.IndexByte(s[i:], '*')
		if idx < 0 {
			out.WriteString(s[i:])
			break
		}
		start := i + idx
		if (start > 0 && (isWordByte(s[start-1]) || s[start-1] == '*')) || (start+1 < len(s) && s[start+1] == '*') {
			out.WriteString(s[i : start+1])
			i = start + 1
			continue
		}
		afterOpen := start + 1
		lineEnd := strings.IndexByte(s[afterOpen:], '\n')
		searchSlice := s[afterOpen:]
		if lineEnd >= 0 {
			searchSlice = s[afterOpen : afterOpen+lineEnd]
		}
		closeIdx := strings.IndexByte(searchSlice, '*')
		if closeIdx <= 0 {
			out.WriteString(s[i:afterOpen])
			i = afterOpen
			continue
		}
		end := afterOpen + closeIdx
		if end+1 < len(s) && s[end+1] == '*' {
			out.WriteString(s[i:afterOpen])
			i = afterOpen
			continue
		}
		out.WriteString(s[i:start])
		out.WriteString("<i>")
		out.WriteString(s[afterOpen:end])
		out.WriteString("</i>")
		i = end + 1
	}
	return out.String()
}
