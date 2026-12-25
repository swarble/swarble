// Package calendar reads and changes calendars: Google Calendar, through a
// Google Cloud service account the calendars are shared with, and iCloud's
// or any other CalDAV server's, with a user name and an app-specific
// password. It backs the two calendar integrations: Swarble uses it to test
// their settings, and serves its MCP server (NewServer) to the agents that
// use one, which find and read events, and add and change them. Nothing in
// it deletes an event or invites anyone.
//
// The errors people read, those of the checks of the settings (NormalizeKey,
// ParseCalendarIDs…), of New and of Backend.Available, which a connection
// test runs, are messages of i18n's, said in their language (see i18n.Text);
// what the tools tell agents is in English.
package calendar

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/mail"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/swarble/swarble/internal/i18n"
)

// The kinds of calendar integrations.
const (
	Google = "google_calendar"
	CalDAV = "caldav"
)

// Keys of the integrations' values.
const (
	// FieldKey is a Google Cloud service account's JSON key, and
	// FieldAccount its email, which the calendars are shared with.
	FieldKey     = "service_account_key"
	FieldAccount = "account"
	// FieldServer, FieldUsername and FieldPassword reach a CalDAV server:
	// iCloud's when the server is empty.
	FieldServer   = "server"
	FieldUsername = "username"
	FieldPassword = "password"
	// FieldCalendars are the calendars agents work on, and reach only:
	// Google calendar IDs (one at least, since a service account can't
	// list the calendars shared with it), or CalDAV calendar names (none
	// for every calendar of the account).
	FieldCalendars = "calendars"
)

// ICloud is iCloud's CalDAV server, which a CalDAV integration without a
// server reaches.
const ICloud = "https://caldav.icloud.com"

// Calendar is a calendar agents can reach.
type Calendar struct {
	// ID is a Google calendar's ID, or a CalDAV calendar's path.
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	// TimeZone is the zone its times are shown in, by its IANA name.
	TimeZone string `json:"time_zone,omitempty"`
	// ReadOnly says the account can't add or change events on it.
	ReadOnly bool `json:"read_only,omitempty"`

	url *url.URL       // CalDAV: its collection
	loc *time.Location // TimeZone's, or this computer's
}

// zone is where the calendar's times are shown, and times without a zone
// are meant.
func (c Calendar) zone() *time.Location {
	if c.loc != nil {
		return c.loc
	}
	return time.Local
}

// Event is an event of a calendar, as the tools return it.
type Event struct {
	// ID is what get_event and update_event take: Google's ID, or the
	// event's path on a CalDAV server, with #<RECURRENCE-ID> for one
	// occurrence of a recurring event.
	ID string `json:"id"`
	// Calendar is the ID of its calendar.
	Calendar string `json:"calendar"`
	Title    string `json:"title"`
	// Start and End are RFC 3339 times, or dates (2026-10-21) for an
	// all-day event, whose End is the day after its last.
	Start    string `json:"start"`
	End      string `json:"end"`
	AllDay   bool   `json:"all_day,omitempty"`
	TimeZone string `json:"time_zone,omitempty"`
	Location string `json:"location,omitempty"`
	// Description is its notes.
	Description string `json:"description,omitempty"`
	// Status is confirmed, tentative or cancelled.
	Status string `json:"status,omitempty"`
	// Recurrence are the rules of a recurring series (RRULE:…); each
	// occurrence of one has its own ID, and Series, the series' ID.
	Recurrence []string   `json:"recurrence,omitempty"`
	Series     string     `json:"series,omitempty"`
	Organizer  string     `json:"organizer,omitempty"`
	Attendees  []Attendee `json:"attendees,omitempty"`
	// Link opens it in the calendar's web app (Google Calendar).
	Link string `json:"link,omitempty"`

	start, end Time
}

// Attendee is someone invited to an event.
type Attendee struct {
	Email string `json:"email,omitempty"`
	Name  string `json:"name,omitempty"`
	// Response is accepted, declined, tentative or needs-action.
	Response string `json:"response,omitempty"`
}

// Time is when an event starts or ends: a moment, or for an all-day event
// a date (at midnight UTC).
type Time struct {
	time.Time
	AllDay bool
}

// String is the time as the tools write it: RFC 3339, or a date.
func (t Time) String() string {
	if t.AllDay {
		return t.Format(time.DateOnly)
	}
	return t.Format(time.RFC3339)
}

// setTimes fills the event's start and end, and their text.
func (e *Event) setTimes(start, end Time) {
	e.start, e.end = start, end
	e.Start, e.End, e.AllDay = start.String(), end.String(), start.AllDay
}

// Query is what to look for in a calendar: the events from From to To,
// with Text in them if it isn't empty, at most Max of them.
type Query struct {
	From, To time.Time
	Text     string
	Max      int
}

// Change is what to set on an event: the fields that aren't nil.
type Change struct {
	Title, Location, Description *string
	Start, End                   *Time
	// Zone is the zone the times were meant in, which Google Calendar
	// keeps with the event.
	Zone *time.Location
}

// Backend is a calendar service, as one integration reaches it.
type Backend interface {
	// Account is who it acts as: a service account's email, a user name.
	Account() string
	// Where names the service for people: "Google Calendar",
	// "caldav.icloud.com".
	Where() string
	// Available lists the calendars to pick from when connecting: every
	// calendar of a CalDAV account, a Google integration's own (a service
	// account can't list the calendars shared with it). Missing are the
	// integration's calendars it didn't find. Its errors are written for
	// people (see toPeople).
	Available(ctx context.Context) (cals []Calendar, missing []string, err error)
	// Calendars are the calendars agents work on: the integration's, or
	// every one when it names none.
	Calendars(ctx context.Context) ([]Calendar, error)
	Events(ctx context.Context, cal Calendar, q Query) ([]Event, error)
	Event(ctx context.Context, cal Calendar, id string) (Event, error)
	Create(ctx context.Context, cal Calendar, c Change) (Event, error)
	Update(ctx context.Context, cal Calendar, id string, c Change) (Event, error)
}

// New is the calendar service of an integration of kind with values v,
// reached with hc (nil for a default client).
func New(kind string, v map[string]string, hc *http.Client) (Backend, error) {
	if hc == nil {
		hc = &http.Client{Timeout: time.Minute}
	}
	switch kind {
	case Google:
		ids, err := ParseCalendarIDs(v[FieldCalendars])
		if err != nil {
			return nil, err
		}
		return newGoogle(v[FieldKey], list(ids), hc, googleTokenURL, googleAPI)
	case CalDAV:
		server := ICloud
		if v[FieldServer] != "" {
			s, err := NormalizeServer(v[FieldServer])
			if err != nil {
				return nil, err
			}
			server = s
		}
		names, err := ParseNames(v[FieldCalendars])
		if err != nil {
			return nil, err
		}
		if v[FieldUsername] == "" || v[FieldPassword] == "" {
			return nil, i18n.Errorf("a CalDAV calendar needs a user name and a password")
		}
		return newCalDAV(server, v[FieldUsername], v[FieldPassword], list(names), hc)
	}
	return nil, fmt.Errorf("%q is not a kind of calendar", kind)
}

// toPeople is err as people read it, in their language (see i18n.Text):
// for an error answer of a calendar server, the message of i18n's that
// says it.
func toPeople(err error) error {
	switch e := err.(type) {
	case *statusError:
		return e.said()
	case *googleError:
		return e.said()
	}
	return err
}

// list splits a comma-separated list.
func list(s string) []string {
	var out []string
	for _, item := range strings.Split(s, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

// serviceAccountKey is what swarble reads of a service account's JSON key.
type serviceAccountKey struct {
	Type        string `json:"type"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
}

// NormalizeKey checks a Google Cloud service account's JSON key, pasted or
// read from its file, and returns it compacted to one line.
func NormalizeKey(s string) (string, error) {
	s = strings.TrimSpace(s)
	var k serviceAccountKey
	if len(s) > 16<<10 || json.Unmarshal([]byte(s), &k) != nil {
		return "", i18n.Errorf("paste the whole JSON key file of the service account, from { to }")
	}
	switch {
	case k.Type != "service_account":
		return "", i18n.Errorf("this isn't a service account's key: make one under the service account's Keys, as JSON")
	case k.ClientEmail == "" || !strings.Contains(k.PrivateKey, "PRIVATE KEY"):
		return "", i18n.Errorf("the key has no client_email or private_key: paste the whole file")
	}
	var b bytes.Buffer
	if err := json.Compact(&b, []byte(s)); err != nil {
		return "", err
	}
	return b.String(), nil
}

// KeyAccount is the email of the service account a JSON key belongs to, or
// "".
func KeyAccount(key string) string {
	var k serviceAccountKey
	json.Unmarshal([]byte(key), &k)
	return k.ClientEmail
}

// NormalizeAccount checks a service account's email.
func NormalizeAccount(s string) (string, error) {
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 {
		return "", i18n.Errorf("enter the service account's email, like swarble@project.iam.gserviceaccount.com")
	}
	return s, nil
}

// ParseCalendarIDs reads Google calendar IDs, separated by commas or
// spaces, and returns them separated by commas: "you@gmail.com,
// abc123@group.calendar.google.com".
func ParseCalendarIDs(s string) (string, error) {
	var ids []string
	for _, id := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' || r == '\n' || r == '\t' }) {
		local, domain, ok := strings.Cut(id, "@")
		if !ok || local == "" || domain == "" || strings.ContainsAny(domain, "@/?#") || len(id) > 254 {
			return "", i18n.Errorf("%q is not a calendar ID: it's your Gmail address for your main calendar, "+
				"or one like abc123@group.calendar.google.com from a calendar's settings", id)
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return strings.Join(ids, ", "), nil
}

// NormalizeServer checks a CalDAV server's address and returns it as a
// URL: "caldav.icloud.com" → "https://caldav.icloud.com". It is https, or
// http for a server on the computer itself.
func NormalizeServer(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	switch {
	case err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" || u.Fragment != "" || u.RawQuery != "" || len(s) > 2048:
		return "", i18n.Errorf("enter the server's address, like caldav.icloud.com or https://dav.example.com/caldav")
	case u.User != nil:
		return "", i18n.Errorf("put the user name and password in their own fields, not in the address")
	case u.Scheme == "http" && !isLocalhost(u.Hostname()):
		return "", i18n.Errorf("use https: only a server on the computer itself (localhost) may use http")
	}
	u.Host = strings.ToLower(u.Host)
	if u.Path == "/" {
		u.Path = ""
	}
	return u.String(), nil
}

func isLocalhost(host string) bool {
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

// NormalizeUsername checks a CalDAV user name: for iCloud, the Apple
// Account's email.
func NormalizeUsername(s string) (string, error) {
	if len(s) > 254 || strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", i18n.Errorf("enter the user name on one line, at most 254 characters")
	}
	return s, nil
}

// NormalizePassword checks a CalDAV password: for iCloud, an app-specific
// password like abcd-efgh-ijkl-mnop.
func NormalizePassword(s string) (string, error) {
	if len(s) > 1024 || strings.ContainsFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return "", i18n.Errorf("the password looks wrong: paste it on one line")
	}
	return s, nil
}

// ParseNames reads calendar names separated by commas and returns them
// separated by commas, once each: "Home, Work".
func ParseNames(s string) (string, error) {
	var names []string
	for _, n := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '\n' }) {
		n = strings.Join(strings.Fields(n), " ")
		if n == "" {
			continue
		}
		if utf8.RuneCountInString(n) > 100 {
			return "", i18n.Errorf("%.20q… is too long for a calendar name", n)
		}
		if !slices.ContainsFunc(names, func(o string) bool { return strings.EqualFold(o, n) }) {
			names = append(names, n)
		}
	}
	return strings.Join(names, ", "), nil
}

// HostName names a CalDAV server after its host, for an integration added
// without a name: caldav.icloud.com → "iCloud", dav.fastmail.com →
// "Fastmail".
func HostName(server string) string {
	if server == "" {
		return "iCloud"
	}
	u, err := url.Parse(server)
	if err != nil {
		return "CalDAV"
	}
	host := u.Hostname()
	if host == "icloud.com" || strings.HasSuffix(host, ".icloud.com") {
		return "iCloud"
	}
	labels := strings.Split(host, ".")
	for _, l := range labels[:max(len(labels)-1, 1)] {
		if l != "" && l != "caldav" && l != "dav" && l != "cal" && l != "calendar" && l != "www" {
			return strings.ToUpper(l[:1]) + l[1:]
		}
	}
	return "CalDAV"
}
