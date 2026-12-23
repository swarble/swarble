package chattext

import (
	"strings"
	"testing"
)

const sample = "## Weekly report\n\nPosts are **up 12%** on *LinkedIn*, see [the sheet](https://x.co/s?a=1&b=2).\n\n" +
	"- one <two>\n- `a*b*c`\n\n```go\nif a < b { x := 1 }\n```\n~~old~~ ![chart](out/chart.png)"

func TestSlack(t *testing.T) {
	got := Slack(sample)
	for _, want := range []string{
		"*Weekly report*",
		"*up 12%* on _LinkedIn_, see <https://x.co/s?a=1&amp;b=2|the sheet>.",
		"• one &lt;two&gt;",
		"• `a*b*c`",
		"```\nif a &lt; b { x := 1 }\n```",
		"~old~ <out/chart.png|image: chart>",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Slack lacks %q:\n%s", want, got)
		}
	}
}

func TestTelegram(t *testing.T) {
	got := Telegram(sample)
	for _, want := range []string{
		"<b>Weekly report</b>",
		`<b>up 12%</b> on <i>LinkedIn</i>, see <a href="https://x.co/s?a=1&amp;b=2">the sheet</a>.`,
		"• one &lt;two&gt;",
		"• <code>a*b*c</code>",
		`<pre><code class="language-go">if a &lt; b { x := 1 }</code></pre>`,
		`<s>old</s> <a href="out/chart.png">image: chart</a>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("Telegram lacks %q:\n%s", want, got)
		}
	}
}

func TestPlain(t *testing.T) {
	if got := Plain("**Hi** _there_, see [docs](https://d.co)"); got != "Hi there, see docs (https://d.co)" {
		t.Errorf("Plain = %q", got)
	}
}

func TestChunks(t *testing.T) {
	text := strings.Repeat("word ", 30) + "\n\n" + strings.Repeat("ğüş ", 40)
	parts := Chunks(text, 100)
	if len(parts) < 3 || strings.Join(parts, "") == "" {
		t.Fatalf("parts = %q", parts)
	}
	for _, p := range parts {
		if len(p) > 100 || !strings.HasPrefix(p, "w") && !strings.HasPrefix(p, "ğ") {
			t.Errorf("part %q", p)
		}
	}
	if got := Chunks("short", 100); len(got) != 1 || got[0] != "short" {
		t.Errorf("short = %q", got)
	}
}
