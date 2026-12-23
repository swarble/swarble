package jira

import (
	"cmp"
	"encoding/json"
	"strconv"
	"strings"
)

// adfNode is a node of the Atlassian Document Format that Jira Cloud uses
// for descriptions and comments.
type adfNode struct {
	Type    string          `json:"type"`
	Text    string          `json:"text"`
	Attrs   map[string]any  `json:"attrs"`
	Content []adfNode       `json:"content"`
	Marks   json.RawMessage `json:"marks"`
}

// ADFText renders an ADF document as plain text with Markdown-like lists. A
// plain JSON string (older API versions) is returned as is.
func ADFText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var doc adfNode
	if json.Unmarshal(raw, &doc) != nil {
		return ""
	}
	var b strings.Builder
	writeADF(&b, doc, "")
	// Collapse the blank lines that nested blocks leave behind.
	lines := strings.Split(b.String(), "\n")
	var out []string
	for _, l := range lines {
		l = strings.TrimRight(l, " ")
		if l == "" && (len(out) == 0 || out[len(out)-1] == "") {
			continue
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func writeADF(b *strings.Builder, n adfNode, indent string) {
	attr := func(k string) string {
		v, _ := n.Attrs[k].(string)
		return v
	}
	switch n.Type {
	case "text":
		b.WriteString(n.Text)
	case "hardBreak":
		b.WriteString("\n" + indent)
	case "mention", "emoji", "status", "date":
		if t := attr("text"); t != "" {
			b.WriteString(t)
		} else if t := attr("shortName"); t != "" {
			b.WriteString(t)
		}
	case "inlineCard", "blockCard", "embedCard":
		b.WriteString(attr("url"))
	case "media", "mediaInline":
		b.WriteString(mediaText(attr))
	case "mediaSingle", "mediaGroup":
		// Images and files, each on a line of its own, with the caption, if
		// any, after them.
		for i, c := range n.Content {
			if i > 0 {
				b.WriteString("\n" + indent)
			}
			writeADF(b, c, indent)
		}
		if indent == "" {
			b.WriteString("\n\n")
		}
	case "bulletList", "orderedList":
		for i, item := range n.Content {
			marker := "- "
			if n.Type == "orderedList" {
				marker = strconv.Itoa(i+1) + ". "
			}
			b.WriteString(indent + marker)
			for j, c := range item.Content {
				if j > 0 {
					b.WriteString("\n" + indent + "  ")
				}
				writeADF(b, c, indent+"  ")
			}
			b.WriteString("\n")
		}
	case "paragraph", "heading":
		for _, c := range n.Content {
			writeADF(b, c, indent)
		}
		if indent == "" {
			b.WriteString("\n\n")
		}
	case "codeBlock":
		b.WriteString("```\n")
		for _, c := range n.Content {
			writeADF(b, c, "")
		}
		b.WriteString("\n```\n\n")
	case "rule":
		b.WriteString("---\n\n")
	case "tableRow":
		cells := make([]string, 0, len(n.Content))
		for _, c := range n.Content {
			var cb strings.Builder
			writeADF(&cb, c, " ")
			cells = append(cells, strings.Join(strings.Fields(cb.String()), " "))
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	default: // doc, blockquote, panel, table, listItem, expand, …
		for _, c := range n.Content {
			writeADF(b, c, indent)
		}
		if n.Type == "table" {
			b.WriteString("\n")
		}
	}
}

// mediaText is an image or a file in a description or a comment, by the
// name of the attachment it is, "[attachment: screenshot.png]", or by its
// address when it isn't one. Jira names it in alt or, in some responses,
// __fileName.
func mediaText(attr func(string) string) string {
	if attr("type") == "external" && attr("url") != "" {
		return "[image: " + attr("url") + "]"
	}
	if name := cmp.Or(attr("alt"), attr("__fileName"), attr("fileName")); name != "" {
		return "[attachment: " + name + "]"
	}
	return "[attachment]"
}
