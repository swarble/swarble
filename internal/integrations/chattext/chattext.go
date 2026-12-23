// Package chattext writes what is said in the office, Markdown as agents and
// people write it, in the forms of the chat apps an office chat can be in:
// Slack's mrkdwn and Telegram's HTML, and plain text for where neither
// takes. Code stays as it is; links keep their text and address; headings
// become bold lines and list items bullets. Tables and the rest read as
// they are written.
package chattext

import (
	"html"
	"regexp"
	"strings"
	"unicode/utf8"
)

// A piece of a message: code, which is kept as it is, or text around it.
type piece struct {
	text  string
	code  bool
	block bool   // a fenced block, not inline code
	lang  string // a block's language, if it says one
}

var (
	fence = regexp.MustCompile("(?s)```([A-Za-z0-9_+-]*)\\n?(.*?)```")
	tick  = regexp.MustCompile("`([^`\\n]+)`")
)

// split cuts md into its code, fenced and inline, and the text around it.
func split(md string) []piece {
	var out []piece
	text := func(s string) {
		at := 0
		for _, m := range tick.FindAllStringSubmatchIndex(s, -1) {
			out = append(out, piece{text: s[at:m[0]]}, piece{text: s[m[2]:m[3]], code: true})
			at = m[1]
		}
		out = append(out, piece{text: s[at:]})
	}
	at := 0
	for _, m := range fence.FindAllStringSubmatchIndex(md, -1) {
		text(md[at:m[0]])
		out = append(out, piece{text: strings.TrimRight(md[m[4]:m[5]], "\n"), code: true, block: true, lang: md[m[2]:m[3]]})
		at = m[1]
	}
	text(md[at:])
	return out
}

var (
	heading = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(.+?)[ \t#]*$`)
	bullet  = regexp.MustCompile(`(?m)^([ \t]*)[-*+][ \t]+`)
	rule    = regexp.MustCompile(`(?m)^[ \t]*(-{3,}|\*{3,}|_{3,})[ \t]*$`)
	image   = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	link    = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	bold    = regexp.MustCompile(`\*\*([^*\n]+?)\*\*|__([^_\n]+?)__`)
	italic  = regexp.MustCompile(`(^|[^\w*])\*([^*\s][^*\n]*?)\*($|[^\w*])|(^|[^\w])_([^_\s][^_\n]*?)_($|[^\w])`)
	strike  = regexp.MustCompile(`~~([^~\n]+?)~~`)
)

// marks are what each app writes text as.
type marks struct {
	escape                     func(string) string
	bold, italic, strike, link func(...string) string
}

// convert writes text (no code) with m: headings and bold in bold, italic,
// struck-out, links, images as links to them, bullets and rules.
func convert(s string, m marks) string {
	// Bold and italic stand in for each other's marks while both are
	// written, so * means only what it meant.
	const b0, b1, i0, i1 = "\x01", "\x02", "\x03", "\x04"
	s = m.escape(s)
	s = rule.ReplaceAllString(s, "──────────")
	s = heading.ReplaceAllString(s, b0+"$1"+b1)
	s = bullet.ReplaceAllString(s, "$1• ")
	s = image.ReplaceAllStringFunc(s, func(x string) string {
		g := image.FindStringSubmatch(x)
		return m.link(g[2], "image"+orEmpty(": ", g[1]))
	})
	s = link.ReplaceAllStringFunc(s, func(x string) string {
		g := link.FindStringSubmatch(x)
		return m.link(g[2], g[1])
	})
	s = bold.ReplaceAllString(s, b0+"$1$2"+b1)
	s = italic.ReplaceAllString(s, "$1$4"+i0+"$2$5"+i1+"$3$6")
	s = strike.ReplaceAllStringFunc(s, func(x string) string { return m.strike(strike.FindStringSubmatch(x)[1]) })
	s = between(s, b0, b1, m.bold)
	return between(s, i0, i1, m.italic)
}

// between writes each text between open and close with f.
func between(s, open, close string, f func(...string) string) string {
	var out strings.Builder
	for {
		i := strings.Index(s, open)
		if i < 0 {
			break
		}
		j := strings.Index(s[i+len(open):], close)
		if j < 0 {
			break
		}
		out.WriteString(s[:i])
		out.WriteString(f(s[i+len(open) : i+len(open)+j]))
		s = s[i+len(open)+j+len(close):]
	}
	out.WriteString(s)
	return out.String()
}

func orEmpty(prefix, s string) string {
	if s == "" {
		return ""
	}
	return prefix + s
}

// slackEscape escapes the three characters Slack's text marks up.
var slackEscape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace

// Slack writes md, Markdown, as Slack's mrkdwn.
func Slack(md string) string {
	m := marks{
		escape: slackEscape,
		bold:   func(s ...string) string { return "*" + s[0] + "*" },
		italic: func(s ...string) string { return "_" + s[0] + "_" },
		strike: func(s ...string) string { return "~" + s[0] + "~" },
		link: func(s ...string) string {
			if s[1] == s[0] {
				return "<" + s[0] + ">"
			}
			return "<" + s[0] + "|" + s[1] + ">"
		},
	}
	var out strings.Builder
	for _, p := range split(md) {
		switch {
		case p.block:
			out.WriteString("```\n" + slackEscape(p.text) + "\n```")
		case p.code:
			out.WriteString("`" + slackEscape(p.text) + "`")
		default:
			out.WriteString(convert(p.text, m))
		}
	}
	return strings.TrimSpace(out.String())
}

// Telegram writes md, Markdown, as the HTML Telegram's parse_mode HTML
// takes.
func Telegram(md string) string {
	m := marks{
		escape: html.EscapeString,
		bold:   func(s ...string) string { return "<b>" + s[0] + "</b>" },
		italic: func(s ...string) string { return "<i>" + s[0] + "</i>" },
		strike: func(s ...string) string { return "<s>" + s[0] + "</s>" },
		link: func(s ...string) string {
			return `<a href="` + strings.ReplaceAll(s[0], `"`, "&quot;") + `">` + s[1] + "</a>"
		},
	}
	var out strings.Builder
	for _, p := range split(md) {
		switch {
		case p.block && p.lang != "":
			out.WriteString(`<pre><code class="language-` + html.EscapeString(p.lang) + `">` + html.EscapeString(p.text) + "</code></pre>")
		case p.block:
			out.WriteString("<pre>" + html.EscapeString(p.text) + "</pre>")
		case p.code:
			out.WriteString("<code>" + html.EscapeString(p.text) + "</code>")
		default:
			out.WriteString(convert(p.text, m))
		}
	}
	return strings.TrimSpace(out.String())
}

// Plain writes md, Markdown, as plain text: its marks left out, links
// with their addresses.
func Plain(md string) string {
	m := marks{
		escape: func(s string) string { return s },
		bold:   func(s ...string) string { return s[0] },
		italic: func(s ...string) string { return s[0] },
		strike: func(s ...string) string { return s[0] },
		link: func(s ...string) string {
			if s[1] == s[0] {
				return s[0]
			}
			return s[1] + " (" + s[0] + ")"
		},
	}
	var out strings.Builder
	for _, p := range split(md) {
		if p.code {
			out.WriteString(p.text)
		} else {
			out.WriteString(convert(p.text, m))
		}
	}
	return strings.TrimSpace(out.String())
}

// Chunks cuts text into pieces of at most max bytes, each a whole UTF-8
// string, at paragraph breaks, else line breaks, else spaces where it can:
// for apps that take messages up to a length.
func Chunks(text string, max int) []string {
	var out []string
	for len(text) > max {
		cut := max
		for !utf8.RuneStart(text[cut]) {
			cut--
		}
		for _, sep := range []string{"\n\n", "\n", " "} {
			if i := strings.LastIndex(text[:cut], sep); i > max/2 {
				cut = i
				break
			}
		}
		out = append(out, strings.TrimRight(text[:cut], " \n"))
		text = strings.TrimLeft(text[cut:], " \n")
	}
	if text != "" || len(out) == 0 {
		out = append(out, text)
	}
	return out
}
