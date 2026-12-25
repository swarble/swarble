package email

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"mime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/emersion/go-imap/backend/backendutil"
	"github.com/emersion/go-message/mail"
	"github.com/emersion/go-message/textproto"
)

func TestServers(t *testing.T) {
	for _, tc := range []struct {
		address, imap, smtp string
		wantIMAP, wantSMTP  string
		err                 string
	}{
		{address: "ada@gmail.com", wantIMAP: "imap.gmail.com:993", wantSMTP: "smtp.gmail.com:465"},
		{address: "ada@googlemail.com", wantIMAP: "imap.gmail.com:993", wantSMTP: "smtp.gmail.com:465"},
		{address: "ada@icloud.com", wantIMAP: "imap.mail.me.com:993", wantSMTP: "smtp.mail.me.com:587"},
		{address: "ada@me.com", wantIMAP: "imap.mail.me.com:993", wantSMTP: "smtp.mail.me.com:587"},
		{address: "ada@fastmail.fm", wantIMAP: "imap.fastmail.com:993", wantSMTP: "smtp.fastmail.com:465"},
		{address: "ada@yahoo.co.uk", wantIMAP: "imap.mail.yahoo.com:993", wantSMTP: "smtp.mail.yahoo.com:465"},
		{address: "ada@zoho.com", wantIMAP: "imap.zoho.com:993", wantSMTP: "smtp.zoho.com:465"},
		{address: "ada@Acme.com", wantIMAP: "imap.acme.com", wantSMTP: "smtp.acme.com"},
		{address: "ada@acme.com", imap: "mail.acme.com:993", wantIMAP: "mail.acme.com:993", wantSMTP: "smtp.acme.com"},
		{address: "ada@gmail.com", smtp: "smtp.gmail.com:587", wantIMAP: "imap.gmail.com:993", wantSMTP: "smtp.gmail.com:587"},
		{address: "ada@live.example.org", wantIMAP: "imap.live.example.org", wantSMTP: "smtp.live.example.org"},
		{address: "ada@outlook.com", err: "OAuth"},
		{address: "ada@hotmail.co.uk", err: "OAuth"},
		// A bridge on the Mac may reach it.
		{address: "ada@outlook.com", imap: "127.0.0.1:1143", smtp: "127.0.0.1:1025", wantIMAP: "127.0.0.1:1143", wantSMTP: "127.0.0.1:1025"},
		{address: "ada", err: "email address"},
	} {
		imap, smtp, err := Servers(tc.address, tc.imap, tc.smtp)
		if tc.err != "" {
			if err == nil || !strings.Contains(err.Error(), tc.err) {
				t.Errorf("Servers(%q) = %q, %q, %v; want an error about %s", tc.address, imap, smtp, err, tc.err)
			}
			continue
		}
		if err != nil || imap != tc.wantIMAP || smtp != tc.wantSMTP {
			t.Errorf("Servers(%q, %q, %q) = %q, %q, %v; want %q, %q", tc.address, tc.imap, tc.smtp, imap, smtp, err, tc.wantIMAP, tc.wantSMTP)
		}
	}
}

func TestNormalize(t *testing.T) {
	for _, tc := range []struct {
		f       func(string) (string, error)
		in, out string
	}{
		{NormalizeServer, "IMAP.Example.com", "imap.example.com"},
		{NormalizeServer, " imaps://imap.example.com:993/ ", "imap.example.com:993"},
		{NormalizeServer, "smtp.example.com:587", "smtp.example.com:587"},
		{NormalizeServer, "127.0.0.1:1143", "127.0.0.1:1143"},
		{NormalizeServer, "::1", "[::1]"},
		{NormalizeServer, "[::1]:1143", "[::1]:1143"},
		{NormalizeServer, "imap.example.com:0", ""},
		{NormalizeServer, "imap.example.com:70000", ""},
		{NormalizeServer, "imap example.com", ""},
		{NormalizeServer, "https://imap.example.com/path", ""},
		{NormalizeAddress, "Ada <ADA@Acme.COM>", "ADA@acme.com"},
		{NormalizeAddress, "ada@acme.com", "ada@acme.com"},
		{NormalizeAddress, "ada", ""},
		{NormalizePassword, "abcd efgh ijkl mnop", "abcdefghijklmnop"},
		{NormalizePassword, "abcd-efgh-ijkl-mnop", "abcd-efgh-ijkl-mnop"},
		{NormalizePassword, "my pass word", "my pass word"},
		{NormalizePassword, "a\nb", ""},
		{NormalizeSend, "true", "true"},
		{NormalizeSend, "false", ""},
		{NormalizeSend, "maybe", ""},
	} {
		got, err := tc.f(tc.in)
		if tc.out == "" && err == nil && got != "" || tc.out != "" && (err != nil || got != tc.out) {
			t.Errorf("normalizing %q = %q, %v; want %q", tc.in, got, err, tc.out)
		}
	}
	if _, err := NormalizeSend("maybe"); err == nil {
		t.Error("NormalizeSend took maybe")
	}
}

func TestRoutes(t *testing.T) {
	got := routes("imap.acme.com", "993", "143")
	want := []route{{"imap.acme.com", "imap.acme.com:993", true}, {"imap.acme.com", "imap.acme.com:143", false}}
	if !slices.Equal(got, want) {
		t.Errorf("routes without a port = %v", got)
	}
	if got := routes("smtp.mail.me.com:587", "465", "587"); !slices.Equal(got, []route{{"smtp.mail.me.com", "smtp.mail.me.com:587", false}}) {
		t.Errorf("routes on 587 = %v", got)
	}
	if got := routes("127.0.0.1:1143", "993", "143"); !slices.Equal(got, []route{{"127.0.0.1", "127.0.0.1:1143", true}, {"127.0.0.1", "127.0.0.1:1143", false}}) {
		t.Errorf("routes on another port = %v", got)
	}
}

func TestPasswordHelp(t *testing.T) {
	for host, want := range map[string]string{
		"imap.gmail.com":        "myaccount.google.com/apppasswords",
		"imap.mail.me.com":      "App-Specific Passwords",
		"imap.fastmail.com":     "Fastmail",
		"imap.mail.yahoo.com":   "login.yahoo.com",
		"imap.zoho.eu":          "accounts.zoho.com",
		"outlook.office365.com": "OAuth",
		"mail.acme.com":         "app password",
	} {
		if got := passwordHelp(host, "ada@acme.com").Error(); !strings.Contains(got, want) {
			t.Errorf("passwordHelp(%q) = %q, want %q in it", host, got, want)
		}
	}
	if err := loginError("IMAP", "imap.gmail.com", "ada@gmail.com", "[AUTHENTICATIONFAILED] Invalid credentials (Failure)"); !strings.Contains(err.Error(),
		"the IMAP server imap.gmail.com didn't take the user name and password ([AUTHENTICATIONFAILED] Invalid credentials (Failure)). Gmail wants an app password") {
		t.Errorf("loginError = %v", err)
	}
}

const plainMessage = "From: Ada Lovelace <ada@acme.example>\r\n" +
	"Reply-To: Ada <ada+replies@acme.example>\r\n" +
	"To: Bob <bob@example.org>\r\n" +
	"Subject: Hello\r\n" +
	"Date: Mon, 19 Oct 2026 10:00:00 +0000\r\n" +
	"Message-ID: <1@acme.example>\r\n" +
	"References: <0@acme.example>\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"\r\n" +
	"Hi Bob,   \r\n\r\n\r\n\r\nSee you.\r\n"

const htmlMessage = "From: news@acme.example\r\n" +
	"Subject: News\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n" +
	"\r\n" +
	"<html><head><style>p { color: red }</style><title>News</title></head><body>\r\n" +
	"<!-- a comment <p>hidden</p> -->\r\n" +
	"<p>Hello&nbsp;<b>Bob</b>,\r\n   how are you?</p><p>Read <a href=\"https://acme.example/x?a=1&amp;b=2\">the report</a>, " +
	"or write to <a href='mailto:ada@acme.example'>ada@acme.example</a>.</p>" +
	"<ul><li>One</li><li>Two &amp; three</li></ul><script>alert(\"<p>no</p>\")</script>" +
	"<table><tr><td>A</td><td>B</td></tr></table></body></html>\r\n"

var pdf = bytes.Repeat([]byte("%PDF-1.4 binary \x00\x01\x02\xff"), 40)

// mixedMessage has its text twice (plain and HTML), a PDF, a text file with
// a name in RFC 2231's form, and an image of its HTML.
var mixedMessage = "From: Ada <ada@acme.example>\r\n" +
	"To: bob@example.org\r\n" +
	"Subject: The report\r\n" +
	"MIME-Version: 1.0\r\n" +
	"Content-Type: multipart/mixed; boundary=outer\r\n" +
	"\r\n" +
	"--outer\r\n" +
	"Content-Type: multipart/alternative; boundary=inner\r\n" +
	"\r\n" +
	"--inner\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"\r\n" +
	"Here is the report.\r\n" +
	"--inner\r\n" +
	"Content-Type: text/html; charset=utf-8\r\n" +
	"\r\n" +
	"<p>Here is <b>the report</b>.</p>\r\n" +
	"--inner--\r\n" +
	"--outer\r\n" +
	"Content-Type: application/pdf; name=\"report.pdf\"\r\n" +
	"Content-Disposition: attachment; filename=\"report.pdf\"\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	base64Lines(pdf) +
	"--outer\r\n" +
	"Content-Type: text/plain; charset=utf-8\r\n" +
	"Content-Disposition: attachment; filename*=UTF-8''r%C3%A9sum%C3%A9.txt\r\n" +
	"\r\n" +
	"Ada, résumé\r\n" +
	"--outer\r\n" +
	"Content-Type: image/png\r\n" +
	"Content-ID: <logo@acme.example>\r\n" +
	"Content-Transfer-Encoding: base64\r\n" +
	"\r\n" +
	base64Lines([]byte("\x89PNG not really")) +
	"--outer--\r\n"

func base64Lines(b []byte) string {
	s := base64.StdEncoding.EncodeToString(b)
	var out strings.Builder
	for len(s) > 76 {
		out.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	return out.String() + s + "\r\n"
}

// latinMessage is in ISO-8859-1, with its header in RFC 2047's words.
var latinMessage = "From: =?ISO-8859-1?Q?Andr=E9?= <andre@example.fr>\r\n" +
	"To: " + mime.BEncoding.Encode("UTF-8", "Zoë") + " <zoe@example.org>\r\n" +
	"Subject: " + mime.BEncoding.Encode("UTF-8", "Ça va? Très bien") + "\r\n" +
	"Content-Type: text/plain; charset=iso-8859-1\r\n" +
	"Content-Transfer-Encoding: quoted-printable\r\n" +
	"\r\n" +
	"Bonjour, voil=E0 le caf=E9.\r\n"

func TestParseMessage(t *testing.T) {
	p, err := parseMessage(strings.NewReader(plainMessage), maxText)
	if err != nil || p.text != "Hi Bob,\n\nSee you." || p.html || p.cut {
		t.Errorf("plain = %+v, %v", p, err)
	}
	if s, _ := p.header.Subject(); s != "Hello" {
		t.Errorf("subject = %q", s)
	}

	p, err = parseMessage(strings.NewReader(htmlMessage), maxText)
	want := "Hello Bob, how are you?\n\nRead the report <https://acme.example/x?a=1&b=2>, or write to ada@acme.example.\n\n- One\n- Two & three\n\nA B"
	if err != nil || p.text != want || !p.html {
		t.Errorf("HTML = %q, %v; want %q", p.text, err, want)
	}

	p, err = parseMessage(strings.NewReader(mixedMessage), maxText)
	if err != nil || p.text != "Here is the report." || p.html || p.cut {
		t.Errorf("multipart = %+v, %v", p, err)
	}
	// The start of it: its text, though not the rest.
	cut := mixedMessage[:strings.Index(mixedMessage, "Content-Transfer-Encoding: base64")+60]
	if p, err := parseMessage(strings.NewReader(cut), maxText); err != nil || p.text != "Here is the report." {
		t.Errorf("the start of a message = %+v, %v", p, err)
	}

	p, err = parseMessage(strings.NewReader(latinMessage), maxText)
	if err != nil || p.text != "Bonjour, voilà le café." {
		t.Errorf("ISO-8859-1 = %q, %v", p.text, err)
	}
	if s, _ := p.header.Subject(); s != "Ça va? Très bien" {
		t.Errorf("encoded subject = %q", s)
	}
	if got := headerAddresses(p.header, "From"); !slices.Equal(got, []string{"André <andre@example.fr>"}) {
		t.Errorf("encoded From = %q", got)
	}
	if got := headerAddresses(p.header, "To"); !slices.Equal(got, []string{"Zoë <zoe@example.org>"}) {
		t.Errorf("encoded To = %q", got)
	}

	windows := "Content-Type: text/plain; charset=windows-1252\r\n\r\nIt\x92s \x93quoted\x94 \x96 \x80 5\r\n"
	if p, err := parseMessage(strings.NewReader(windows), maxText); err != nil || p.text != "It’s “quoted” – € 5" {
		t.Errorf("windows-1252 = %q, %v", p.text, err)
	}

	long := "Content-Type: text/plain\r\n\r\n" + strings.Repeat("a", 50)
	if p, _ := parseMessage(strings.NewReader(long), 10); p.text != strings.Repeat("a", 10) || !p.cut {
		t.Errorf("a long text = %+v", p)
	}
}

func TestSnippet(t *testing.T) {
	if got := snippet("Sure, Thursday works.\n\nOn Mon, Ada wrote:\n> Can we meet?\n>\n> Ada"); got != "Sure, Thursday works. On Mon, Ada wrote:" {
		t.Errorf("snippet = %q", got)
	}
	if got := snippet(strings.Repeat("word ", 100)); !strings.HasSuffix(got, "…") || len([]rune(got)) > maxSnippet+1 {
		t.Errorf("a long snippet = %q", got)
	}
}

func TestAttachments(t *testing.T) {
	r := bufio.NewReader(strings.NewReader(mixedMessage))
	h, err := textproto.ReadHeader(r)
	if err != nil {
		t.Fatal(err)
	}
	bs, err := backendutil.FetchBodyStructure(h, r, true)
	if err != nil {
		t.Fatal(err)
	}
	got := attachments(bs)
	if len(got) != 3 {
		t.Fatalf("attachments = %+v", got)
	}
	for i, want := range []attachment{
		{Index: 1, Name: "report.pdf", Type: "application/pdf", path: []int{2}, encoding: "base64"},
		{Index: 2, Name: "résumé.txt", Type: "text/plain", path: []int{3}},
		{Index: 3, Name: "attachment-3.png", Type: "image/png", Inline: true, path: []int{4}, encoding: "base64"},
	} {
		a := got[i]
		if a.Index != want.Index || a.Name != want.Name || a.Type != want.Type || a.Inline != want.Inline || !slices.Equal(a.path, want.path) ||
			a.encoding != want.encoding || a.Size <= 0 {
			t.Errorf("attachment %d = %+v, want %+v", i+1, a, want)
		}
	}
	if d := got[0].Size - int64(len(pdf)); d < -10 || d > 10 {
		t.Errorf("the PDF's size = %d, want about %d", got[0].Size, len(pdf))
	}

	// One message, no attachments.
	r = bufio.NewReader(strings.NewReader(plainMessage))
	h, _ = textproto.ReadHeader(r)
	if bs, _ := backendutil.FetchBodyStructure(h, r, true); len(attachments(bs)) != 0 {
		t.Errorf("a plain message has attachments: %+v", attachments(bs))
	}
}

func TestParam(t *testing.T) {
	for _, tc := range []struct {
		params map[string]string
		want   string
	}{
		{map[string]string{"filename": "a.pdf"}, "a.pdf"},
		{map[string]string{"filename*": "UTF-8''r%C3%A9sum%C3%A9.txt"}, "résumé.txt"},
		{map[string]string{"filename*0*": "UTF-8''r%C3%A9", "filename*1*": "sum%C3%A9.txt"}, "résumé.txt"},
		{map[string]string{"filename*0": "long ", "filename*1": "name.txt"}, "long name.txt"},
		{map[string]string{"name": "x"}, ""},
	} {
		if got := param(tc.params, "filename"); got != tc.want {
			t.Errorf("param(%v) = %q, want %q", tc.params, got, tc.want)
		}
	}
}

func TestOutgoing(t *testing.T) {
	date := time.Date(2026, 10, 23, 9, 30, 0, 0, time.UTC)
	o := outgoing{From: "me@acme.example", To: []*mail.Address{{Name: "Ada Lovelace", Address: "ada@example.org"}},
		Bcc: []*mail.Address{{Address: "boss@acme.example"}}, Subject: "Café on Thursday?", Body: "Hi Ada,\nThursday at 10?\n",
		Date: date, MessageID: "abc@acme.example"}
	raw, err := o.bytes(false)
	if err != nil {
		t.Fatal(err)
	}
	p, err := parseMessage(bytes.NewReader(raw), maxText)
	if err != nil || p.text != "Hi Ada,\nThursday at 10?" {
		t.Fatalf("sent = %q, %v", raw, err)
	}
	h := p.header
	subject, _ := h.Subject()
	id, _ := h.MessageID()
	if subject != "Café on Thursday?" || id != "abc@acme.example" || h.Get("Bcc") != "" || h.Get("From") != "<me@acme.example>" ||
		!slices.Equal(headerAddresses(h, "To"), []string{"Ada Lovelace <ada@example.org>"}) || h.Get("Mime-Version") != "1.0" {
		t.Errorf("sent header = %q", raw)
	}
	if got, _ := h.Date(); !got.Equal(date) {
		t.Errorf("date = %v", got)
	}
	if kept, _ := o.bytes(true); !bytes.Contains(kept, []byte("Bcc: <boss@acme.example>")) {
		t.Errorf("the copy kept has no Bcc: %q", kept)
	}
	if got := o.recipients(); !slices.Equal(got, []string{"ada@example.org", "boss@acme.example"}) {
		t.Errorf("recipients = %q", got)
	}
}

func TestReply(t *testing.T) {
	p, err := parseMessage(strings.NewReader(plainMessage), maxText)
	if err != nil {
		t.Fatal(err)
	}
	o := outgoing{From: "bob@example.org", Body: "Thanks, Ada!\n"}
	o.reply(p, "bob@example.org")
	if !slices.Equal(addressTexts(o.To), []string{"Ada <ada+replies@acme.example>"}) || o.Subject != "Re: Hello" || o.InReplyTo != "1@acme.example" ||
		!slices.Equal(o.References, []string{"0@acme.example", "1@acme.example"}) {
		t.Errorf("reply = %+v", o)
	}
	if want := "Thanks, Ada!\n\nOn Mon, 19 Oct 2026 at 10:00, Ada Lovelace <ada@acme.example> wrote:\n> Hi Bob,\n>\n> See you.\n"; o.Body != want {
		t.Errorf("body = %q, want %q", o.Body, want)
	}
	raw, _ := o.bytes(false)
	if !bytes.Contains(raw, []byte("In-Reply-To: <1@acme.example>")) || !bytes.Contains(raw, []byte("References: <0@acme.example> <1@acme.example>")) {
		t.Errorf("reply = %q", raw)
	}

	// To whom it says, and about what.
	o = outgoing{To: []*mail.Address{{Address: "carol@example.org"}}, Subject: "Re: Hello again", Body: "Yes."}
	o.reply(p, "bob@example.org")
	if !slices.Equal(addressTexts(o.To), []string{"carol@example.org"}) || o.Subject != "Re: Hello again" {
		t.Errorf("a reply with its own recipients and subject = %+v", o)
	}

	// A reply to one's own message goes to whom it went to.
	own := strings.NewReplacer("From: Ada Lovelace <ada@acme.example>", "From: Bob <bob@example.org>",
		"Reply-To: Ada <ada+replies@acme.example>\r\n", "", "To: Bob <bob@example.org>", "To: Carol <carol@example.org>").Replace(plainMessage)
	p, _ = parseMessage(strings.NewReader(own), maxText)
	o = outgoing{Body: "One more thing."}
	o.reply(p, "BOB@example.org")
	if !slices.Equal(addressTexts(o.To), []string{"Carol <carol@example.org>"}) {
		t.Errorf("a reply to one's own message goes to %q", addressTexts(o.To))
	}
}

func TestTools(t *testing.T) {
	names := func(cfg ServerConfig) []string {
		var out []string
		for _, tool := range NewServer(cfg).Tools {
			out = append(out, tool.Name)
		}
		return out
	}
	drafts := []string{"list_folders", "search_messages", "read_message", "download_attachment", "mark_messages", "move_messages", "save_draft"}
	cfg := ServerConfig{Address: "ada@acme.example", IMAP: "imap.acme.example", SMTP: "smtp.acme.example"}
	if got := names(cfg); !slices.Equal(got, drafts) {
		t.Errorf("tools = %q", got)
	}
	srv := NewServer(cfg)
	if !strings.Contains(srv.Instructions, "Sending is off") || srv.Name != "swarble-email" {
		t.Errorf("server = %+v", srv)
	}
	if _, err := srv.Call(t.Context(), "send_message", []byte(`{"to":["bob@example.org"],"subject":"Hi","body":"Hi"}`)); err == nil ||
		err.Error() != `unknown tool "send_message"` {
		t.Errorf("send_message without sending = %v", err)
	}
	cfg.Send = true
	if got := names(cfg); !slices.Equal(got, append(drafts, "send_message")) {
		t.Errorf("tools that send = %q", got)
	}
	for _, tool := range NewServer(cfg).Tools {
		if tool.Annotations["readOnlyHint"] == nil || tool.Description == "" || tool.InputSchema["type"] != "object" {
			t.Errorf("tool %s = %+v", tool.Name, tool)
		}
	}
}
