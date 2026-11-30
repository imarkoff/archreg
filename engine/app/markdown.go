package app

import (
	"html"
	"html/template"
	"regexp"
	"strings"
)

var orderedListRe = regexp.MustCompile(`^\d+\.\s+(.*)$`)

// renderMarkdown converts a small, safe subset of Markdown to HTML.
// All raw text is HTML-escaped; raw HTML tags and link URLs are never interpreted.
func renderMarkdown(src string) template.HTML {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	src = strings.ReplaceAll(src, "\r", "\n")
	lines := strings.Split(src, "\n")

	var b strings.Builder
	var para []string
	flushPara := func() {
		if len(para) == 0 {
			return
		}
		b.WriteString("<p>")
		for i, l := range para {
			if i > 0 {
				b.WriteString("<br>")
			}
			b.WriteString(renderInlineMarkdown(l))
		}
		b.WriteString("</p>")
		para = nil
	}

	i := 0
	for i < len(lines) {
		line := lines[i]
		trimmed := strings.TrimSpace(line)

		if trimmed == "" {
			flushPara()
			i++
			continue
		}

		// Fenced code block.
		if strings.HasPrefix(trimmed, "```") {
			flushPara()
			i++
			var code []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) {
				i++
			}
			b.WriteString("<pre><code>")
			b.WriteString(html.EscapeString(strings.Join(code, "\n")))
			b.WriteString("</code></pre>")
			continue
		}

		// Headings (# .. ####).
		if hText, ok := parseHeading(trimmed); ok {
			flushPara()
			b.WriteString("<h4>")
			b.WriteString(renderInlineMarkdown(hText))
			b.WriteString("</h4>")
			i++
			continue
		}

		// Blockquote (> ).
		if strings.HasPrefix(trimmed, ">") {
			flushPara()
			var qlines []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				q := strings.TrimSpace(lines[i])
				q = strings.TrimPrefix(q, ">")
				qlines = append(qlines, strings.TrimSpace(q))
				i++
			}
			b.WriteString("<blockquote>")
			for j, q := range qlines {
				if j > 0 {
					b.WriteString("<br>")
				}
				b.WriteString(renderInlineMarkdown(q))
			}
			b.WriteString("</blockquote>")
			continue
		}

		// Unordered list (- or *).
		if _, ok := parseUnorderedItem(trimmed); ok {
			flushPara()
			b.WriteString("<ul>")
			for i < len(lines) {
				if it, ok := parseUnorderedItem(strings.TrimSpace(lines[i])); ok {
					b.WriteString("<li>")
					b.WriteString(renderInlineMarkdown(it))
					b.WriteString("</li>")
					i++
				} else {
					break
				}
			}
			b.WriteString("</ul>")
			continue
		}

		// Ordered list (1. ).
		if m := orderedListRe.FindStringSubmatch(trimmed); m != nil {
			flushPara()
			b.WriteString("<ol>")
			for i < len(lines) {
				if mm := orderedListRe.FindStringSubmatch(strings.TrimSpace(lines[i])); mm != nil {
					b.WriteString("<li>")
					b.WriteString(renderInlineMarkdown(mm[1]))
					b.WriteString("</li>")
					i++
				} else {
					break
				}
			}
			b.WriteString("</ol>")
			continue
		}

		para = append(para, trimmed)
		i++
	}
	flushPara()
	return template.HTML(b.String())
}

func parseHeading(s string) (string, bool) {
	hashes := 0
	for hashes < len(s) && s[hashes] == '#' {
		hashes++
	}
	if hashes >= 1 && hashes <= 6 && len(s) > hashes && s[hashes] == ' ' {
		return strings.TrimSpace(s[hashes+1:]), true
	}
	return "", false
}

func parseUnorderedItem(s string) (string, bool) {
	if strings.HasPrefix(s, "- ") || strings.HasPrefix(s, "* ") {
		return strings.TrimSpace(s[2:]), true
	}
	return "", false
}

// renderInlineMarkdown safely formats `code`, **bold**, and *italic*.
func renderInlineMarkdown(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		switch {
		case s[i] == '`':
			if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
				b.WriteString("<code>")
				b.WriteString(html.EscapeString(s[i+1 : i+1+end]))
				b.WriteString("</code>")
				i += end + 2
				continue
			}
		case strings.HasPrefix(s[i:], "**"):
			if end := strings.Index(s[i+2:], "**"); end > 0 {
				b.WriteString("<strong>")
				b.WriteString(renderInlineMarkdown(s[i+2 : i+2+end]))
				b.WriteString("</strong>")
				i += end + 4
				continue
			}
		case s[i] == '*':
			if end := strings.IndexByte(s[i+1:], '*'); end > 0 {
				b.WriteString("<em>")
				b.WriteString(renderInlineMarkdown(s[i+1 : i+1+end]))
				b.WriteString("</em>")
				i += end + 2
				continue
			}
		}
		b.WriteString(html.EscapeString(s[i : i+1]))
		i++
	}
	return b.String()
}
