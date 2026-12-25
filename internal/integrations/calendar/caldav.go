package calendar

import (
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/swarble/swarble/internal/i18n"
)

// caldav reaches the calendars of one account on a CalDAV server (RFC
// 4791), such as iCloud's.
type caldav struct {
	server             *url.URL
	username, password string
	// only are the names of the calendars agents work on; none for every
	// one.
	only []string
	hc   *http.Client

	mu  sync.Mutex
	all []Calendar // the account's calendars, found once
}

func newCalDAV(server, username, password string, only []string, hc *http.Client) (*caldav, error) {
	u, err := url.Parse(server)
	if err != nil {
		return nil, err
	}
	if u.Path == "" {
		u.Path = "/"
	}
	// do follows redirects itself, so that the password goes only where it
	// may.
	client := *hc
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &caldav{server: u, username: username, password: password, only: only, hc: &client}, nil
}

func (c *caldav) Account() string { return c.username }
func (c *caldav) Where() string   { return c.server.Host }

// trusted reports whether the password may go to u: the server's own host,
// or another of its domain (iCloud keeps calendars on hosts like
// p52-caldav.icloud.com), over https unless the server is on this computer.
func (c *caldav) trusted(u *url.URL) bool {
	host, server := u.Hostname(), c.server.Hostname()
	if u.Scheme != "https" && (u.Scheme != c.server.Scheme || host != server) {
		return false
	}
	if host == server {
		return true
	}
	if net.ParseIP(server) != nil {
		return false
	}
	parent := server
	if labels := strings.Split(server, "."); len(labels) > 2 {
		parent = strings.Join(labels[1:], ".")
	}
	return strings.HasSuffix(host, "."+parent)
}

// What a connection test asks a calendar server (see Available): the
// errors about its answers are written for people too, each in a sentence
// of its own (see statusError and unreadable).
const (
	askAccount   = "find the account"
	askHome      = "find the account's calendars"
	askCalendars = "list the account's calendars"
)

// statusError is an answer of the server that isn't what was asked for.
type statusError struct {
	host   string
	status int
	what   string // what was asked: "read the calendar Home"
}

// Error is the error in English, as agents read it.
func (e *statusError) Error() string { return e.said().Error() }

// said is the error as people read it (see toPeople): a message of
// i18n's, said in their language, for a rejected password and for what a
// connection test asks; in English for what only agents ask.
func (e *statusError) said() error {
	refused, missing := e.status == http.StatusForbidden, e.status == http.StatusNotFound || e.status == http.StatusGone
	answered := http.StatusText(e.status)
	switch {
	case e.status == http.StatusUnauthorized:
		return i18n.Errorf("The calendar server %s rejected the user name or password. For iCloud, the user name is the Apple Account's email and the password an "+
			"app-specific password, not the Apple Account's own: check them in Swarble's Settings → Integrations.", e.host)
	case e.status == http.StatusPreconditionFailed:
		return errors.New("The event changed meanwhile: read it again with get_event, then change it.")

	case e.what == askAccount && refused:
		return i18n.Errorf("The calendar server %s refused to find the account: the account may not.", e.host)
	case e.what == askAccount && missing:
		return i18n.Errorf("The calendar server %s couldn't find the account: it isn't there.", e.host)
	case e.what == askAccount:
		return i18n.Errorf("The calendar server %s answered %d %s when asked to find the account.", e.host, e.status, answered)
	case e.what == askHome && refused:
		return i18n.Errorf("The calendar server %s refused to find the account's calendars: the account may not.", e.host)
	case e.what == askHome && missing:
		return i18n.Errorf("The calendar server %s couldn't find the account's calendars: it isn't there.", e.host)
	case e.what == askHome:
		return i18n.Errorf("The calendar server %s answered %d %s when asked to find the account's calendars.", e.host, e.status, answered)
	case e.what == askCalendars && refused:
		return i18n.Errorf("The calendar server %s refused to list the account's calendars: the account may not.", e.host)
	case e.what == askCalendars && missing:
		return i18n.Errorf("The calendar server %s couldn't list the account's calendars: it isn't there.", e.host)
	case e.what == askCalendars:
		return i18n.Errorf("The calendar server %s answered %d %s when asked to list the account's calendars.", e.host, e.status, answered)

	case refused:
		return fmt.Errorf("The calendar server %s refused to %s: the account may not.", e.host, e.what)
	case missing:
		return fmt.Errorf("The calendar server %s couldn't %s: it isn't there.", e.host, e.what)
	}
	return fmt.Errorf("The calendar server %s answered %d %s when asked to %s.", e.host, e.status, answered, e.what)
}

// unreadable is the error of an answer of the server at host, when asked
// what, that can't be read (err): a message of i18n's for what a
// connection test asks, as statusError's.
func unreadable(host, what string, err error) error {
	switch what {
	case askAccount:
		return i18n.Errorf("the calendar server %s's answer, when asked to find the account, can't be read: %v", host, err)
	case askHome:
		return i18n.Errorf("the calendar server %s's answer, when asked to find the account's calendars, can't be read: %v", host, err)
	case askCalendars:
		return i18n.Errorf("the calendar server %s's answer, when asked to list the account's calendars, can't be read: %v", host, err)
	}
	return fmt.Errorf("the calendar server %s's answer, when asked to %s, can't be read: %v", host, what, err)
}

// do sends a request with the account's password, following redirects, and
// returns the answer with its body read.
func (c *caldav) do(ctx context.Context, method string, u *url.URL, header map[string]string, body string) (*http.Response, []byte, error) {
	for range 5 {
		if !c.trusted(u) {
			return nil, nil, i18n.Errorf("the calendar server %s sent swarble to %s, which isn't one of its own addresses, so swarble didn't follow", c.server.Host, u.Host)
		}
		var rd io.Reader
		if body != "" {
			rd = strings.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, u.String(), rd)
		if err != nil {
			return nil, nil, err
		}
		req.SetBasicAuth(c.username, c.password)
		req.Header.Set("User-Agent", "swarble")
		for k, v := range header {
			req.Header.Set(k, v)
		}
		res, err := c.hc.Do(req)
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return nil, nil, i18n.Errorf("could not reach the calendar server %s: %w", u.Host, err)
		}
		raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
		res.Body.Close()
		if err != nil {
			return nil, nil, i18n.Errorf("could not read the calendar server %s's answer: %w", u.Host, err)
		}
		switch res.StatusCode {
		case http.StatusMovedPermanently, http.StatusFound, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect:
			next, err := res.Location()
			if err != nil {
				return nil, nil, i18n.Errorf("the calendar server %s answered %d without saying where to", u.Host, res.StatusCode)
			}
			u = next
			continue
		}
		return res, raw, nil
	}
	return nil, nil, i18n.Errorf("the calendar server %s redirected too many times", c.server.Host)
}

const davHeader = `<?xml version="1.0" encoding="utf-8"?>`

type multistatus struct {
	Responses []davResponse `xml:"DAV: response"`
}

type davResponse struct {
	Href      string `xml:"DAV: href"`
	Propstats []struct {
		Prop   davProp `xml:"DAV: prop"`
		Status string  `xml:"DAV: status"`
	} `xml:"DAV: propstat"`
}

type davHref struct {
	Href string `xml:"DAV: href"`
}

type davProp struct {
	CurrentUserPrincipal *davHref `xml:"DAV: current-user-principal"`
	CalendarHomeSet      *davHref `xml:"urn:ietf:params:xml:ns:caldav calendar-home-set"`
	ResourceType         *struct {
		Calendar *struct{} `xml:"urn:ietf:params:xml:ns:caldav calendar"`
	} `xml:"DAV: resourcetype"`
	DisplayName string `xml:"DAV: displayname"`
	Description string `xml:"urn:ietf:params:xml:ns:caldav calendar-description"`
	TimeZone    string `xml:"urn:ietf:params:xml:ns:caldav calendar-timezone"`
	Components  *struct {
		Comps []davComp `xml:"urn:ietf:params:xml:ns:caldav comp"`
	} `xml:"urn:ietf:params:xml:ns:caldav supported-calendar-component-set"`
	Privileges *struct {
		Privileges []davPrivilege `xml:"DAV: privilege"`
	} `xml:"DAV: current-user-privilege-set"`
	ETag string `xml:"DAV: getetag"`
	Data string `xml:"urn:ietf:params:xml:ns:caldav calendar-data"`
}

type davComp struct {
	Name string `xml:"name,attr"`
}

type davPrivilege struct {
	Write        *struct{} `xml:"DAV: write"`
	WriteContent *struct{} `xml:"DAV: write-content"`
	Bind         *struct{} `xml:"DAV: bind"`
	All          *struct{} `xml:"DAV: all"`
}

// writes reports whether the privilege lets the account add or change
// events.
func (p davPrivilege) writes() bool {
	return p.Write != nil || p.WriteContent != nil || p.Bind != nil || p.All != nil
}

// prop is what the server found of the properties asked for: its first
// propstat with status 200.
func (r davResponse) prop() (davProp, bool) {
	for _, ps := range r.Propstats {
		if strings.Contains(ps.Status, " 200") {
			return ps.Prop, true
		}
	}
	return davProp{}, false
}

// query sends a PROPFIND or REPORT and reads the multistatus answer. base
// is where the answer came from, which its hrefs are relative to.
func (c *caldav) query(ctx context.Context, method string, u *url.URL, depth, body, what string) (rs []davResponse, base *url.URL, err error) {
	res, raw, err := c.do(ctx, method, u, map[string]string{"Depth": depth, "Content-Type": "application/xml; charset=utf-8"}, davHeader+body)
	if err != nil {
		return nil, nil, err
	}
	if res.StatusCode != http.StatusMultiStatus {
		return nil, nil, &statusError{host: res.Request.URL.Host, status: res.StatusCode, what: what}
	}
	var ms multistatus
	if err := xml.Unmarshal(raw, &ms); err != nil {
		return nil, nil, unreadable(res.Request.URL.Host, what, err)
	}
	return ms.Responses, res.Request.URL, nil
}

func (c *caldav) propfind(ctx context.Context, u *url.URL, depth, props, what string) ([]davResponse, *url.URL, error) {
	body := `<d:propfind xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop>` + props + `</d:prop></d:propfind>`
	return c.query(ctx, "PROPFIND", u, depth, body, what)
}

// resolve is the URL of href, relative to base.
func resolve(base *url.URL, href string) (*url.URL, error) {
	ref, err := url.Parse(strings.TrimSpace(href))
	if err != nil {
		return nil, err
	}
	return base.ResolveReference(ref), nil
}

// home finds the account's calendar home: from the server's address (or
// its /.well-known/caldav) to the account's principal, and from there to
// where its calendars are.
func (c *caldav) home(ctx context.Context) (*url.URL, error) {
	var principal *url.URL
	var problem error
	for _, start := range []string{c.server.String(), c.server.ResolveReference(&url.URL{Path: "/.well-known/caldav"}).String()} {
		u, _ := url.Parse(start)
		rs, base, err := c.propfind(ctx, u, "0", `<d:current-user-principal/>`, askAccount)
		if se := (*statusError)(nil); errors.As(err, &se) && se.status == http.StatusUnauthorized {
			return nil, err
		}
		if err != nil {
			problem = cmp.Or(problem, err)
			continue
		}
		for _, r := range rs {
			if p, ok := r.prop(); ok && p.CurrentUserPrincipal != nil && strings.TrimSpace(p.CurrentUserPrincipal.Href) != "" {
				principal, err = resolve(base, p.CurrentUserPrincipal.Href)
				if err != nil {
					return nil, err
				}
				break
			}
		}
		if principal != nil {
			break
		}
	}
	if principal == nil {
		if problem != nil {
			return nil, problem
		}
		// The address may be the calendars' home itself.
		return c.server, nil
	}
	rs, base, err := c.propfind(ctx, principal, "0", `<c:calendar-home-set/>`, askHome)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if p, ok := r.prop(); ok && p.CalendarHomeSet != nil && strings.TrimSpace(p.CalendarHomeSet.Href) != "" {
			return resolve(base, p.CalendarHomeSet.Href)
		}
	}
	return principal, nil
}

// discover finds the account's calendars of events, once.
func (c *caldav) discover(ctx context.Context) ([]Calendar, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.all != nil {
		return c.all, nil
	}
	home, err := c.home(ctx)
	if err != nil {
		return nil, err
	}
	props := `<d:resourcetype/><d:displayname/><c:calendar-description/><c:calendar-timezone/><c:supported-calendar-component-set/><d:current-user-privilege-set/>`
	rs, base, err := c.propfind(ctx, home, "1", props, askCalendars)
	if err != nil {
		return nil, err
	}
	cals := []Calendar{}
	for _, r := range rs {
		p, ok := r.prop()
		if !ok || p.ResourceType == nil || p.ResourceType.Calendar == nil {
			continue
		}
		if p.Components != nil && len(p.Components.Comps) > 0 &&
			!slices.ContainsFunc(p.Components.Comps, func(comp davComp) bool { return strings.EqualFold(comp.Name, "VEVENT") }) {
			continue // reminders, not events
		}
		u, err := resolve(base, r.Href)
		if err != nil {
			continue
		}
		if !strings.HasSuffix(u.Path, "/") {
			u.Path += "/"
		}
		cal := Calendar{ID: u.Path, Name: cmp.Or(strings.TrimSpace(p.DisplayName), path.Base(u.Path)), Description: strings.TrimSpace(p.Description), url: u}
		if p.Privileges != nil {
			cal.ReadOnly = !slices.ContainsFunc(p.Privileges.Privileges, davPrivilege.writes)
		}
		if tz := zoneOf(p.TimeZone); tz != nil {
			cal.TimeZone, cal.loc = tz.String(), tz
		} else if name := localZone(); name != "" {
			cal.TimeZone = name
		}
		cals = append(cals, cal)
	}
	c.all = cals
	return cals, nil
}

// zoneOf is the zone of a calendar-timezone property: a VCALENDAR with
// the VTIMEZONE of the zone.
func zoneOf(data string) *time.Location {
	if strings.TrimSpace(data) == "" {
		return nil
	}
	vcal, err := parseICal(data)
	if err != nil {
		return nil
	}
	for _, tz := range vcal.children {
		if p := tz.prop("TZID"); tz.name == "VTIMEZONE" && p != nil {
			return loadZone(p.value)
		}
	}
	return nil
}

func (c *caldav) Available(ctx context.Context) ([]Calendar, []string, error) {
	all, err := c.discover(ctx)
	if err != nil {
		return nil, nil, toPeople(err)
	}
	var missing []string
	for _, name := range c.only {
		if !slices.ContainsFunc(all, func(cal Calendar) bool { return strings.EqualFold(cal.Name, name) }) {
			missing = append(missing, name)
		}
	}
	return all, missing, nil
}

func (c *caldav) Calendars(ctx context.Context) ([]Calendar, error) {
	all, err := c.discover(ctx)
	if err != nil || len(c.only) == 0 {
		return all, err
	}
	out := []Calendar{}
	for _, cal := range all {
		if slices.ContainsFunc(c.only, func(name string) bool { return strings.EqualFold(cal.Name, name) }) {
			out = append(out, cal)
		}
	}
	if len(out) == 0 {
		names := make([]string, 0, len(all))
		for _, cal := range all {
			names = append(names, cal.Name)
		}
		return nil, fmt.Errorf("the account has none of the calendars this integration may work on (%s), only %s. "+
			"Ask the user to fix the calendars in Swarble's Settings → Integrations.", strings.Join(c.only, ", "), strings.Join(names, ", "))
	}
	return out, nil
}

// calendarQuery asks for the events of a time range, each occurrence of a
// recurring one on its own (expand), which servers that can't leave as
// the series.
const calendarQuery = `<c:calendar-query xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav"><d:prop><d:getetag/>` +
	`<c:calendar-data><c:expand start="%[1]s" end="%[2]s"/></c:calendar-data></d:prop><c:filter><c:comp-filter name="VCALENDAR">` +
	`<c:comp-filter name="VEVENT"><c:time-range start="%[1]s" end="%[2]s"/></c:comp-filter></c:comp-filter></c:filter></c:calendar-query>`

func (c *caldav) Events(ctx context.Context, cal Calendar, q Query) ([]Event, error) {
	body := fmt.Sprintf(calendarQuery, q.From.UTC().Format(icalUTC), q.To.UTC().Format(icalUTC))
	rs, base, err := c.query(ctx, "REPORT", cal.url, "1", body, "list the events of "+cal.Name)
	if err != nil {
		return nil, err
	}
	var out []Event
	for _, r := range rs {
		p, ok := r.prop()
		if !ok || p.Data == "" {
			continue
		}
		u, err := resolve(base, r.Href)
		if err != nil {
			continue
		}
		vcal, err := parseICal(p.Data)
		if err != nil {
			continue // one the server keeps broken isn't a reason to show none
		}
		for _, ev := range vcal.children {
			if ev.name != "VEVENT" {
				continue
			}
			e, err := eventFrom(ev, cal, u.Path)
			if err != nil || len(e.Recurrence) == 0 && !e.overlaps(q.From, q.To, cal.zone()) || !e.matches(q.Text) {
				continue
			}
			out = append(out, e)
		}
	}
	sortEvents(out, cal.zone())
	if q.Max > 0 && len(out) > q.Max {
		out = out[:q.Max]
	}
	return out, nil
}

// eventFrom is the event a VEVENT of the resource at href describes.
func eventFrom(ev *component, cal Calendar, href string) (Event, error) {
	start, end, zone, err := span(ev, cal.zone())
	if err != nil {
		return Event{}, err
	}
	e := Event{ID: href, Calendar: cal.ID, Title: ev.text("SUMMARY"), Location: ev.text("LOCATION"), Description: ev.text("DESCRIPTION"),
		Status: strings.ToLower(ev.text("STATUS")), TimeZone: cmp.Or(zone, cal.TimeZone)}
	if start.AllDay {
		e.TimeZone = ""
	}
	if rid := ev.prop("RECURRENCE-ID"); rid != nil {
		t, _, err := readTime(rid, cal.zone())
		if err != nil {
			return Event{}, err
		}
		e.ID, e.Series = href+"#"+occurrenceKey(t), href
	} else {
		for _, p := range ev.props {
			if p.name == "RRULE" || p.name == "RDATE" {
				e.Recurrence = append(e.Recurrence, p.name+":"+p.value)
			}
		}
	}
	if p := ev.prop("ORGANIZER"); p != nil {
		e.Organizer = cmp.Or(mailto(p.value), p.param("CN"))
	}
	for _, p := range ev.props {
		if p.name == "ATTENDEE" {
			e.Attendees = append(e.Attendees, Attendee{Email: mailto(p.value), Name: p.param("CN"), Response: strings.ToLower(p.param("PARTSTAT"))})
		}
	}
	e.setTimes(start, end)
	return e, nil
}

// mailto is the address of a mailto: URI.
func mailto(v string) string {
	if len(v) > 7 && strings.EqualFold(v[:7], "mailto:") {
		return v[7:]
	}
	return ""
}

// occurrenceKey names an occurrence of a recurring event in its ID: when it
// was due to start, in UTC, or its date.
func occurrenceKey(t Time) string {
	if t.AllDay {
		return t.Format(icalDate)
	}
	return t.UTC().Format(icalUTC)
}

// overlaps reports whether the event is on between from and to; an
// all-day one, on its days in zone.
func (e Event) overlaps(from, to time.Time, zone *time.Location) bool {
	start, end := e.start.at(zone), e.end.at(zone)
	if !end.After(start) {
		return !start.Before(from) && start.Before(to)
	}
	return start.Before(to) && end.After(from)
}

// at is the moment t starts: a date's midnight in zone.
func (t Time) at(zone *time.Location) time.Time {
	if t.AllDay {
		return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, zone)
	}
	return t.Time
}

// matches reports whether the event has text in its title, place or notes.
func (e Event) matches(text string) bool {
	text = strings.ToLower(strings.TrimSpace(text))
	return text == "" || strings.Contains(strings.ToLower(e.Title+"\n"+e.Location+"\n"+e.Description), text)
}

func sortEvents(events []Event, zone *time.Location) {
	slices.SortStableFunc(events, func(a, b Event) int { return a.start.at(zone).Compare(b.start.at(zone)) })
}

// eventURL is where the event with ID id (its path, without the
// occurrence) is: in the calendar, or it isn't one of its events.
func (c *caldav) eventURL(cal Calendar, id string) (*url.URL, error) {
	ref, err := url.Parse(strings.TrimSpace(id))
	clean := ""
	if err == nil {
		clean = path.Clean("/" + ref.Path)
	}
	if err != nil || ref.Host != "" && ref.Host != cal.url.Host || !strings.HasPrefix(clean, cal.url.Path) || len(clean) <= len(cal.url.Path) {
		return nil, fmt.Errorf("%q isn't the id of an event of the calendar %s: use the id search_events gives", id, cal.Name)
	}
	return cal.url.ResolveReference(&url.URL{Path: clean}), nil
}

// get reads the resource of an event: its calendar data and its ETag.
func (c *caldav) get(ctx context.Context, cal Calendar, id string) (vcal *component, u *url.URL, etag string, err error) {
	u, err = c.eventURL(cal, id)
	if err != nil {
		return nil, nil, "", err
	}
	res, raw, err := c.do(ctx, http.MethodGet, u, map[string]string{"Accept": "text/calendar"}, "")
	if err != nil {
		return nil, nil, "", err
	}
	if res.StatusCode == http.StatusNotFound || res.StatusCode == http.StatusGone {
		return nil, nil, "", fmt.Errorf("there is no event %s in the calendar %s", id, cal.Name)
	}
	if res.StatusCode != http.StatusOK {
		return nil, nil, "", &statusError{host: u.Host, status: res.StatusCode, what: "read the event " + id}
	}
	vcal, err = parseICal(string(raw))
	if err != nil {
		return nil, nil, "", err
	}
	return vcal, u, res.Header.Get("ETag"), nil
}

// parts are the event's series (or only VEVENT) and the occurrences it
// changes.
func parts(vcal *component) (master *component, occurrences []*component) {
	for _, ev := range vcal.children {
		switch {
		case ev.name != "VEVENT":
		case ev.prop("RECURRENCE-ID") != nil:
			occurrences = append(occurrences, ev)
		case master == nil:
			master = ev
		}
	}
	return master, occurrences
}

// occurrence finds the VEVENT of the occurrence key among occurrences, or
// nil.
func occurrence(occurrences []*component, key string, zone *time.Location) *component {
	for _, ev := range occurrences {
		if t, _, err := readTime(ev.prop("RECURRENCE-ID"), zone); err == nil && occurrenceKey(t) == key {
			return ev
		}
	}
	return nil
}

// parseOccurrenceKey reads when an occurrence was due to start.
func parseOccurrenceKey(key string, zone *time.Location) (Time, error) {
	if len(key) == len(icalDate) {
		t, err := time.ParseInLocation(icalDate, key, time.UTC)
		return Time{Time: t, AllDay: true}, err
	}
	t, err := time.Parse(icalUTC, key)
	return Time{Time: t.In(zone)}, err
}

// newOccurrence is a VEVENT for one occurrence of the series master, due
// at key, that changes it: the series' properties with that occurrence's
// times.
func newOccurrence(master *component, key string, zone *time.Location) (*component, error) {
	due, err := parseOccurrenceKey(key, zone)
	if err != nil {
		return nil, fmt.Errorf("%q isn't an occurrence: use the id search_events gives", key)
	}
	start, end, _, err := span(master, zone)
	if err != nil {
		return nil, err
	}
	occ := master.clone()
	for _, name := range []string{"RRULE", "RDATE", "EXDATE", "EXRULE", "DTSTART", "DTEND", "DURATION", "RECURRENCE-ID"} {
		occ.remove(name, 0)
	}
	like := master.prop("DTSTART")
	occ.props = append(occ.props,
		timePropLike("RECURRENCE-ID", like, due.Time, zone),
		timePropLike("DTSTART", like, due.Time, zone),
		timePropLike("DTEND", like, due.Add(end.Sub(start.Time)), zone))
	return occ, nil
}

func (c *caldav) Event(ctx context.Context, cal Calendar, id string) (Event, error) {
	href, key, _ := strings.Cut(id, "#")
	vcal, u, _, err := c.get(ctx, cal, href)
	if err != nil {
		return Event{}, err
	}
	master, occurrences := parts(vcal)
	if key == "" {
		if master == nil && len(occurrences) > 0 {
			master = occurrences[0]
		}
		if master == nil {
			return Event{}, fmt.Errorf("%s isn't an event", id)
		}
		return eventFrom(master, cal, u.Path)
	}
	if ev := occurrence(occurrences, key, cal.zone()); ev != nil {
		return eventFrom(ev, cal, u.Path)
	}
	if master == nil {
		return Event{}, fmt.Errorf("there is no occurrence %s of the event %s", key, href)
	}
	occ, err := newOccurrence(master, key, cal.zone())
	if err != nil {
		return Event{}, err
	}
	return eventFrom(occ, cal, u.Path)
}

// apply sets what c changes on the VEVENT ev.
func apply(ev *component, c Change) {
	if c.Title != nil {
		ev.setText("SUMMARY", *c.Title)
	}
	if c.Location != nil {
		ev.setText("LOCATION", *c.Location)
	}
	if c.Description != nil {
		ev.setText("DESCRIPTION", *c.Description)
	}
	if c.Start != nil {
		ev.set(timeProp("DTSTART", *c.Start))
	}
	if c.End != nil {
		ev.remove("DURATION", 0)
		ev.set(timeProp("DTEND", *c.End))
	}
}

// put writes an event's resource: a new one (etag "*"), or over the one
// read with etag ("" when the server gave none).
func (c *caldav) put(ctx context.Context, u *url.URL, vcal *component, etag string) error {
	header := map[string]string{"Content-Type": "text/calendar; charset=utf-8"}
	switch etag {
	case "*":
		header["If-None-Match"] = "*"
	case "":
	default:
		header["If-Match"] = etag
	}
	data := vcal.String()
	if len(data) > maxEventSize {
		return errors.New("the event is too big")
	}
	res, _, err := c.do(ctx, http.MethodPut, u, header, data)
	if err != nil {
		return err
	}
	if res.StatusCode != http.StatusCreated && res.StatusCode != http.StatusNoContent && res.StatusCode != http.StatusOK {
		what := "change the event"
		if etag == "*" {
			what = "add the event"
		}
		return &statusError{host: u.Host, status: res.StatusCode, what: what}
	}
	return nil
}

func (c *caldav) Create(ctx context.Context, cal Calendar, ch Change) (Event, error) {
	uid := uuid.NewString()
	now := time.Now().UTC().Format(icalUTC)
	ev := &component{name: "VEVENT", props: []*property{
		{name: "UID", value: uid}, {name: "DTSTAMP", value: now}, {name: "CREATED", value: now}, {name: "LAST-MODIFIED", value: now}, {name: "SEQUENCE", value: "0"},
	}}
	apply(ev, ch)
	vcal := &component{name: "VCALENDAR", props: []*property{{name: "VERSION", value: "2.0"}, {name: "PRODID", value: icalProdID}, {name: "CALSCALE", value: "GREGORIAN"}},
		children: []*component{ev}}
	u := cal.url.ResolveReference(&url.URL{Path: uid + ".ics"})
	if err := c.put(ctx, u, vcal, "*"); err != nil {
		return Event{}, err
	}
	return eventFrom(ev, cal, u.Path)
}

func (c *caldav) Update(ctx context.Context, cal Calendar, id string, ch Change) (Event, error) {
	href, key, _ := strings.Cut(id, "#")
	vcal, u, etag, err := c.get(ctx, cal, href)
	if err != nil {
		return Event{}, err
	}
	master, occurrences := parts(vcal)
	target := master
	if key != "" {
		if target = occurrence(occurrences, key, cal.zone()); target == nil {
			if master == nil {
				return Event{}, fmt.Errorf("there is no occurrence %s of the event %s", key, href)
			}
			if target, err = newOccurrence(master, key, cal.zone()); err != nil {
				return Event{}, err
			}
			vcal.children = append(vcal.children, target)
		}
	} else if target == nil {
		return Event{}, fmt.Errorf("%s isn't an event", id)
	} else if (ch.Start != nil || ch.End != nil) && (target.prop("RRULE") != nil || target.prop("RDATE") != nil) {
		return Event{}, errSeriesTimes
	}
	apply(target, ch)
	seq, _ := strconv.Atoi(target.text("SEQUENCE"))
	now := time.Now().UTC().Format(icalUTC)
	target.set(&property{name: "SEQUENCE", value: strconv.Itoa(seq + 1)})
	target.set(&property{name: "LAST-MODIFIED", value: now})
	target.set(&property{name: "DTSTAMP", value: now})
	if err := c.put(ctx, u, vcal, etag); err != nil {
		return Event{}, err
	}
	return eventFrom(target, cal, u.Path)
}

// errSeriesTimes refuses to move a whole recurring series.
var errSeriesTimes = errors.New("this is a recurring series: to move one occurrence, use that occurrence's id, which search_events lists. " +
	"These tools don't change the times of a whole series; ask the user to do that in their calendar app")
