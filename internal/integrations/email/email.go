// Package email reads, sorts and answers a mailbox over IMAP, and sends mail
// over SMTP, with the account's password: for Gmail, iCloud Mail, Fastmail,
// Yahoo and Zoho an app password. It backs the email integration: Swarble
// uses it to test its settings (Check), and serves its MCP server
// (NewServer) to the agents that use one, which search and read mail, mark
// and move it, and save drafts; they send only when the integration allows
// it. Nothing in it deletes a message or moves one to Trash.
//
// The errors people read, those of the checks of the settings
// (NormalizeAddress…), of Servers and of Check, are messages of i18n's,
// said in their language (see i18n.Text); what the tools tell agents is in
// English.
package email

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"io"
	"log"
	"mime"
	"net"
	netmail "net/mail"
	"net/smtp"
	"net/textproto"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/emersion/go-imap"
	"github.com/emersion/go-imap/client"
	"github.com/emersion/go-message"
	"github.com/emersion/go-message/charset"
	"github.com/emersion/go-message/mail"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/connect"
)

func init() {
	// Envelopes and file names in charsets other than UTF-8 are decoded
	// with go-message's charsets, which importing it sets up for messages.
	imap.CharsetReader = charset.Reader
}

// Keys of the integration's values.
const (
	// FieldAddress is the mailbox's email address, which mail is sent
	// from.
	FieldAddress = "address"
	// FieldUsername logs in, when it isn't the address.
	FieldUsername = "username"
	// FieldPassword is the account's password: an app password for most
	// providers.
	FieldPassword = "password"
	// FieldIMAP and FieldSMTP are the servers, as host or host:port; a
	// known provider's when empty.
	FieldIMAP = "imap_server"
	FieldSMTP = "smtp_server"
	// FieldSend is "true" when agents may send mail; otherwise they only
	// save drafts.
	FieldSend = "send"
)

// provider is a mail service known by the domain of its addresses.
type provider struct {
	name    string
	domains []string
	// hosts are the domains of its servers.
	hosts      []string
	imap, smtp string
	// password says how to make the app password it wants, as a message
	// of i18n's: a login error says it in the reader's language.
	password error
}

var providers = []provider{
	{name: "Gmail", domains: []string{"gmail.com", "googlemail.com"}, hosts: []string{"gmail.com", "googlemail.com"},
		imap: "imap.gmail.com:993", smtp: "smtp.gmail.com:465",
		password: i18n.Errorf("Gmail wants an app password, not your Google Account's own: make one at https://myaccount.google.com/apppasswords " +
			"(it needs 2-Step Verification; in Google Workspace, an admin may have turned app passwords off).")},
	{name: "iCloud Mail", domains: []string{"icloud.com", "me.com", "mac.com"}, hosts: []string{"me.com"},
		imap: "imap.mail.me.com:993", smtp: "smtp.mail.me.com:587",
		password: i18n.Errorf("iCloud Mail wants an app-specific password, not your Apple Account's own: make one at account.apple.com under " +
			"Sign-In and Security → App-Specific Passwords. If it still fails, try the user name without @icloud.com.")},
	{name: "Fastmail", domains: []string{"fastmail.com", "fastmail.fm"}, hosts: []string{"fastmail.com"},
		imap: "imap.fastmail.com:993", smtp: "smtp.fastmail.com:465",
		password: i18n.Errorf("Fastmail wants an app password: make one in Fastmail under Settings → Privacy & Security → App passwords, " +
			"with access to mail (IMAP and SMTP).")},
	{name: "Yahoo Mail", domains: []string{"yahoo.com", "ymail.com", "rocketmail.com"}, hosts: []string{"yahoo.com"},
		imap: "imap.mail.yahoo.com:993", smtp: "smtp.mail.yahoo.com:465",
		password: i18n.Errorf("Yahoo Mail wants an app password: make one at https://login.yahoo.com/account/security under Generate and manage app passwords.")},
	{name: "Zoho Mail", domains: []string{"zoho.com", "zohomail.com"}, hosts: []string{"zoho.com", "zoho.eu", "zoho.in"},
		imap: "imap.zoho.com:993", smtp: "smtp.zoho.com:465",
		password: i18n.Errorf("Zoho Mail wants an app password when two-factor authentication is on: make one at https://accounts.zoho.com under " +
			"Security → App Passwords. IMAP access must be on too, in Zoho Mail's Settings → Mail Accounts.")},
}

// providerFor is the provider of addresses at domain, or nil.
func providerFor(domain string) *provider {
	for i, p := range providers {
		if slices.Contains(p.domains, domain) {
			return &providers[i]
		}
	}
	// yahoo.co.uk, yahoo.fr…; Yahoo Japan is another service.
	if strings.HasPrefix(domain, "yahoo.") && domain != "yahoo.co.jp" {
		return &providers[3]
	}
	return nil
}

// providerAt is the provider whose server host is, or nil.
func providerAt(host string) *provider {
	for i, p := range providers {
		for _, h := range p.hosts {
			if host == h || strings.HasSuffix(host, "."+h) {
				return &providers[i]
			}
		}
	}
	return nil
}

// errMicrosoft is why an Outlook.com or Microsoft 365 mailbox can't be
// connected.
var errMicrosoft = i18n.Errorf("Outlook.com and Microsoft 365 no longer let mail apps sign in with a password over IMAP and SMTP: they want a " +
	"sign-in with Microsoft (OAuth), which Swarble's email integration doesn't have yet.")

// isMicrosoftDomain reports addresses of Outlook.com: outlook.com,
// hotmail.co.uk, live.fr, msn.com.
func isMicrosoftDomain(domain string) bool {
	labels := strings.Split(domain, ".")
	if len(labels) < 2 || len(labels) > 3 {
		return false
	}
	switch labels[0] {
	case "outlook", "hotmail", "live", "msn":
	default:
		return false
	}
	for _, l := range labels[1:] {
		if len(l) > 3 {
			return false
		}
	}
	return true
}

// isMicrosoftHost reports the servers of Outlook.com and Microsoft 365.
func isMicrosoftHost(host string) bool {
	for _, h := range []string{"office365.com", "outlook.com", "office.com"} {
		if host == h || strings.HasSuffix(host, "."+h) {
			return true
		}
	}
	return false
}

// domainOf is the domain of an address, lower-cased.
func domainOf(address string) string {
	i := strings.LastIndexByte(address, '@')
	if i < 0 {
		return ""
	}
	return strings.ToLower(address[i+1:])
}

// Servers are the IMAP and SMTP servers of the mailbox at address: imap and
// smtp when given; else its provider's, known by the address's domain
// (Gmail, iCloud Mail, Fastmail, Yahoo, Zoho); else imap.<domain> and
// smtp.<domain>, which many providers use. Outlook.com's addresses have
// none that take a password.
func Servers(address, imap, smtp string) (string, string, error) {
	domain := domainOf(address)
	if domain == "" {
		return "", "", i18n.Errorf("enter the mailbox's email address, like ada@acme.com")
	}
	if imap == "" && isMicrosoftDomain(domain) {
		return "", "", errMicrosoft
	}
	if p := providerFor(domain); p != nil {
		imap, smtp = cmp.Or(imap, p.imap), cmp.Or(smtp, p.smtp)
	}
	return cmp.Or(imap, "imap."+domain), cmp.Or(smtp, "smtp."+domain), nil
}

// NormalizeAddress checks a mailbox's email address: "Ada <ADA@Acme.com>"
// → "ADA@acme.com".
func NormalizeAddress(s string) (string, error) {
	a, err := netmail.ParseAddress(strings.TrimSpace(s))
	if err != nil || len(a.Address) > 254 || domainOf(a.Address) == "" {
		return "", i18n.Errorf("enter the mailbox's email address, like ada@acme.com")
	}
	i := strings.LastIndexByte(a.Address, '@')
	return a.Address[:i] + "@" + domainOf(a.Address), nil
}

// NormalizeUsername checks a user name: usually the whole address, which
// it is when empty.
func NormalizeUsername(s string) (string, error) {
	if len(s) > 254 || strings.ContainsFunc(s, isControl) {
		return "", i18n.Errorf("enter the user name on one line, at most 254 characters")
	}
	return s, nil
}

// googleAppPassword is how Google shows an app password: four groups of
// four letters.
var googleAppPassword = regexp.MustCompile(`^[a-z]{4} [a-z]{4} [a-z]{4} [a-z]{4}$`)

// NormalizePassword checks a password: an app password like "abcd efgh ijkl
// mnop" (Gmail's, whose spaces aren't part of it) or abcd-efgh-ijkl-mnop
// (iCloud's).
func NormalizePassword(s string) (string, error) {
	if len(s) > 1024 || strings.ContainsFunc(s, isControl) {
		return "", i18n.Errorf("the password looks wrong: paste it on one line")
	}
	if googleAppPassword.MatchString(s) {
		s = strings.ReplaceAll(s, " ", "")
	}
	return s, nil
}

// hostPattern is what a server's name looks like.
var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// NormalizeServer checks an IMAP or SMTP server's address: its host, or
// host:port. "imaps://IMAP.Example.com:993/" → "imap.example.com:993".
func NormalizeServer(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	for _, scheme := range []string{"imaps://", "imap://", "smtps://", "smtp://", "ssl://", "tls://"} {
		s = strings.TrimPrefix(s, scheme)
	}
	s = strings.TrimSuffix(s, "/")
	bad := i18n.Errorf("enter the server's name, like imap.example.com, or with its port, like imap.example.com:993")
	host, port := strings.Trim(s, "[]"), ""
	if h, p, err := net.SplitHostPort(s); err == nil {
		host, port = h, p
	}
	if port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return "", bad
		}
	}
	if net.ParseIP(host) == nil && (len(host) > 253 || !hostPattern.MatchString(host)) {
		return "", bad
	}
	if port != "" {
		return net.JoinHostPort(host, port), nil
	}
	if strings.Contains(host, ":") {
		return "[" + host + "]", nil
	}
	return host, nil
}

// NormalizeSend checks the setting that lets agents send mail: "true", or
// empty for drafts only.
func NormalizeSend(s string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "on", "1":
		return "true", nil
	case "", "false", "no", "off", "0":
		return "", nil
	}
	return "", i18n.Errorf("check it, or leave it unchecked for drafts only")
}

func isControl(r rune) bool { return r < 0x20 || r == 0x7f }

// Connecting

// commandTimeout is how long a command to a server may take.
const commandTimeout = 2 * time.Minute

// quiet drops go-imap's logs.
var quiet = log.New(io.Discard, "", 0)

// route is one way to a mail server: the address with its port, and
// whether TLS starts at once (implicit) or after STARTTLS.
type route struct {
	host, addr string
	implicit   bool
}

// routes are the ways to try to reach server, a host or host:port, whose
// ports with implicit TLS and STARTTLS are tlsPort and startPort (993 and
// 143 for IMAP, 465 and 587 for SMTP): without a port, both, implicit TLS
// first; on another port, implicit TLS, else STARTTLS there.
func routes(server, tlsPort, startPort string) []route {
	host, port, err := net.SplitHostPort(server)
	if err != nil {
		host, port = strings.Trim(server, "[]"), ""
	}
	switch port {
	case "":
		return []route{{host, net.JoinHostPort(host, tlsPort), true}, {host, net.JoinHostPort(host, startPort), false}}
	case "993", "465":
		return []route{{host, server, true}}
	case "143", "587", "25":
		return []route{{host, server, false}}
	}
	return []route{{host, server, true}, {host, server, false}}
}

// hostOf is the host of server, a host or host:port.
func hostOf(server string) string {
	if h, _, err := net.SplitHostPort(server); err == nil {
		return h
	}
	return strings.Trim(server, "[]")
}

// isLoopback reports a server on the computer itself, which may go without
// TLS: a bridge like Proton Mail's.
func isLoopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func tlsConfig(host string) *tls.Config {
	// On the computer itself, a bridge's certificate is its own.
	return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12, InsecureSkipVerify: isLoopback(host)}
}

// tryNext reports whether, after err, the next route is worth trying: the
// port isn't open, or no TLS spoke on it.
func tryNext(err error) bool {
	var dns *net.DNSError
	if errors.As(err, &dns) {
		return false
	}
	var op *net.OpError
	var rec tls.RecordHeaderError
	return errors.As(err, &op) && op.Op == "dial" || errors.As(err, &rec)
}

// dial connects to r, with TLS from the start if it is implicit. ctx bounds
// only the dialing.
func (r route) dial(ctx context.Context, d *net.Dialer) (net.Conn, error) {
	conn, err := d.DialContext(ctx, "tcp", r.addr)
	if err != nil {
		return nil, err
	}
	conn.SetDeadline(time.Now().Add(commandTimeout))
	if !r.implicit {
		return conn, nil
	}
	tc := tls.Client(conn, tlsConfig(r.host))
	if err := tc.HandshakeContext(ctx); err != nil {
		conn.Close()
		return nil, err
	}
	return tc, nil
}

// imap connects to the IMAP server on r, in TLS before anything is sent.
func (r route) imap(ctx context.Context, d *net.Dialer) (*client.Client, error) {
	conn, err := r.dial(ctx, d)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	c, err := client.New(conn)
	if err != nil {
		conn.Close()
		return nil, err
	}
	c.ErrorLog, c.Timeout = quiet, commandTimeout
	if r.implicit {
		return c, nil
	}
	ok, err := c.SupportStartTLS()
	switch {
	case err != nil:
		c.Terminate()
		return nil, err
	case ok:
		if err := c.StartTLS(tlsConfig(r.host)); err != nil {
			c.Terminate()
			return nil, err
		}
	case !isLoopback(r.host):
		c.Terminate()
		return nil, i18n.Errorf("the IMAP server %s doesn't offer TLS (STARTTLS) on %s, so swarble won't send the password there: use port 993", r.host, r.addr)
	}
	return c, nil
}

// dialIMAP connects to an IMAP server, trying its routes in turn, and
// returns the one it used, as host:port.
func dialIMAP(ctx context.Context, d *net.Dialer, server string) (*client.Client, string, error) {
	var first error
	for _, r := range routes(server, "993", "143") {
		c, err := r.imap(ctx, d)
		if err == nil {
			return c, r.addr, nil
		}
		first = cmp.Or(first, err)
		if !tryNext(err) || ctx.Err() != nil {
			break
		}
	}
	return nil, "", i18n.Errorf("could not reach the IMAP server %s: %w", server, first)
}

// loginIMAP logs in to c, an IMAP server at host.
func loginIMAP(c *client.Client, host, username, password, address string) error {
	err := c.Login(username, password)
	if err == nil {
		return nil
	}
	select {
	case <-c.LoggedOut():
		return i18n.Errorf("the IMAP server %s closed the connection while logging in: %w", host, err)
	default:
	}
	var ne net.Error
	if errors.As(err, &ne) {
		return i18n.Errorf("the IMAP server %s didn't answer the login: %w", host, err)
	}
	return loginError("IMAP", host, address, err.Error())
}

// loginError is a login the server at host refused, with what it said.
func loginError(protocol, host, address, said string) error {
	help := passwordHelp(host, address)
	if said = strings.TrimSpace(said); said != "" {
		return i18n.Errorf("the %s server %s didn't take the user name and password (%s). %s", protocol, host, said, help)
	}
	return i18n.Errorf("the %s server %s didn't take the user name and password. %s", protocol, host, help)
}

// passwordHelp says what password the mailbox at address, on the server
// at host, wants: a message of i18n's, as a login error says it.
func passwordHelp(host, address string) error {
	if isMicrosoftHost(host) || isMicrosoftDomain(domainOf(address)) {
		return errMicrosoft
	}
	if p := cmp.Or(providerAt(host), providerFor(domainOf(address))); p != nil {
		return p.password
	}
	return i18n.Errorf("Check the user name (usually the whole email address) and the password: many providers want an app password for mail " +
		"apps rather than the account's own; look for app passwords in its security settings.")
}

// smtpConn is a connection to an SMTP server, closed with close.
type smtpConn struct {
	*smtp.Client
	host  string
	close func()
}

// smtp connects to the SMTP server on r, in TLS before anything is sent.
// ctx bounds the whole connection.
func (r route) smtp(ctx context.Context, d *net.Dialer) (*smtpConn, error) {
	conn, err := r.dial(ctx, d)
	if err != nil {
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	closeAll := func() { stop(); conn.Close() }
	c, err := smtp.NewClient(conn, r.host)
	if err != nil {
		closeAll()
		return nil, err
	}
	if !r.implicit {
		ok, _ := c.Extension("STARTTLS")
		switch {
		case ok:
			if err := c.StartTLS(tlsConfig(r.host)); err != nil {
				closeAll()
				return nil, err
			}
		case !isLoopback(r.host):
			closeAll()
			return nil, i18n.Errorf("the SMTP server %s doesn't offer TLS (STARTTLS) on %s, so swarble won't send the password there: use port 465", r.host, r.addr)
		}
	}
	return &smtpConn{Client: c, host: r.host, close: closeAll}, nil
}

// dialSMTP connects to an SMTP server, trying its routes in turn, and
// returns the one it used, as host:port.
func dialSMTP(ctx context.Context, d *net.Dialer, server string) (*smtpConn, string, error) {
	var first error
	for _, r := range routes(server, "465", "587") {
		c, err := r.smtp(ctx, d)
		if err == nil {
			return c, r.addr, nil
		}
		first = cmp.Or(first, err)
		if !tryNext(err) || ctx.Err() != nil {
			break
		}
	}
	return nil, "", i18n.Errorf("could not reach the SMTP server %s: %w", server, first)
}

// login logs in to the SMTP server, with PLAIN or LOGIN.
func (c *smtpConn) login(username, password, address string) error {
	ok, mechs := c.Extension("AUTH")
	if !ok {
		if isLoopback(c.host) {
			return nil
		}
		return i18n.Errorf("the SMTP server %s doesn't offer to log in", c.host)
	}
	var auth smtp.Auth
	switch m := strings.Fields(strings.ToUpper(mechs)); {
	case slices.Contains(m, "PLAIN"):
		auth = smtp.PlainAuth("", username, password, c.host)
	case slices.Contains(m, "LOGIN"):
		auth = &loginAuth{username: username, password: password}
	default:
		return i18n.Errorf("the SMTP server %s offers no way to log in with a password that swarble knows (it offers %s)", c.host, mechs)
	}
	err := c.Auth(auth)
	var te *textproto.Error
	if errors.As(err, &te) && te.Code >= 530 && te.Code < 540 {
		return loginError("SMTP", c.host, address, te.Msg)
	}
	return err
}

// loginAuth is SMTP's LOGIN, for servers without PLAIN.
type loginAuth struct {
	username, password string
	step               int
}

func (a *loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS && !isLoopback(s.Name) {
		return "", nil, i18n.Errorf("unencrypted connection")
	}
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	a.step++
	switch a.step {
	case 1:
		return []byte(a.username), nil
	case 2:
		return []byte(a.password), nil
	}
	return nil, i18n.Errorf("the server asked for more than a user name and password")
}

// Check tests an email integration's values v: it logs in to the IMAP
// server, lists the folders and counts the Inbox's messages and unread
// ones, and, when agents may send, logs in to the SMTP server too, without
// sending anything. It fills in the servers it used. dialer reaches them;
// nil for a default one. What it says is in the language of ctx (see
// i18n.Language).
func Check(ctx context.Context, dialer *net.Dialer, v map[string]string) (connect.Result, error) {
	lang := i18n.Language(ctx)
	if dialer == nil {
		dialer = &net.Dialer{Timeout: 15 * time.Second}
	}
	address := v[FieldAddress]
	imapServer, smtpServer, err := Servers(address, v[FieldIMAP], v[FieldSMTP])
	if err != nil {
		return connect.Result{}, err
	}
	// A server swarble guessed may not be one.
	guessed := func(field, kind string, err error) error {
		if v[field] != "" || providerFor(domainOf(address)) != nil {
			return err
		}
		return i18n.Errorf("%w. swarble guessed that server from the address: enter the %s server your provider's help names", err, kind)
	}
	username := cmp.Or(v[FieldUsername], address)
	c, usedIMAP, err := dialIMAP(ctx, dialer, imapServer)
	if err != nil {
		return connect.Result{}, guessed(FieldIMAP, "IMAP", err)
	}
	stop := context.AfterFunc(ctx, func() { c.Terminate() })
	defer stop()
	defer c.Logout()
	if err := loginIMAP(c, hostOf(usedIMAP), username, v[FieldPassword], address); err != nil {
		return connect.Result{}, err
	}
	if _, err := listFolders(c); err != nil {
		return connect.Result{}, i18n.Errorf("could not list the mailbox's folders: %w", err)
	}
	inbox, err := c.Status("INBOX", []imap.StatusItem{imap.StatusMessages, imap.StatusUnseen})
	if err != nil {
		return connect.Result{}, i18n.Errorf("could not count the messages in the Inbox: %w", err)
	}
	fill := map[string]string{FieldIMAP: usedIMAP}
	can := i18n.Sprintf(lang, "Agents may save drafts, not send.")
	if v[FieldSend] == "true" {
		s, usedSMTP, err := dialSMTP(ctx, dialer, smtpServer)
		if err != nil {
			return connect.Result{}, guessed(FieldSMTP, "SMTP", err)
		}
		defer s.close()
		if err := s.login(username, v[FieldPassword], address); err != nil {
			return connect.Result{}, err
		}
		s.Quit()
		fill[FieldSMTP], can = usedSMTP, i18n.Sprintf(lang, "Agents may save drafts and send email.")
	}
	msg := i18n.Sprintf(lang, "Connected to %s: %s messages in Inbox, %s unread. %s", address, thousands(inbox.Messages), thousands(inbox.Unseen), can)
	if inbox.Messages == 1 {
		msg = i18n.Sprintf(lang, "Connected to %s: 1 message in Inbox, %s unread. %s", address, thousands(inbox.Unseen), can)
	}
	return connect.Result{Message: msg, Fill: fill}, nil
}

// thousands is n with its thousands separated: "1,204".
func thousands(n uint32) string {
	s := strconv.FormatUint(uint64(n), 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// Folders

// The special uses of folders, as list_folders names them.
const (
	useInbox   = "Inbox"
	useSent    = "Sent"
	useDrafts  = "Drafts"
	useArchive = "Archive"
	useJunk    = "Junk"
	useTrash   = "Trash"
	useAll     = "All mail"
	useFlagged = "Flagged"
)

// folder is a folder of the mailbox; in Gmail, labels are folders too.
type folder struct {
	name, delim string
	use         string
	noSelect    bool
}

// last is the last level of its name: "Sent" of "INBOX.Sent".
func (f folder) last() string {
	if f.delim == "" {
		return f.name
	}
	return f.name[strings.LastIndex(f.name, f.delim)+len(f.delim):]
}

// specialUses are the attributes of RFC 6154 that mark what a folder is for.
var specialUses = map[string]string{
	`\sent`: useSent, `\drafts`: useDrafts, `\archive`: useArchive, `\junk`: useJunk, `\trash`: useTrash,
	`\all`: useAll, `\flagged`: useFlagged,
}

// usualNames are the names of folders for a use, for servers that don't
// say what their folders are for.
var usualNames = map[string][]string{
	useSent:    {"sent", "sent messages", "sent items", "sent mail"},
	useDrafts:  {"drafts", "draft"},
	useArchive: {"archive", "archives"},
	useJunk:    {"junk", "spam", "junk e-mail", "junk email", "bulk mail"},
	useTrash:   {"trash", "deleted messages", "deleted items", "bin", "deleted"},
}

// maxFolders is the most folders read of a mailbox.
const maxFolders = 1000

// listFolders lists the mailbox's folders, with what each is for.
func listFolders(c *client.Client) ([]folder, error) {
	ch := make(chan *imap.MailboxInfo, 32)
	done := make(chan error, 1)
	go func() { done <- c.List("", "*", ch) }()
	var out []folder
	for info := range ch {
		if len(out) >= maxFolders {
			continue
		}
		f := folder{name: info.Name, delim: info.Delimiter}
		if strings.EqualFold(info.Name, "INBOX") {
			f.name, f.use = "INBOX", useInbox
		}
		for _, a := range info.Attributes {
			a = strings.ToLower(a)
			if a == `\noselect` || a == `\nonexistent` {
				f.noSelect = true
			}
			if use, ok := specialUses[a]; ok && f.use == "" {
				f.use = use
			}
		}
		out = append(out, f)
	}
	if err := <-done; err != nil {
		return nil, err
	}
	for _, use := range []string{useSent, useDrafts, useArchive, useJunk, useTrash} {
		if slices.ContainsFunc(out, func(f folder) bool { return f.use == use }) {
			continue
		}
		for i, f := range out {
			if f.use == "" && !f.noSelect && (slices.Contains(usualNames[use], strings.ToLower(f.name)) || slices.Contains(usualNames[use], strings.ToLower(f.last()))) {
				out[i].use = use
				break
			}
		}
	}
	return out, nil
}

// Reading messages

// Limits of what is read of a message.
const (
	// maxRead is how much of a message read_message reads: its text comes
	// first, and attachments are listed from its structure.
	maxRead = 1 << 20
	// maxText is the most characters of its text returned.
	maxText = 30000
	// snippetRead is how much of a message's body search_messages reads
	// for its snippet, of maxSnippet characters.
	snippetRead = 8 << 10
	maxSnippet  = 200
)

// parsed is what parseMessage reads of a message: its header and its text.
type parsed struct {
	header mail.Header
	text   string
	// html is true when the text is its HTML's, as plain text.
	html bool
	// cut is true when the text was cut short, or the message was read only
	// in part.
	cut bool
}

// parseMessage reads a message, or the start of one, and finds its text:
// that of its text/plain parts, or else of its text/html ones as plain
// text, up to max characters. Parts with a file name or attached aren't
// its text, as in attachments.
func parseMessage(r io.Reader, max int) (parsed, error) {
	e, err := message.Read(r)
	if e == nil {
		return parsed{}, fmt.Errorf("the message can't be read: %v", err)
	}
	p := parsed{header: mail.Header{Header: e.Header}}
	var plain, htmls []string
	err = e.Walk(func(_ []int, part *message.Entity, _ error) error {
		t, _, _ := part.Header.ContentType()
		if t == "" {
			t = "text/plain"
		}
		if t != "text/plain" && t != "text/html" || isAttached(part.Header) {
			return nil
		}
		b, err := io.ReadAll(io.LimitReader(part.Body, maxRead))
		if err != nil {
			p.cut = true // what was read of it is kept
		}
		if s := strings.ToValidUTF8(string(b), "�"); t == "text/html" {
			htmls = append(htmls, s)
		} else {
			plain = append(plain, s)
		}
		return nil
	})
	if err != nil {
		p.cut = true
	}
	switch {
	case len(plain) > 0:
		p.text = plainText(strings.Join(plain, "\n\n"))
	case len(htmls) > 0:
		p.text, p.html = htmlText(strings.Join(htmls, "\n")), true
	}
	var cut bool
	p.text, cut = clip(p.text, max)
	p.cut = p.cut || cut
	return p, nil
}

// isAttached reports a text part that is a file: attached, or with a name.
func isAttached(h message.Header) bool {
	disp, params, _ := h.ContentDisposition()
	if strings.EqualFold(disp, "attachment") || params["filename"] != "" {
		return true
	}
	_, params, _ = h.ContentType()
	return params["name"] != ""
}

// plainText tidies a text/plain body: LF line ends, no spaces at their
// ends, no more than one empty line in a row.
func plainText(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t\r")
	}
	return tidy(strings.Join(lines, "\n"))
}

// tidy leaves at most one empty line in a row, and none at the start or
// end.
func tidy(s string) string {
	for strings.Contains(s, "\n\n\n") {
		s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
	}
	return strings.Trim(s, "\n")
}

// clip cuts s to max characters, and reports whether it did.
func clip(s string, max int) (string, bool) {
	if utf8.RuneCountInString(s) <= max {
		return s, false
	}
	return string([]rune(s)[:max]), true
}

var (
	hrefPattern = regexp.MustCompile(`(?is)\shref\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s>]+))`)
	spaces      = regexp.MustCompile(`[ \t\r\n\f]+`)
)

// htmlText is an HTML message as plain text: its paragraphs, rows and list
// items on lines of their own, links with their addresses, and no styles,
// scripts or tags.
func htmlText(s string) string {
	var b strings.Builder
	skip := "" // an element whose content isn't text: style, script…
	type link struct {
		href  string
		start int
	}
	var links []link
	for i := 0; i < len(s); {
		if s[i] != '<' {
			j := strings.IndexByte(s[i:], '<')
			if j < 0 {
				j = len(s) - i
			}
			if skip == "" {
				b.WriteString(spaces.ReplaceAllString(s[i:i+j], " "))
			}
			i += j
			continue
		}
		if strings.HasPrefix(s[i:], "<!--") {
			end := strings.Index(s[i+4:], "-->")
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}
		end := tagEnd(s, i)
		if end < 0 {
			break
		}
		tag := s[i+1 : end-1]
		i = end
		closing := strings.HasPrefix(tag, "/")
		name := strings.ToLower(strings.TrimLeft(tag, "/!?"))
		if k := strings.IndexFunc(name, func(r rune) bool { return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9') }); k >= 0 {
			name = name[:k]
		}
		if skip != "" {
			if closing && name == skip {
				skip = ""
			}
			continue
		}
		switch name {
		case "style", "script", "head", "title", "noscript", "template":
			if !closing && !strings.HasSuffix(tag, "/") {
				skip = name
			}
		case "br", "p", "div", "tr", "table", "h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "section", "article",
			"header", "footer", "ul", "ol", "pre", "hr", "dl", "dt", "dd", "center", "form":
			b.WriteString("\n")
		case "li":
			if !closing {
				b.WriteString("\n- ")
			}
		case "td", "th":
			if !closing {
				b.WriteString(" ")
			}
		case "a":
			if !closing {
				href := ""
				if m := hrefPattern.FindStringSubmatch(" " + tag[1:]); m != nil {
					href = strings.TrimSpace(m[1] + m[2] + m[3])
				}
				links = append(links, link{href: href, start: b.Len()})
			} else if len(links) > 0 {
				l := links[len(links)-1]
				links = links[:len(links)-1]
				href := html.UnescapeString(l.href)
				text := strings.TrimSpace(html.UnescapeString(b.String()[l.start:]))
				lower := strings.ToLower(href)
				if text != "" && text != href && strings.TrimPrefix(lower, "mailto:") != strings.ToLower(text) &&
					(strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mailto:")) {
					b.WriteString(" <" + l.href + ">")
				}
			}
		}
	}
	text := strings.ReplaceAll(html.UnescapeString(b.String()), " ", " ")
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(spaces.ReplaceAllString(l, " "))
	}
	return tidy(strings.Join(lines, "\n"))
}

// tagEnd is where the tag that starts at s[i] ends, after its '>', or -1:
// a '>' in a quoted attribute doesn't end it.
func tagEnd(s string, i int) int {
	var quote byte
	for j := i + 1; j < len(s); j++ {
		switch c := s[j]; {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '>':
			return j + 1
		}
	}
	return -1
}

// snippet is the start of a message's text, on one line, without the lines
// it quotes.
func snippet(text string) string {
	var kept []string
	for _, l := range strings.Split(text, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(l), ">") {
			kept = append(kept, l)
		}
	}
	s := strings.TrimSpace(spaces.ReplaceAllString(strings.Join(kept, " "), " "))
	if s, cut := clip(s, maxSnippet); cut {
		return strings.TrimSpace(s) + "…"
	}
	return s
}

// attachment is a part of a message that isn't its text: a file attached,
// a message forwarded as one, or an image of its HTML (inline).
type attachment struct {
	// Index is its place among the message's attachments, from 1.
	Index int    `json:"index"`
	Name  string `json:"name"`
	Type  string `json:"type"`
	// Size is about how many bytes it has.
	Size   int64 `json:"size"`
	Inline bool  `json:"inline,omitempty"`
	// path is its part, as IMAP numbers it, and encoding how it is sent.
	path     []int
	encoding string
	sent     int64
}

// attachments lists the attachments of a message by its structure: every
// part but those of its text (text/plain or text/html, without a file
// name, not attached), as parseMessage finds it.
func attachments(bs *imap.BodyStructure) []attachment {
	if bs == nil {
		return nil
	}
	var out []attachment
	bs.Walk(func(path []int, part *imap.BodyStructure) bool {
		if strings.EqualFold(part.MIMEType, "multipart") {
			return true
		}
		t := strings.ToLower(part.MIMEType + "/" + part.MIMESubType)
		name, disp := partName(part), strings.ToLower(part.Disposition)
		if (t == "text/plain" || t == "text/html") && disp != "attachment" && name == "" {
			return false
		}
		a := attachment{Index: len(out) + 1, Name: name, Type: t, Size: int64(part.Size), Inline: disp == "inline" || disp == "" && part.Id != "",
			path: path, encoding: strings.ToLower(part.Encoding), sent: int64(part.Size)}
		if a.encoding == "base64" {
			a.Size = a.Size * 57 / 78 // 57 bytes a line of 76 characters and CRLF
		}
		if a.Name == "" {
			a.Name = fmt.Sprintf("attachment-%d", a.Index)
			if t == "message/rfc822" {
				a.Name += ".eml"
			} else if exts, _ := mime.ExtensionsByType(t); len(exts) > 0 {
				a.Name += exts[0]
			}
		}
		out = append(out, a)
		return false // a message forwarded is one attachment
	})
	return out
}

// partName is the file name of a part, from its Content-Disposition or
// Content-Type, decoded; or, for a message attached, its subject.
func partName(part *imap.BodyStructure) string {
	if n := param(part.DispositionParams, "filename"); n != "" {
		return n
	}
	if n := param(part.Params, "name"); n != "" {
		return n
	}
	if part.Envelope != nil && strings.TrimSpace(part.Envelope.Subject) != "" {
		return strings.TrimSpace(part.Envelope.Subject) + ".eml"
	}
	return ""
}

// param is the parameter key of a structure's parameters, decoded: given
// plainly (or in RFC 2047's =?…?= words, which go-imap decodes), or as RFC
// 2231's key* with its charset and percent-encoded bytes, in pieces or not.
func param(params map[string]string, key string) string {
	if v := params[key]; v != "" {
		return v
	}
	var b strings.Builder
	b.WriteString("x/x")
	found := false
	for k, v := range params {
		if !strings.HasPrefix(k, key+"*") {
			continue
		}
		found = true
		if strings.HasSuffix(k, "*") {
			fmt.Fprintf(&b, "; %s=%s", k, v)
		} else {
			fmt.Fprintf(&b, "; %s=%q", k, v)
		}
	}
	if !found {
		return ""
	}
	_, decoded, err := mime.ParseMediaType(b.String())
	if err != nil {
		return ""
	}
	return decoded[key]
}

// Writing messages

// outgoing is a message to save as a draft or send.
type outgoing struct {
	From        string
	To, Cc, Bcc []*mail.Address
	Subject     string
	Body        string
	InReplyTo   string
	References  []string
	Date        time.Time
	MessageID   string // without < and >
}

// newMessageID is a Message-ID for a message from the domain of from.
func newMessageID(from string) string {
	b := make([]byte, 12)
	rand.Read(b)
	return fmt.Sprintf("%s.%s@%s", strconv.FormatInt(time.Now().UnixMilli(), 36), hex.EncodeToString(b), cmp.Or(domainOf(from), "swarble.invalid"))
}

// bytes is the message, in plain text: with its Bcc for the copy kept
// (bcc), without it for the one sent.
func (o outgoing) bytes(bcc bool) ([]byte, error) {
	var h mail.Header
	h.SetDate(o.Date)
	h.SetAddressList("From", []*mail.Address{{Address: o.From}})
	h.SetAddressList("To", o.To)
	h.SetAddressList("Cc", o.Cc)
	if bcc {
		h.SetAddressList("Bcc", o.Bcc)
	}
	h.SetSubject(o.Subject)
	h.SetMessageID(o.MessageID)
	if o.InReplyTo != "" {
		h.SetMsgIDList("In-Reply-To", []string{o.InReplyTo})
	}
	h.SetMsgIDList("References", o.References)
	h.SetContentType("text/plain", map[string]string{"charset": "utf-8"})
	var buf bytes.Buffer
	w, err := mail.CreateSingleInlineWriter(&buf, h)
	if err != nil {
		return nil, err
	}
	if _, err := io.WriteString(w, strings.ReplaceAll(o.Body, "\r\n", "\n")); err != nil {
		return nil, err
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// recipients are the addresses the message goes to.
func (o outgoing) recipients() []string {
	var out []string
	for _, list := range [][]*mail.Address{o.To, o.Cc, o.Bcc} {
		for _, a := range list {
			if !slices.Contains(out, a.Address) {
				out = append(out, a.Address)
			}
		}
	}
	return out
}

// maxQuote is the most characters of a message a reply quotes.
const maxQuote = 20000

// reply makes o a reply to the message p, from the mailbox self: to its
// Reply-To or sender (or, for one self sent, to whom it went) unless o is
// to someone, about "Re: " its subject unless o has one, in its thread,
// and with it quoted under o's body.
func (o *outgoing) reply(p parsed, self string) {
	h := p.header
	if len(o.To) == 0 {
		to, _ := h.AddressList("Reply-To")
		if len(to) == 0 {
			to, _ = h.AddressList("From")
		}
		if len(to) == 1 && strings.EqualFold(to[0].Address, self) {
			to, _ = h.AddressList("To")
		}
		o.To = to
	}
	subject, _ := h.Subject()
	if o.Subject == "" {
		o.Subject = subject
		if l := strings.ToLower(subject); !strings.HasPrefix(l, "re:") && !strings.HasPrefix(l, "re ") {
			o.Subject = "Re: " + subject
		}
	}
	if id, _ := h.MessageID(); id != "" {
		refs, _ := h.MsgIDList("References")
		if len(refs) == 0 {
			refs, _ = h.MsgIDList("In-Reply-To")
		}
		o.InReplyTo, o.References = id, append(slices.Clone(refs[max(len(refs)-19, 0):]), id)
	}
	who := "someone"
	if from, _ := h.AddressList("From"); len(from) > 0 {
		who = addressText(from[0])
	}
	wrote := who + " wrote:"
	if date, err := h.Date(); err == nil && !date.IsZero() {
		wrote = "On " + date.Format("Mon, 2 Jan 2006 at 15:04") + ", " + wrote
	}
	text, _ := clip(p.text, maxQuote)
	var q strings.Builder
	for _, l := range strings.Split(text, "\n") {
		if l == "" || strings.HasPrefix(l, ">") {
			q.WriteString(">" + l + "\n")
		} else {
			q.WriteString("> " + l + "\n")
		}
	}
	o.Body = strings.TrimRight(o.Body, "\n") + "\n\n" + wrote + "\n" + q.String()
}

// addressText is an address as people read it: "Ada Lovelace
// <ada@acme.com>", or "ada@acme.com".
func addressText(a *mail.Address) string {
	if a.Name == "" {
		return a.Address
	}
	return a.Name + " <" + a.Address + ">"
}
