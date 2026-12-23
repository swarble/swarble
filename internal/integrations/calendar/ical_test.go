package calendar

import (
	"strings"
	"testing"
	"time"
)

const sampleICal = "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Apple Inc.//iCloud//EN\r\nBEGIN:VTIMEZONE\r\nTZID:Europe/Istanbul\r\nEND:VTIMEZONE\r\n" +
	"BEGIN:VEVENT\r\nUID:abc\r\nDTSTART;TZID=Europe/Istanbul:20261021T150000\r\nDTEND;TZID=Europe/Istanbul:20261021T160000\r\n" +
	"SUMMARY:Lunch with Ana\\, Bo\r\nDESCRIPTION:Bring the\\nnotes\\; all of them\r\nLOCATION:Café\r\nX-APPLE-TRAVEL-ADVISORY:keep me\r\n" +
	"ATTENDEE;CN=\"Ana, B\";PARTSTAT=ACCEPTED:mailto:ana@example.com\r\nBEGIN:VALARM\r\nTRIGGER:-PT15M\r\nACTION:DISPLAY\r\nEND:VALARM\r\n" +
	"END:VEVENT\r\nEND:VCALENDAR\r\n"

func TestParseICal(t *testing.T) {
	folded := strings.Replace(sampleICal, "SUMMARY:Lunch with Ana", "SUMMARY:Lunch \r\n with Ana", 1)
	vcal, err := parseICal(folded)
	if err != nil {
		t.Fatal(err)
	}
	if len(vcal.children) != 2 || vcal.children[1].name != "VEVENT" {
		t.Fatalf("children = %v", vcal.children)
	}
	ev := vcal.children[1]
	if ev.text("SUMMARY") != "Lunch with Ana, Bo" || ev.text("DESCRIPTION") != "Bring the\nnotes; all of them" || ev.text("LOCATION") != "Café" {
		t.Errorf("text = %q, %q, %q", ev.text("SUMMARY"), ev.text("DESCRIPTION"), ev.text("LOCATION"))
	}
	if a := ev.prop("ATTENDEE"); a.param("CN") != "Ana, B" || a.param("PARTSTAT") != "ACCEPTED" || a.value != "mailto:ana@example.com" {
		t.Errorf("attendee = %+v", a)
	}
	// Written back, it is what it was, with what was changed.
	ev.setText("SUMMARY", "Lunch; then coffee")
	out := vcal.String()
	for _, want := range []string{"SUMMARY:Lunch\\; then coffee\r\n", "X-APPLE-TRAVEL-ADVISORY:keep me\r\n", "ATTENDEE;CN=\"Ana, B\";PARTSTAT=ACCEPTED:mailto:ana@example.com\r\n",
		"BEGIN:VALARM\r\nTRIGGER:-PT15M\r\n", "DTSTART;TZID=Europe/Istanbul:20261021T150000\r\n"} {
		if !strings.Contains(out, want) {
			t.Errorf("written = %q, want %q in it", out, want)
		}
	}
	again, err := parseICal(out)
	if err != nil || again.children[1].text("SUMMARY") != "Lunch; then coffee" {
		t.Errorf("read again = %v, %v", again, err)
	}

	for _, bad := range []string{"", "BEGIN:VEVENT\r\nEND:VEVENT\r\n", "BEGIN:VCALENDAR\r\nBEGIN:VEVENT\r\nEND:VCALENDAR\r\n", "SUMMARY:x\r\n",
		"BEGIN:VCALENDAR\r\nno colon\r\nEND:VCALENDAR\r\n"} {
		if _, err := parseICal(bad); err == nil {
			t.Errorf("parseICal(%q) worked", bad)
		}
	}
}

func TestFolding(t *testing.T) {
	long := strings.Repeat("ü", 100) // two octets each
	c := &component{name: "VEVENT", props: []*property{{name: "SUMMARY", value: long}}}
	out := c.String()
	for _, line := range strings.Split(strings.TrimSuffix(out, "\r\n"), "\r\n") {
		if len(line) > 75 {
			t.Errorf("line of %d octets: %q", len(line), line)
		}
	}
	vcal, err := parseICal("BEGIN:VCALENDAR\r\n" + out + "END:VCALENDAR\r\n")
	if err != nil || vcal.children[0].text("SUMMARY") != long {
		t.Errorf("unfolded = %v, %v", vcal, err)
	}
}

func TestTimes(t *testing.T) {
	istanbul, _ := time.LoadLocation("Europe/Istanbul")
	ny, _ := time.LoadLocation("America/New_York")
	for _, tc := range []struct {
		line, want, zone string
		allDay           bool
	}{
		{"DTSTART;TZID=Europe/Istanbul:20261021T150000", "2026-10-21T15:00:00+03:00", "Europe/Istanbul", false},
		{"DTSTART;TZID=/mozilla.org/20050126_1/Europe/Istanbul:20261021T150000", "2026-10-21T15:00:00+03:00", "Europe/Istanbul", false},
		{"DTSTART:20261021T120000Z", "2026-10-21T08:00:00-04:00", "", false},
		{"DTSTART:20261021T120000", "2026-10-21T12:00:00-04:00", "", false},             // floating: in the calendar's zone
		{"DTSTART;TZID=Nowhere/Else:20261021T120000", "2026-10-21T12:00:00-04:00", "", false}, // a zone it doesn't know, likewise
		{"DTSTART;VALUE=DATE:20261021", "2026-10-21", "", true},
	} {
		p, _ := parseLine(tc.line)
		got, zone, err := readTime(p, ny)
		if err != nil || got.String() != tc.want || zone != tc.zone || got.AllDay != tc.allDay {
			t.Errorf("readTime(%s) = %v, %q, %v; want %s, %q", tc.line, got, zone, err, tc.want, tc.zone)
		}
	}

	ev := &component{name: "VEVENT"}
	for _, l := range []string{"DTSTART;TZID=Europe/Istanbul:20261021T150000", "DURATION:PT1H30M"} {
		p, _ := parseLine(l)
		ev.props = append(ev.props, p)
	}
	start, end, zone, err := span(ev, ny)
	if err != nil || end.Sub(start.Time) != 90*time.Minute || zone != "Europe/Istanbul" || start.Location().String() != istanbul.String() {
		t.Errorf("span = %v, %v, %q, %v", start, end, zone, err)
	}
	ev.props = ev.props[:1]
	ev.props[0], _ = parseLine("DTSTART;VALUE=DATE:20261021")
	if _, end, _, _ := span(ev, ny); end.String() != "2026-10-22" {
		t.Errorf("an all-day event without an end ends %v", end)
	}

	for in, want := range map[string]time.Duration{"PT15M": 15 * time.Minute, "P1D": 24 * time.Hour, "P1DT2H": 26 * time.Hour, "-PT5M": -5 * time.Minute, "P2W": 14 * 24 * time.Hour} {
		if got, err := parseDuration(in); err != nil || got != want {
			t.Errorf("parseDuration(%s) = %v, %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "P", "PT", "1H", "P1H"} {
		if _, err := parseDuration(bad); err == nil {
			t.Errorf("parseDuration(%q) worked", bad)
		}
	}

	// An occurrence's RECURRENCE-ID is written as its series' DTSTART.
	at := time.Date(2026, 10, 28, 12, 0, 0, 0, time.UTC)
	for like, want := range map[string]string{
		"DTSTART;TZID=Europe/Istanbul:20261021T150000": "RECURRENCE-ID;TZID=Europe/Istanbul:20261028T150000",
		"DTSTART:20261021T120000Z":                     "RECURRENCE-ID:20261028T120000Z",
		"DTSTART;VALUE=DATE:20261021":                  "RECURRENCE-ID;VALUE=DATE:20261028",
		"DTSTART:20261021T080000":                      "RECURRENCE-ID:20261028T080000",
	} {
		p, _ := parseLine(like)
		if got := timePropLike("RECURRENCE-ID", p, at, ny).line(); got != want {
			t.Errorf("timePropLike(%s) = %s, want %s", like, got, want)
		}
	}
}
