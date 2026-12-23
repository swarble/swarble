package jira

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

// IsKey reports whether s is an issue key, like PROJ-123.
func IsKey(s string) bool { return keyPattern.MatchString(s) }

var keyInText = regexp.MustCompile(`\b[A-Z][A-Z0-9_]*-[0-9]+\b`)

// FindKey returns the first issue key in s, such as in a link to an issue;
// "" if it has none.
func FindKey(s string) string { return keyInText.FindString(s) }

// IssueURL is the address of an issue on a site.
func IssueURL(site, key string) string { return "https://" + site + "/browse/" + url.PathEscape(key) }

// maxText caps the text of a comment or a description; Jira takes at most
// 32767 characters.
const maxText = 30000

// adf turns Markdown into the ADF document of a comment or a description,
// clipped to what Jira takes.
func adf(markdown string) map[string]any {
	if r := []rune(markdown); len(r) > maxText {
		markdown = string(r[:maxText]) + "…"
	}
	return MarkdownADF(markdown)
}

// AddComment adds a comment written in Markdown to an issue, as the user
// the client is authenticated as.
func (c *Client) AddComment(ctx context.Context, key, markdown string) error {
	if !keyPattern.MatchString(key) {
		return fmt.Errorf("%q is not an issue key like PROJ-123", key)
	}
	return c.do(ctx, http.MethodPost, "/rest/api/3/issue/"+url.PathEscape(key)+"/comment", nil, map[string]any{"body": adf(markdown)}, nil)
}

// AddWikiComment adds a comment written in Jira wiki markup to an issue, as
// the user the client is authenticated as. Version 2 of the API takes wiki
// markup, which shows the issue's attached images: !screenshot.png|width=600!.
func (c *Client) AddWikiComment(ctx context.Context, key, wiki string) error {
	if !keyPattern.MatchString(key) {
		return fmt.Errorf("%q is not an issue key like PROJ-123", key)
	}
	return c.do(ctx, http.MethodPost, "/rest/api/2/issue/"+url.PathEscape(key)+"/comment", nil, map[string]any{"body": clip(wiki, maxText)}, nil)
}

// MarkdownADF turns Markdown into an Atlassian Document Format document:
// paragraphs, headings, lists, fenced code, rules, and bold, italic, code
// and links within lines. What else Markdown has stays as plain text.
func MarkdownADF(md string) map[string]any {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var blocks []any
	var para []string
	flush := func() {
		if len(para) == 0 {
			return
		}
		var content []any
		for i, l := range para {
			if i > 0 {
				content = append(content, map[string]any{"type": "hardBreak"})
			}
			content = append(content, inlineADF(l)...)
		}
		blocks = append(blocks, map[string]any{"type": "paragraph", "content": content})
		para = nil
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```"):
			flush()
			lang := strings.TrimSpace(strings.TrimPrefix(trimmed, "```"))
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			block := map[string]any{"type": "codeBlock", "content": textContent(strings.Join(code, "\n"))}
			if lang != "" {
				block["attrs"] = map[string]any{"language": lang}
			}
			blocks = append(blocks, block)
		case trimmed == "":
			flush()
		case headingLine.MatchString(trimmed):
			flush()
			m := headingLine.FindStringSubmatch(trimmed)
			blocks = append(blocks, map[string]any{"type": "heading", "attrs": map[string]any{"level": len(m[1])}, "content": inlineADF(m[2])})
		case ruleLine.MatchString(trimmed):
			flush()
			blocks = append(blocks, map[string]any{"type": "rule"})
		case bulletLine.MatchString(line) || orderedLine.MatchString(line):
			flush()
			ordered := orderedLine.MatchString(line)
			pattern := bulletLine
			if ordered {
				pattern = orderedLine
			}
			var items []any
			for ; i < len(lines) && pattern.MatchString(lines[i]); i++ {
				text := pattern.FindStringSubmatch(lines[i])[1]
				items = append(items, map[string]any{"type": "listItem", "content": []any{
					map[string]any{"type": "paragraph", "content": inlineADF(text)}}})
			}
			i--
			kind := "bulletList"
			if ordered {
				kind = "orderedList"
			}
			blocks = append(blocks, map[string]any{"type": kind, "content": items})
		default:
			para = append(para, line)
		}
	}
	flush()
	if blocks == nil {
		blocks = []any{map[string]any{"type": "paragraph", "content": []any{}}}
	}
	return map[string]any{"type": "doc", "version": 1, "content": blocks}
}

var (
	headingLine = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	ruleLine    = regexp.MustCompile(`^(-{3,}|\*{3,}|_{3,})$`)
	bulletLine  = regexp.MustCompile(`^\s*[-*+]\s+(.*)$`)
	orderedLine = regexp.MustCompile(`^\s*\d+[.)]\s+(.*)$`)
	// inline finds, in order: code, links, bold, italic.
	inline = regexp.MustCompile("`([^`]+)`|\\[([^\\]]+)\\]\\(([^)\\s]+)\\)|\\*\\*([^*]+)\\*\\*|__([^_]+)__|\\*([^*\\s][^*]*)\\*|\\b_([^_\\s][^_]*)_\\b")
)

// textContent is text as a list of one text node, or none for empty text,
// which ADF doesn't allow.
func textContent(s string) []any {
	if s == "" {
		return []any{}
	}
	return []any{map[string]any{"type": "text", "text": s}}
}

// inlineADF turns one line of Markdown into text nodes with marks.
func inlineADF(s string) []any {
	var out []any
	text := func(t string, marks ...map[string]any) {
		if t == "" {
			return
		}
		n := map[string]any{"type": "text", "text": t}
		if len(marks) > 0 {
			ms := make([]any, len(marks))
			for i, m := range marks {
				ms[i] = m
			}
			n["marks"] = ms
		}
		out = append(out, n)
	}
	last := 0
	for _, m := range inline.FindAllStringSubmatchIndex(s, -1) {
		text(s[last:m[0]])
		group := func(i int) string {
			if m[2*i] < 0 {
				return ""
			}
			return s[m[2*i]:m[2*i+1]]
		}
		switch {
		case m[2] >= 0:
			text(group(1), map[string]any{"type": "code"})
		case m[4] >= 0:
			href := group(3)
			if u, err := url.Parse(href); err == nil && (u.Scheme == "http" || u.Scheme == "https") {
				text(group(2), map[string]any{"type": "link", "attrs": map[string]any{"href": href}})
			} else {
				text(group(2))
			}
		case m[8] >= 0:
			text(group(4), map[string]any{"type": "strong"})
		case m[10] >= 0:
			text(group(5), map[string]any{"type": "strong"})
		case m[12] >= 0:
			text(group(6), map[string]any{"type": "em"})
		case m[14] >= 0:
			text(group(7), map[string]any{"type": "em"})
		}
		last = m[1]
	}
	text(s[last:])
	if out == nil {
		return []any{}
	}
	return out
}
