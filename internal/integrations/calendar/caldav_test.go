package calendar

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	davUser     = "ada@icloud.com"
	davPassword = "abcd-efgh-ijkl-mnop"
	homePath    = "/123/calendars/home/"
)

// standupICal is a weekly event, as the server keeps it, and
// standupExpanded its occurrences, as it lists them when asked to expand.
const standupICal = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:standup\r\nDTSTART;TZID=Europe/Istanbul:20261019T090000\r\n" +
	"DTEND;TZID=Europe/Istanbul:20261019T091500\r\nRRULE:FREQ=WEEKLY;BYDAY=MO\r\nSUMMARY:Standup\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

func standupExpanded() string {
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\n")
	for _, day := range []string{"20261019", "20261026", "20261102"} {
		fmt.Fprintf(&b, "BEGIN:VEVENT\r\nUID:standup\r\nRECURRENCE-ID:%[1]sT060000Z\r\nDTSTART:%[1]sT060000Z\r\nDTEND:%[1]sT061500Z\r\nSUMMARY:Standup\r\nEND:VEVENT\r\n", day)
	}
	return b.String() + "END:VCALENDAR\r\n"
}

const tripICal = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:trip\r\nDTSTART;VALUE=DATE:20261023\r\nDTEND;VALUE=DATE:20261026\r\n" +
	"SUMMARY:Trip to İzmir\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

const oldICal = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nBEGIN:VEVENT\r\nUID:old\r\nDTSTART:20251021T120000Z\r\nDTEND:20251021T130000Z\r\n" +
	"SUMMARY:Last year\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"

// fakeDAV is a CalDAV server like iCloud's: the account's principal, its
// calendars' home, and the events of its calendar Home, which it keeps
// with ETags.
type fakeDAV struct {
	*httptest.Server
	mu sync.Mutex
	// expand says whether it lists each occurrence of a recurring event.
	expand  bool
	events  map[string]string // path → iCalendar
	etags   map[string]int
	puts    []http.Header
	reports []string
}

func newFakeDAV(t *testing.T) *fakeDAV {
	f := &fakeDAV{expand: true, events: map[string]string{
		homePath + "lunch.ics": sampleICal, homePath + "standup.ics": standupICal, homePath + "trip.ics": tripICal, homePath + "old.ics": oldICal,
	}, etags: map[string]int{}}
	for p := range f.events {
		f.etags[p] = 1
	}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	return f
}

func davEntry(href, props string) string {
	return "<d:response><d:href>" + href + "</d:href><d:propstat><d:prop>" + props + "</d:prop><d:status>HTTP/1.1 200 OK</d:status></d:propstat>" +
		"<d:propstat><d:prop><d:getcontenttype/></d:prop><d:status>HTTP/1.1 404 Not Found</d:status></d:propstat></d:response>"
}

func escapeXML(s string) string {
	var b strings.Builder
	xml.EscapeText(&b, []byte(s))
	return b.String()
}

func (f *fakeDAV) serve(w http.ResponseWriter, r *http.Request) {
	if u, p, ok := r.BasicAuth(); !ok || u != davUser || p != davPassword {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	multi := func(responses ...string) {
		w.Header().Set("Content-Type", "application/xml; charset=utf-8")
		w.WriteHeader(http.StatusMultiStatus)
		io.WriteString(w, `<?xml version="1.0"?><d:multistatus xmlns:d="DAV:" xmlns:c="urn:ietf:params:xml:ns:caldav">`+strings.Join(responses, "")+`</d:multistatus>`)
	}
	switch {
	case r.URL.Path == "/start":
		http.Redirect(w, r, "/", http.StatusPermanentRedirect)
	case r.Method == "PROPFIND" && r.URL.Path == "/" && strings.Contains(string(body), "current-user-principal"):
		multi(davEntry("/", "<d:current-user-principal><d:href>/123/principal/</d:href></d:current-user-principal>"))
	case r.Method == "PROPFIND" && r.URL.Path == "/123/principal/":
		// The home is elsewhere on iCloud; here, an absolute URL to the same host.
		multi(davEntry("/123/principal/", "<c:calendar-home-set><d:href>"+f.URL+"/123/calendars/</d:href></c:calendar-home-set>"))
	case r.Method == "PROPFIND" && r.URL.Path == "/123/calendars/" && r.Header.Get("Depth") == "1":
		tz := escapeXML("BEGIN:VCALENDAR\r\nBEGIN:VTIMEZONE\r\nTZID:Europe/Istanbul\r\nEND:VTIMEZONE\r\nEND:VCALENDAR\r\n")
		write := "<d:current-user-privilege-set><d:privilege><d:read/></d:privilege><d:privilege><d:write/></d:privilege></d:current-user-privilege-set>"
		read := "<d:current-user-privilege-set><d:privilege><d:read/></d:privilege></d:current-user-privilege-set>"
		multi(
			davEntry("/123/calendars/", "<d:resourcetype><d:collection/></d:resourcetype>"),
			davEntry(homePath, "<d:resourcetype><d:collection/><c:calendar/></d:resourcetype><d:displayname>Home</d:displayname>"+
				"<c:calendar-timezone>"+tz+"</c:calendar-timezone><c:supported-calendar-component-set><c:comp name=\"VEVENT\"/><c:comp name=\"VTODO\"/>"+
				"</c:supported-calendar-component-set>"+write),
			davEntry("/123/calendars/tasks/", "<d:resourcetype><d:collection/><c:calendar/></d:resourcetype><d:displayname>Reminders</d:displayname>"+
				"<c:supported-calendar-component-set><c:comp name=\"VTODO\"/></c:supported-calendar-component-set>"+write),
			davEntry("/123/calendars/shared", "<d:resourcetype><d:collection/><c:calendar/></d:resourcetype><d:displayname>Family</d:displayname>"+
				"<c:calendar-description>Shared with us</c:calendar-description>"+read),
		)
	case r.Method == "REPORT" && r.URL.Path == homePath:
		f.reports = append(f.reports, string(body))
		var rs []string
		for p, data := range f.events {
			if p == homePath+"standup.ics" && f.expand {
				data = standupExpanded()
			}
			rs = append(rs, davEntry(p, `<d:getetag>"`+strconv.Itoa(f.etags[p])+`"</d:getetag><c:calendar-data>`+escapeXML(data)+`</c:calendar-data>`))
		}
		multi(rs...)
	case r.Method == "REPORT" && r.URL.Path == "/123/calendars/shared/":
		multi()
	case r.Method == http.MethodGet:
		data, ok := f.events[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("ETag", `"`+strconv.Itoa(f.etags[r.URL.Path])+`"`)
		io.WriteString(w, data)
	case r.Method == http.MethodPut && strings.HasPrefix(r.URL.Path, homePath):
		f.puts = append(f.puts, r.Header.Clone())
		_, exists := f.events[r.URL.Path]
		if r.Header.Get("If-None-Match") == "*" && exists || r.Header.Get("If-Match") != "" && r.Header.Get("If-Match") != `"`+strconv.Itoa(f.etags[r.URL.Path])+`"` {
			w.WriteHeader(http.StatusPreconditionFailed)
			return
		}
		if _, err := parseICal(string(body)); err != nil || r.Header.Get("Content-Type") != "text/calendar; charset=utf-8" {
			http.Error(w, "bad calendar data", http.StatusBadRequest)
			return
		}
		f.events[r.URL.Path] = string(body)
		f.etags[r.URL.Path]++
		if exists {
			w.WriteHeader(http.StatusNoContent)
		} else {
			w.WriteHeader(http.StatusCreated)
		}
	case r.Method == http.MethodPut:
		w.WriteHeader(http.StatusForbidden)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func testCalDAV(t *testing.T, f *fakeDAV, server, only string) Backend {
	t.Helper()
	b, err := New(CalDAV, map[string]string{FieldServer: server, FieldUsername: davUser, FieldPassword: davPassword, FieldCalendars: only}, f.Client())
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestCalDAVCalendars(t *testing.T) {
	f := newFakeDAV(t)
	ctx := context.Background()
	b := testCalDAV(t, f, f.URL+"/start", "")
	if b.Account() != davUser || b.Where() != strings.TrimPrefix(f.URL, "http://") {
		t.Errorf("account, where = %q, %q", b.Account(), b.Where())
	}
	cals, err := b.Calendars(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cals) != 2 || cals[0].ID != homePath || cals[0].Name != "Home" || cals[0].TimeZone != "Europe/Istanbul" || cals[0].ReadOnly ||
		cals[1].ID != "/123/calendars/shared/" || cals[1].Name != "Family" || cals[1].Description != "Shared with us" || !cals[1].ReadOnly {
		t.Errorf("calendars = %+v", cals)
	}

	only := testCalDAV(t, f, f.URL, "home, Nope")
	all, missing, err := only.Available(ctx)
	if err != nil || len(all) != 2 || !slices.Equal(missing, []string{"Nope"}) {
		t.Errorf("available = %v, %v, %v", all, missing, err)
	}
	if cals, err := only.Calendars(ctx); err != nil || len(cals) != 1 || cals[0].Name != "Home" {
		t.Errorf("limited calendars = %v, %v", cals, err)
	}
	if _, err := testCalDAV(t, f, f.URL, "Nope").Calendars(ctx); err == nil || !strings.Contains(err.Error(), "only Home, Family") {
		t.Errorf("none of its calendars: %v", err)
	}

	wrong, _ := New(CalDAV, map[string]string{FieldServer: f.URL, FieldUsername: davUser, FieldPassword: "nope"}, f.Client())
	if _, err := wrong.Calendars(ctx); err == nil || !strings.Contains(err.Error(), "app-specific password") {
		t.Errorf("a wrong password: %v", err)
	}
}

func TestCalDAVTrusted(t *testing.T) {
	c, _ := newCalDAV("https://caldav.icloud.com", "u", "p", nil, http.DefaultClient)
	local, _ := newCalDAV("http://127.0.0.1:8008", "u", "p", nil, http.DefaultClient)
	for raw, want := range map[string]bool{
		"https://caldav.icloud.com/123/": true, "https://p52-caldav.icloud.com:443/123/calendars/": true, "http://p52-caldav.icloud.com/": false,
		"https://evil.example/": false, "https://icloud.com.evil.example/": false,
	} {
		u, _ := url.Parse(raw)
		if got := c.trusted(u); got != want {
			t.Errorf("trusted(%s) = %v", raw, got)
		}
	}
	for raw, want := range map[string]bool{"http://127.0.0.1:8008/x": true, "http://10.0.0.1/": false, "https://10.0.0.1/": false} {
		u, _ := url.Parse(raw)
		if got := local.trusted(u); got != want {
			t.Errorf("local trusted(%s) = %v", raw, got)
		}
	}
}

func TestCalDAVEvents(t *testing.T) {
	f := newFakeDAV(t)
	ctx := context.Background()
	b := testCalDAV(t, f, f.URL, "")
	cals, _ := b.Calendars(ctx)
	home := cals[0]
	istanbul := home.zone()
	from, to := time.Date(2026, 10, 19, 0, 0, 0, 0, istanbul), time.Date(2026, 10, 26, 0, 0, 0, 0, istanbul)

	events, err := b.Events(ctx, home, Query{From: from, To: to})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range events {
		got = append(got, e.Title+" "+e.Start+" "+e.End)
	}
	want := []string{"Standup 2026-10-19T09:00:00+03:00 2026-10-19T09:15:00+03:00", "Lunch with Ana, Bo 2026-10-21T15:00:00+03:00 2026-10-21T16:00:00+03:00",
		"Trip to İzmir 2026-10-23 2026-10-26"}
	if !slices.Equal(got, want) {
		t.Errorf("events = %q, want %q", got, want)
	}
	if s := events[0]; s.ID != homePath+"standup.ics#20261019T060000Z" || s.Series != homePath+"standup.ics" || s.Recurrence != nil || s.TimeZone != "Europe/Istanbul" {
		t.Errorf("occurrence = %+v", s)
	}
	if l := events[1]; l.ID != homePath+"lunch.ics" || l.Calendar != homePath || l.Location != "Café" || l.Description != "Bring the\nnotes; all of them" ||
		len(l.Attendees) != 1 || l.Attendees[0] != (Attendee{Email: "ana@example.com", Name: "Ana, B", Response: "accepted"}) {
		t.Errorf("lunch = %+v", l)
	}
	if trip := events[2]; !trip.AllDay || trip.TimeZone != "" {
		t.Errorf("trip = %+v", trip)
	}
	if r := f.reports[0]; !strings.Contains(r, `<c:expand start="20261018T210000Z" end="20261025T210000Z"/>`) ||
		!strings.Contains(r, `<c:time-range start="20261018T210000Z" end="20261025T210000Z"/>`) {
		t.Errorf("report = %s", r)
	}
	if found, _ := b.Events(ctx, home, Query{From: from, To: to, Text: "ANA"}); len(found) != 1 || found[0].Title != "Lunch with Ana, Bo" {
		t.Errorf("found = %v", found)
	}
	if two, _ := b.Events(ctx, home, Query{From: from, To: to, Max: 2}); len(two) != 2 {
		t.Errorf("at most two = %v", two)
	}

	// A server that doesn't expand lists the series.
	f.expand = false
	events, _ = b.Events(ctx, home, Query{From: from, To: to})
	if s := events[0]; s.ID != homePath+"standup.ics" || !slices.Equal(s.Recurrence, []string{"RRULE:FREQ=WEEKLY;BYDAY=MO"}) || s.Series != "" {
		t.Errorf("series = %+v", s)
	}

	// One event, one occurrence.
	if e, err := b.Event(ctx, home, homePath+"lunch.ics"); err != nil || e.Title != "Lunch with Ana, Bo" {
		t.Errorf("event = %+v, %v", e, err)
	}
	if e, err := b.Event(ctx, home, homePath+"standup.ics#20261026T060000Z"); err != nil || e.Start != "2026-10-26T09:00:00+03:00" ||
		e.End != "2026-10-26T09:15:00+03:00" || e.Series != homePath+"standup.ics" || e.Recurrence != nil {
		t.Errorf("occurrence = %+v, %v", e, err)
	}
	for _, bad := range []string{"/123/calendars/shared/x.ics", homePath, "/elsewhere.ics", homePath + "../shared/x.ics", "https://evil.example" + homePath + "x.ics"} {
		if _, err := b.Event(ctx, home, bad); err == nil || !strings.Contains(err.Error(), "isn't the id of an event") {
			t.Errorf("Event(%q) = %v", bad, err)
		}
	}
	if _, err := b.Event(ctx, home, homePath+"gone.ics"); err == nil || !strings.Contains(err.Error(), "there is no event") {
		t.Errorf("a missing event: %v", err)
	}
}

func TestCalDAVChanges(t *testing.T) {
	f := newFakeDAV(t)
	ctx := context.Background()
	b := testCalDAV(t, f, f.URL, "")
	cals, _ := b.Calendars(ctx)
	home := cals[0]
	str := func(s string) *string { return &s }
	at := func(s string) *Time {
		tm, _ := time.Parse(time.RFC3339, s)
		return &Time{Time: tm}
	}

	// A new event.
	e, err := b.Create(ctx, home, Change{Title: str("Dentist"), Location: str("Moda, Kadıköy"), Start: at("2026-10-22T10:00:00+03:00"), End: at("2026-10-22T11:00:00+03:00")})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(e.ID, homePath) || !strings.HasSuffix(e.ID, ".ics") || e.Title != "Dentist" || e.Start != "2026-10-22T10:00:00+03:00" {
		t.Errorf("created = %+v", e)
	}
	if h := f.puts[0]; h.Get("If-None-Match") != "*" {
		t.Errorf("create headers = %v", h)
	}
	stored := f.events[e.ID]
	for _, want := range []string{"SUMMARY:Dentist\r\n", "LOCATION:Moda\\, Kadıköy\r\n", "DTSTART:20261022T070000Z\r\n", "DTEND:20261022T080000Z\r\n", "UID:", "PRODID:-//swarble"} {
		if !strings.Contains(stored, want) {
			t.Errorf("stored %q, want %q in it", stored, want)
		}
	}

	// Changing one keeps what it didn't change.
	e, err = b.Update(ctx, home, homePath+"lunch.ics", Change{Title: str("Lunch with Ana"), Description: str(""), Start: at("2026-10-21T13:00:00+03:00"),
		End: at("2026-10-21T14:00:00+03:00")})
	if err != nil {
		t.Fatal(err)
	}
	if e.Title != "Lunch with Ana" || e.Description != "" || e.Location != "Café" || e.Start != "2026-10-21T13:00:00+03:00" {
		t.Errorf("updated = %+v", e)
	}
	if h := f.puts[1]; h.Get("If-Match") != `"1"` {
		t.Errorf("update headers = %v", h)
	}
	stored = f.events[homePath+"lunch.ics"]
	for _, want := range []string{"SUMMARY:Lunch with Ana\r\n", "X-APPLE-TRAVEL-ADVISORY:keep me\r\n", "BEGIN:VALARM", "DTSTART:20261021T100000Z\r\n", "SEQUENCE:1\r\n"} {
		if !strings.Contains(stored, want) {
			t.Errorf("stored %q, want %q in it", stored, want)
		}
	}
	if strings.Contains(stored, "DESCRIPTION") {
		t.Errorf("the cleared notes are still there: %q", stored)
	}

	// One occurrence of a recurring event changes on its own.
	e, err = b.Update(ctx, home, homePath+"standup.ics#20261026T060000Z", Change{Start: at("2026-10-26T10:00:00+03:00"), End: at("2026-10-26T10:15:00+03:00")})
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != homePath+"standup.ics#20261026T060000Z" || e.Start != "2026-10-26T10:00:00+03:00" || e.Series != homePath+"standup.ics" {
		t.Errorf("moved occurrence = %+v", e)
	}
	stored = f.events[homePath+"standup.ics"]
	vcal, _ := parseICal(stored)
	master, occurrences := parts(vcal)
	if master.prop("RRULE") == nil || len(occurrences) != 1 || occurrences[0].prop("RECURRENCE-ID").line() != "RECURRENCE-ID;TZID=Europe/Istanbul:20261026T090000" ||
		occurrences[0].prop("DTSTART").value != "20261026T070000Z" || occurrences[0].text("SUMMARY") != "Standup" || occurrences[0].prop("RRULE") != nil {
		t.Errorf("stored series = %q", stored)
	}
	// Changed again, the same occurrence is changed.
	if _, err := b.Update(ctx, home, homePath+"standup.ics#20261026T060000Z", Change{Title: str("Standup, later")}); err != nil {
		t.Fatal(err)
	}
	vcal, _ = parseICal(f.events[homePath+"standup.ics"])
	if _, occurrences := parts(vcal); len(occurrences) != 1 || occurrences[0].text("SUMMARY") != "Standup, later" || occurrences[0].prop("DTSTART").value != "20261026T070000Z" {
		t.Errorf("changed again = %q", f.events[homePath+"standup.ics"])
	}

	// A whole series keeps its times; its title may change.
	if _, err := b.Update(ctx, home, homePath+"standup.ics", Change{Start: at("2026-10-19T10:00:00+03:00"), End: at("2026-10-19T10:15:00+03:00")}); err != errSeriesTimes {
		t.Errorf("moving a series: %v", err)
	}
	if e, err := b.Update(ctx, home, homePath+"standup.ics", Change{Title: str("Daily standup")}); err != nil || e.Title != "Daily standup" || len(e.Recurrence) != 1 {
		t.Errorf("renamed series = %+v, %v", e, err)
	}

	// Someone else changed it meanwhile.
	if err := (&statusError{status: http.StatusPreconditionFailed}).Error(); !strings.Contains(err, "read it again with get_event") {
		t.Errorf("412 = %q", err)
	}
	if _, err := b.Create(ctx, cals[1], Change{Title: str("x"), Start: at("2026-10-22T10:00:00+03:00"), End: at("2026-10-22T11:00:00+03:00")}); err == nil ||
		!strings.Contains(err.Error(), "refused to add the event") {
		t.Errorf("adding to a calendar it may not: %v", err)
	}
}
