package email

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/textproto"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/backend"
	"github.com/emersion/go-imap/backend/memory"
	"github.com/emersion/go-imap/server"
)

// fakeBackend is go-imap's memory backend, whose mailboxes also move
// messages (MOVE) and count the unread ones, which it doesn't.
type fakeBackend struct{ *memory.Backend }

func (b fakeBackend) Login(ci *imap.ConnInfo, username, password string) (backend.User, error) {
	u, err := b.Backend.Login(ci, username, password)
	if err != nil {
		return nil, err
	}
	return fakeUser{u}, nil
}

type fakeUser struct{ backend.User }

func (u fakeUser) GetMailbox(name string) (backend.Mailbox, error) {
	m, err := u.User.GetMailbox(name)
	if err != nil {
		return nil, err
	}
	return fakeMailbox{m.(*memory.Mailbox)}, nil
}

type fakeMailbox struct{ *memory.Mailbox }

func (m fakeMailbox) MoveMessages(uid bool, set *imap.SeqSet, dest string) error {
	if err := m.CopyMessages(uid, set, dest); err != nil {
		return err
	}
	if err := m.UpdateMessagesFlags(uid, set, imap.AddFlags, []string{imap.DeletedFlag}); err != nil {
		return err
	}
	return m.Expunge()
}

func (m fakeMailbox) Status(items []imap.StatusItem) (*imap.MailboxStatus, error) {
	st, err := m.Mailbox.Status(items)
	if err != nil {
		return nil, err
	}
	st.Unseen = 0
	for _, msg := range m.Messages {
		if !slices.Contains(msg.Flags, imap.SeenFlag) {
			st.Unseen++
		}
	}
	return st, nil
}

// mailbox is a fake IMAP server on this computer, without TLS, whose user
// "username" (password "password") has an Inbox with plainMessage (UID 1,
// unread), mixedMessage (2, read) and htmlMessage (3, unread), and the
// folders Sent, Drafts, Archive, Trash and Clients.
func mailbox(t *testing.T) (addr string, user backend.User) {
	t.Helper()
	be := memory.New()
	user, err := be.Login(nil, "username", "password")
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Sent", "Drafts", "Archive", "Trash", "Clients"} {
		if err := user.CreateMailbox(name); err != nil {
			t.Fatal(err)
		}
	}
	inbox, _ := user.GetMailbox("INBOX")
	inbox.(*memory.Mailbox).Messages = nil
	day := time.Date(2026, 10, 19, 10, 0, 0, 0, time.UTC)
	for i, m := range []struct {
		raw   string
		flags []string
	}{{plainMessage, nil}, {mixedMessage, []string{imap.SeenFlag}}, {htmlMessage, nil}} {
		// Two days apart: the memory backend's SINCE leaves out the day itself.
		if err := inbox.CreateMessage(m.flags, day.AddDate(0, 0, 2*i), bytes.NewBufferString(m.raw)); err != nil {
			t.Fatal(err)
		}
	}
	s := server.New(fakeBackend{be})
	s.AllowInsecureAuth, s.ErrorLog = true, quiet
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go s.Serve(ln)
	t.Cleanup(func() { s.Close() })
	return ln.Addr().String(), user
}

// messages are the messages of a folder of the fake server.
func messages(t *testing.T, user backend.User, name string) []*memory.Message {
	t.Helper()
	m, err := user.GetMailbox(name)
	if err != nil {
		t.Fatal(err)
	}
	return m.(*memory.Mailbox).Messages
}

// call runs a tool, and returns its result as JSON would have it.
func call[T any](t *testing.T, s *session, name, args string) T {
	t.Helper()
	res, err := s.call(t.Context(), name, json.RawMessage(args))
	if err != nil {
		t.Fatalf("%s %s: %v", name, args, err)
	}
	b, _ := json.Marshal(res)
	var out T
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func callErr(t *testing.T, s *session, name, args string) error {
	t.Helper()
	_, err := s.call(t.Context(), name, json.RawMessage(args))
	if err == nil {
		t.Errorf("%s %s succeeded", name, args)
	}
	return err
}

func TestCheck(t *testing.T) {
	addr, _ := mailbox(t)
	v := map[string]string{FieldAddress: "ada@acme.example", FieldUsername: "username", FieldPassword: "password", FieldIMAP: addr}
	res, err := Check(t.Context(), nil, v)
	if err != nil || res.Message != "Connected to ada@acme.example: 3 messages in Inbox, 2 unread. Agents may save drafts, not send." ||
		res.Fill[FieldIMAP] != addr || res.Fill[FieldSMTP] != "" {
		t.Errorf("Check = %+v, %v", res, err)
	}

	smtp := fakeSMTPServer(t)
	v[FieldSMTP], v[FieldSend] = smtp.addr, "true"
	res, err = Check(t.Context(), nil, v)
	if err != nil || !strings.HasSuffix(res.Message, "Agents may save drafts and send email.") || res.Fill[FieldSMTP] != smtp.addr {
		t.Errorf("Check with sending = %+v, %v", res, err)
	}
	if smtp.messages() != 0 {
		t.Error("Check sent mail")
	}

	v[FieldPassword] = "wrong"
	if _, err := Check(t.Context(), nil, v); err == nil || !strings.Contains(err.Error(), "didn't take the user name and password") ||
		!strings.Contains(err.Error(), "app password") {
		t.Errorf("Check with a wrong password = %v", err)
	}

	// Nothing there.
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	closed := ln.Addr().String()
	ln.Close()
	v[FieldIMAP], v[FieldPassword] = closed, "password"
	if _, err := Check(t.Context(), nil, v); err == nil || !strings.Contains(err.Error(), "could not reach the IMAP server "+closed) {
		t.Errorf("Check of a closed port = %v", err)
	}
}

func TestMailbox(t *testing.T) {
	addr, user := mailbox(t)
	dir := t.TempDir()
	s := newSession(ServerConfig{Address: "bob@example.org", Username: "username", Password: "password", IMAP: addr, SMTP: "127.0.0.1:1", Dir: dir})
	defer s.close()

	folders := call[[]folderInfo](t, s, "list_folders", `{}`)
	uses := map[string]string{}
	for _, f := range folders {
		uses[f.Name] = f.Use
	}
	if len(folders) != 6 || folders[0].Name != "INBOX" || *folders[0].Messages != 3 || *folders[0].Unread != 2 ||
		uses["Sent"] != "Sent" || uses["Drafts"] != "Drafts" || uses["Archive"] != "Archive" || uses["Trash"] != "Trash" || uses["Clients"] != "" {
		t.Errorf("folders = %+v", folders)
	}

	all := call[found](t, s, "search_messages", `{}`)
	if all.Folder != "INBOX" || all.Total != 3 || all.More || len(all.Messages) != 3 {
		t.Fatalf("the Inbox = %+v", all)
	}
	latest, report, hello := all.Messages[0], all.Messages[1], all.Messages[2]
	if latest.UID != 3 || latest.Subject != "News" || latest.Snippet != "Hello Bob, how are you? Read the report <https://acme.example/x?a=1&b=2>, or write to ada@acme.example. - One - Two & three A B" ||
		!slices.Equal(latest.Flags, []string{"unread"}) || latest.Attachments {
		t.Errorf("the latest = %+v", latest)
	}
	if report.UID != 2 || !report.Attachments || report.Snippet != "Here is the report." || len(report.Flags) != 0 {
		t.Errorf("the report = %+v", report)
	}
	if hello.UID != 1 || hello.From != "Ada Lovelace <ada@acme.example>" || !slices.Equal(hello.To, []string{"Bob <bob@example.org>"}) ||
		hello.Date != "2026-10-19T10:00:00Z" || hello.Snippet != "Hi Bob, See you." {
		t.Errorf("hello = %+v", hello)
	}
	if got := call[found](t, s, "search_messages", `{"limit": 1}`); got.Total != 3 || !got.More || len(got.Messages) != 1 || got.Messages[0].UID != 3 {
		t.Errorf("the latest one = %+v", got)
	}
	for args, want := range map[string][]uint32{
		`{"unread": true}`:                       {3, 1},
		`{"unread": false}`:                      {2},
		`{"from": "ada"}`:                        {2, 1},
		`{"subject": "report"}`:                  {2},
		`{"text": "see you"}`:                    {1},
		`{"since": "2026-10-20"}`:                {3, 2},
		`{"before": "2026-10-20"}`:               {1},
		`{"from": "ada", "since": "2026-10-20"}`: {2},
	} {
		got := call[found](t, s, "search_messages", args)
		var uids []uint32
		for _, m := range got.Messages {
			uids = append(uids, m.UID)
		}
		if !slices.Equal(uids, want) || got.Total != len(want) {
			t.Errorf("search %s = %v, want %v", args, uids, want)
		}
	}
	if err := callErr(t, s, "search_messages", `{"since": "last week"}`); err != nil && !strings.Contains(err.Error(), "not a date") {
		t.Errorf("a bad date = %v", err)
	}
	if err := callErr(t, s, "search_messages", `{"folder": "Nowhere"}`); err != nil && !strings.Contains(err.Error(), "no folder \"Nowhere\"") {
		t.Errorf("a folder that isn't = %v", err)
	}

	msg := call[read](t, s, "read_message", `{"uid": 1}`)
	if msg.Folder != "INBOX" || msg.From != "Ada Lovelace <ada@acme.example>" || !slices.Equal(msg.ReplyTo, []string{"Ada <ada+replies@acme.example>"}) ||
		msg.Subject != "Hello" || msg.MessageID != "1@acme.example" || msg.Text != "Hi Bob,\n\nSee you." || msg.Date != "2026-10-19T10:00:00Z" ||
		!slices.Equal(msg.Flags, []string{"unread"}) || len(msg.Attachments) != 0 {
		t.Errorf("read = %+v", msg)
	}
	if flags := messages(t, user, "INBOX")[0].Flags; slices.Contains(flags, imap.SeenFlag) {
		t.Errorf("reading marked it read: %v", flags)
	}
	msg = call[read](t, s, "read_message", `{"folder": "inbox", "uid": 2}`)
	if msg.Text != "Here is the report." || len(msg.Attachments) != 3 || msg.Attachments[0].Name != "report.pdf" || msg.Attachments[1].Name != "résumé.txt" ||
		!msg.Attachments[2].Inline {
		t.Errorf("the report = %+v", msg)
	}
	if err := callErr(t, s, "read_message", `{"uid": 99}`); err != nil && !strings.Contains(err.Error(), "INBOX has no message with UID 99") {
		t.Errorf("a message that isn't = %v", err)
	}

	got := call[downloaded](t, s, "download_attachment", `{"uid": 2, "attachment": "REPORT.pdf"}`)
	if b, err := os.ReadFile(filepath.Join(dir, got.Path)); got.Path != "email/2/report.pdf" || err != nil || !bytes.Equal(b, pdf) || got.Size != int64(len(pdf)) ||
		got.Content != "" {
		t.Errorf("the PDF = %+v, %v", got, err)
	}
	got = call[downloaded](t, s, "download_attachment", `{"uid": 2, "attachment": 2}`)
	if got.Path != "email/2/résumé.txt" || got.Content != "Ada, résumé" {
		t.Errorf("the text file = %+v", got)
	}
	if err := callErr(t, s, "download_attachment", `{"uid": 2, "attachment": "nope.doc"}`); err != nil &&
		!strings.Contains(err.Error(), "no attachment \"nope.doc\"; it has 1: report.pdf, 2: résumé.txt, 3: attachment-3.png") {
		t.Errorf("an attachment that isn't = %v", err)
	}

	mk := call[marked](t, s, "mark_messages", `{"uids": [1, 7], "read": true, "flagged": true}`)
	if !slices.Equal(mk.Marked, []uint32{1}) || !slices.Equal(mk.Missing, []uint32{7}) {
		t.Errorf("marked = %+v", mk)
	}
	if flags := messages(t, user, "INBOX")[0].Flags; !slices.Contains(flags, imap.SeenFlag) || !slices.Contains(flags, imap.FlaggedFlag) {
		t.Errorf("flags = %v", flags)
	}
	call[marked](t, s, "mark_messages", `{"uids": [1], "read": false}`)
	if flags := messages(t, user, "INBOX")[0].Flags; slices.Contains(flags, imap.SeenFlag) || !slices.Contains(flags, imap.FlaggedFlag) {
		t.Errorf("flags marked unread = %v", flags)
	}
	callErr(t, s, "mark_messages", `{"uids": [1]}`)

	if err := callErr(t, s, "move_messages", `{"uids": [3], "to": "Trash"}`); err != nil && !strings.Contains(err.Error(), "Trash: moving mail there deletes it") {
		t.Errorf("moving to Trash = %v", err)
	}
	mv := call[moved](t, s, "move_messages", `{"uids": [3], "to": "archive"}`)
	if mv.From != "INBOX" || mv.To != "Archive" || !slices.Equal(mv.Moved, []uint32{3}) || len(messages(t, user, "INBOX")) != 2 ||
		len(messages(t, user, "Archive")) != 1 || len(messages(t, user, "Trash")) != 0 {
		t.Errorf("moved = %+v", mv)
	}
	call[moved](t, s, "move_messages", `{"uids": [1], "to": "Clients"}`)
	if len(messages(t, user, "Clients")) != 1 {
		t.Error("nothing moved to Clients")
	}
	if got := call[found](t, s, "search_messages", `{"folder": "Clients"}`); len(got.Messages) != 1 || got.Messages[0].Subject != "Hello" {
		t.Errorf("Clients = %+v", got)
	}

	draft := call[drafted](t, s, "save_draft", `{"reply_to": {"folder": "Clients", "uid": 1}, "body": "Thanks, Ada!"}`)
	drafts := messages(t, user, "Drafts")
	if draft.Folder != "Drafts" || draft.Subject != "Re: Hello" || !slices.Equal(draft.To, []string{"Ada <ada+replies@acme.example>"}) || len(drafts) != 1 ||
		!slices.Contains(drafts[0].Flags, imap.DraftFlag) {
		t.Fatalf("draft = %+v, drafts = %+v", draft, drafts)
	}
	for _, want := range []string{"In-Reply-To: <1@acme.example>", "References: <0@acme.example> <1@acme.example>", "From: <bob@example.org>",
		"Thanks, Ada!\r\n\r\nOn Mon, 19 Oct 2026 at 10:00, Ada Lovelace <ada@acme.example> wrote:\r\n> Hi Bob,"} {
		if !bytes.Contains(drafts[0].Body, []byte(want)) {
			t.Errorf("the draft has no %q: %s", want, drafts[0].Body)
		}
	}
	if err := callErr(t, s, "save_draft", `{"subject": "Hi", "body": "Hello"}`); err != nil && !strings.Contains(err.Error(), "give to") {
		t.Errorf("a draft to nobody = %v", err)
	}
	callErr(t, s, "save_draft", `{"to": "not an address", "subject": "Hi", "body": "Hello"}`)
	draft = call[drafted](t, s, "save_draft", `{"to": "carol@example.org, Dan <dan@example.org>", "subject": "Plans", "body": "Lunch?"}`)
	if !slices.Equal(draft.To, []string{"carol@example.org", "Dan <dan@example.org>"}) || len(messages(t, user, "Drafts")) != 2 {
		t.Errorf("a new draft = %+v", draft)
	}
	if _, err := s.call(t.Context(), "send_message", json.RawMessage(`{"to": ["carol@example.org"], "subject": "Hi", "body": "Hi"}`)); err == nil {
		t.Error("it sent without being allowed to")
	}
}

func TestReconnect(t *testing.T) {
	addr, _ := mailbox(t)
	s := newSession(ServerConfig{Address: "bob@example.org", Username: "username", Password: "password", IMAP: addr})
	defer s.close()
	call[found](t, s, "search_messages", `{}`)
	s.c.Terminate() // the server dropped it
	if got := call[found](t, s, "search_messages", `{}`); got.Total != 3 {
		t.Errorf("after the connection was lost = %+v", got)
	}
}

func TestSend(t *testing.T) {
	addr, user := mailbox(t)
	smtp := fakeSMTPServer(t)
	s := newSession(ServerConfig{Address: "bob@example.org", Username: "username", Password: "password", IMAP: addr, SMTP: smtp.addr, Send: true})
	defer s.close()

	out := call[sent](t, s, "send_message", `{"reply_to": {"uid": 1}, "cc": ["carol@example.org"], "bcc": "boss@example.org", "body": "See you then."}`)
	if out.Subject != "Re: Hello" || out.KeptIn != "Sent" || out.Note != "" || !slices.Equal(out.To, []string{"Ada <ada+replies@acme.example>"}) {
		t.Errorf("sent = %+v", out)
	}
	smtp.mu.Lock()
	from, rcpts, data := smtp.from, smtp.rcpts, smtp.data
	smtp.mu.Unlock()
	if from != "bob@example.org" || !slices.Equal(rcpts, []string{"ada+replies@acme.example", "carol@example.org", "boss@example.org"}) ||
		!strings.Contains(data, "In-Reply-To: <1@acme.example>") || strings.Contains(data, "boss@example.org") || !strings.Contains(data, "See you then.") {
		t.Errorf("the server got from %q to %q: %s", from, rcpts, data)
	}
	kept := messages(t, user, "Sent")
	if len(kept) != 1 || !bytes.Contains(kept[0].Body, []byte("Bcc: <boss@example.org>")) || !slices.Contains(kept[0].Flags, imap.SeenFlag) {
		t.Errorf("Sent = %+v", kept)
	}
	if flags := messages(t, user, "INBOX")[0].Flags; !slices.Contains(flags, imap.AnsweredFlag) {
		t.Errorf("the message answered = %v", flags)
	}

	s.cfg.Password = "wrong"
	if err := callErr(t, s, "send_message", `{"to": ["carol@example.org"], "subject": "Hi", "body": "Hi"}`); err != nil &&
		!strings.Contains(err.Error(), "the SMTP server 127.0.0.1 didn't take the user name and password") {
		t.Errorf("sending with a wrong password = %v", err)
	}
	if smtp.messages() != 1 {
		t.Errorf("the server got %d messages", smtp.messages())
	}
}

// fakeSMTP is an SMTP server on this computer, without TLS, that takes
// mail from the user "username" (password "password").
type fakeSMTP struct {
	addr string

	mu    sync.Mutex
	from  string
	rcpts []string
	data  string
	n     int
}

func (f *fakeSMTP) messages() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

func fakeSMTPServer(t *testing.T) *fakeSMTP {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	f := &fakeSMTP{addr: ln.Addr().String()}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go f.serve(conn)
		}
	}()
	return f
}

func (f *fakeSMTP) serve(conn net.Conn) {
	defer conn.Close()
	conn.SetDeadline(time.Now().Add(10 * time.Second))
	tp := textproto.NewConn(conn)
	tp.PrintfLine("220 fake ESMTP")
	var rcpts []string
	from := ""
	for {
		line, err := tp.ReadLine()
		if err != nil {
			return
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			tp.PrintfLine("500 what?")
			continue
		}
		switch strings.ToUpper(fields[0]) {
		case "EHLO", "HELO":
			tp.PrintfLine("250-fake")
			tp.PrintfLine("250 AUTH PLAIN LOGIN")
		case "AUTH":
			if b, _ := base64.StdEncoding.DecodeString(fields[len(fields)-1]); len(fields) == 3 && string(b) == "\x00username\x00password" {
				tp.PrintfLine("235 2.7.0 Accepted")
			} else {
				tp.PrintfLine("535 5.7.8 Bad credentials")
			}
		case "MAIL":
			from = strings.Trim(strings.TrimPrefix(fields[1], "FROM:"), "<>")
			tp.PrintfLine("250 OK")
		case "RCPT":
			rcpts = append(rcpts, strings.Trim(strings.TrimPrefix(fields[1], "TO:"), "<>"))
			tp.PrintfLine("250 OK")
		case "DATA":
			tp.PrintfLine("354 Go on")
			lines, err := tp.ReadDotLines()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.from, f.rcpts, f.data, f.n = from, rcpts, strings.Join(lines, "\n"), f.n+1
			f.mu.Unlock()
			tp.PrintfLine("250 OK")
		case "QUIT":
			tp.PrintfLine("221 Bye")
			return
		default:
			tp.PrintfLine("250 OK")
		}
	}
}
