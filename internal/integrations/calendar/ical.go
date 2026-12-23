package calendar

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// component is an iCalendar component (VCALENDAR, VEVENT, VTIMEZONE, …)
// with its properties and the components in it, kept as they were read, so
// that writing it back changes only what was changed.
type component struct {
	name     string
	props    []*property
	children []*component
}

// property is one content line: its name, parameters and value, the value
// as it is written (escaped, for text).
type property struct {
	name   string
	params []param
	value  string
}

type param struct {
	name   string
	values []string
}

// parseICal reads an iCalendar object: one VCALENDAR.
func parseICal(data string) (*component, error) {
	var lines []string
	for _, l := range strings.Split(data, "\n") {
		l = strings.TrimSuffix(l, "\r")
		if (strings.HasPrefix(l, " ") || strings.HasPrefix(l, "\t")) && len(lines) > 0 {
			lines[len(lines)-1] += l[1:]
		} else if l != "" {
			lines = append(lines, l)
		}
	}
	var stack []*component
	var top *component
	for _, l := range lines {
		p, err := parseLine(l)
		if err != nil {
			return nil, err
		}
		switch {
		case p.name == "BEGIN":
			c := &component{name: strings.ToUpper(p.value)}
			if len(stack) > 0 {
				parent := stack[len(stack)-1]
				parent.children = append(parent.children, c)
			} else if top == nil {
				top = c
			} else {
				return nil, errors.New("the calendar data has more than one object")
			}
			stack = append(stack, c)
		case p.name == "END":
			if len(stack) == 0 || stack[len(stack)-1].name != strings.ToUpper(p.value) {
				return nil, fmt.Errorf("the calendar data ends %s where it shouldn't", p.value)
			}
			stack = stack[:len(stack)-1]
		case len(stack) == 0:
			return nil, fmt.Errorf("the calendar data has %s outside of its object", p.name)
		default:
			c := stack[len(stack)-1]
			c.props = append(c.props, p)
		}
	}
	if top == nil || len(stack) > 0 || top.name != "VCALENDAR" {
		return nil, errors.New("the calendar data isn't a whole VCALENDAR")
	}
	return top, nil
}

// parseLine reads a content line: NAME;PARAM=a,"b;c":value.
func parseLine(line string) (*property, error) {
	bad := fmt.Errorf("the calendar data has a line it can't read: %.60q", line)
	i := strings.IndexAny(line, ";:")
	if i <= 0 {
		return nil, bad
	}
	p := &property{name: strings.ToUpper(line[:i])}
	rest := line[i:]
	for strings.HasPrefix(rest, ";") {
		rest = rest[1:]
		eq := strings.IndexByte(rest, '=')
		if eq <= 0 {
			return nil, bad
		}
		pr := param{name: strings.ToUpper(rest[:eq])}
		rest = rest[eq+1:]
		for {
			if strings.HasPrefix(rest, `"`) {
				end := strings.IndexByte(rest[1:], '"')
				if end < 0 {
					return nil, bad
				}
				pr.values = append(pr.values, rest[1:1+end])
				rest = rest[2+end:]
			} else {
				end := strings.IndexAny(rest, ",;:")
				if end < 0 {
					return nil, bad
				}
				pr.values = append(pr.values, rest[:end])
				rest = rest[end:]
			}
			if !strings.HasPrefix(rest, ",") {
				break
			}
			rest = rest[1:]
		}
		p.params = append(p.params, pr)
	}
	if !strings.HasPrefix(rest, ":") {
		return nil, bad
	}
	p.value = rest[1:]
	return p, nil
}

// String writes the component as iCalendar text, with CRLF line ends and
// lines folded at 75 octets.
func (c *component) String() string {
	var b strings.Builder
	c.write(&b)
	return b.String()
}

func (c *component) write(b *strings.Builder) {
	writeFolded(b, "BEGIN:"+c.name)
	for _, p := range c.props {
		writeFolded(b, p.line())
	}
	for _, child := range c.children {
		child.write(b)
	}
	writeFolded(b, "END:"+c.name)
}

func (p *property) line() string {
	var b strings.Builder
	b.WriteString(p.name)
	for _, pr := range p.params {
		b.WriteString(";" + pr.name + "=")
		for i, v := range pr.values {
			if i > 0 {
				b.WriteByte(',')
			}
			if strings.ContainsAny(v, ";:,") {
				v = `"` + v + `"`
			}
			b.WriteString(v)
		}
	}
	b.WriteString(":" + p.value)
	return b.String()
}

// writeFolded writes a line, folded so that no line is longer than 75
// octets, without splitting a character.
func writeFolded(b *strings.Builder, line string) {
	limit := 75
	for len(line) > limit {
		cut := limit
		for cut > 0 && line[cut]&0xC0 == 0x80 { // inside a UTF-8 sequence
			cut--
		}
		b.WriteString(line[:cut] + "\r\n ")
		line = line[cut:]
		limit = 74 // the space that starts the next line counts
	}
	b.WriteString(line + "\r\n")
}

// prop is the first property named name, or nil.
func (c *component) prop(name string) *property {
	for _, p := range c.props {
		if p.name == name {
			return p
		}
	}
	return nil
}

// text is the unescaped value of the text property named name.
func (c *component) text(name string) string {
	if p := c.prop(name); p != nil {
		return unescapeText(p.value)
	}
	return ""
}

// set puts p in the place of the properties with its name, or at the end.
func (c *component) set(p *property) {
	for i, old := range c.props {
		if old.name == p.name {
			c.props[i] = p
			c.remove(p.name, i+1)
			return
		}
	}
	c.props = append(c.props, p)
}

// setText sets a text property; an empty value removes it.
func (c *component) setText(name, value string) {
	if value == "" {
		c.remove(name, 0)
		return
	}
	c.set(&property{name: name, value: escapeText(value)})
}

// remove removes the properties named name, from the from'th property on.
func (c *component) remove(name string, from int) {
	kept := c.props[:from]
	for _, p := range c.props[from:] {
		if p.name != name {
			kept = append(kept, p)
		}
	}
	c.props = kept
}

func (c *component) clone() *component {
	out := &component{name: c.name}
	for _, p := range c.props {
		q := *p
		q.params = append([]param(nil), p.params...)
		out.props = append(out.props, &q)
	}
	for _, child := range c.children {
		out.children = append(out.children, child.clone())
	}
	return out
}

// param is the first value of the parameter named name.
func (p *property) param(name string) string {
	for _, pr := range p.params {
		if pr.name == name && len(pr.values) > 0 {
			return pr.values[0]
		}
	}
	return ""
}

func unescapeText(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i == len(s)-1 {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 'n', 'N':
			b.WriteByte('\n')
		default:
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func escapeText(s string) string {
	return strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r\n", `\n`, "\n", `\n`, "\r", "").Replace(s)
}

const (
	icalDate     = "20060102"
	icalLocal    = "20060102T150405"
	icalUTC      = "20060102T150405Z"
	icalProdID   = "-//swarble//calendar//EN"
	maxEventSize = 1 << 20
)

// readTime reads a date or date-time property (DTSTART, DTEND,
// RECURRENCE-ID): a date, a UTC time, a time in its TZID's zone, or a
// floating time, which is in display. It returns the time and the zone it
// was given in ("" for UTC and dates).
func readTime(p *property, display *time.Location) (Time, string, error) {
	v := strings.TrimSpace(p.value)
	if strings.EqualFold(p.param("VALUE"), "DATE") || len(v) == len(icalDate) {
		t, err := time.ParseInLocation(icalDate, v, time.UTC)
		return Time{Time: t, AllDay: true}, "", err
	}
	if strings.HasSuffix(v, "Z") {
		t, err := time.Parse(icalUTC, v)
		return Time{Time: t.In(display)}, "", err
	}
	loc, zone := display, ""
	if tzid := p.param("TZID"); tzid != "" {
		if l := loadZone(tzid); l != nil {
			loc, zone = l, l.String()
		}
	}
	t, err := time.ParseInLocation(icalLocal, v, loc)
	return Time{Time: t}, zone, err
}

// loadZone finds the zone a TZID names, which is usually an IANA name, at
// times with a prefix ("/mozilla.org/20050126_1/Europe/Berlin"); nil if it
// isn't one.
func loadZone(tzid string) *time.Location {
	tzid = strings.Trim(tzid, "/ ")
	if tzid == "" {
		return nil
	}
	if l, err := time.LoadLocation(tzid); err == nil {
		return l
	}
	parts := strings.Split(tzid, "/")
	for i := 1; i < len(parts); i++ {
		if l, err := time.LoadLocation(strings.Join(parts[i:], "/")); err == nil {
			return l
		}
	}
	return nil
}

// timeProp is a date or date-time property: a date, or a time in UTC.
func timeProp(name string, t Time) *property {
	if t.AllDay {
		return &property{name: name, params: []param{{"VALUE", []string{"DATE"}}}, value: t.Format(icalDate)}
	}
	return &property{name: name, value: t.UTC().Format(icalUTC)}
}

// timePropLike is a date or date-time property for the moment t, written
// as like is: a date, a time in its zone, a floating time (in display) or a
// UTC time. It writes an occurrence's RECURRENCE-ID as its series' DTSTART
// is written, which servers match it with.
func timePropLike(name string, like *property, t time.Time, display *time.Location) *property {
	v := strings.TrimSpace(like.value)
	switch {
	case strings.EqualFold(like.param("VALUE"), "DATE") || len(v) == len(icalDate):
		return &property{name: name, params: []param{{"VALUE", []string{"DATE"}}}, value: t.Format(icalDate)}
	case strings.HasSuffix(v, "Z"):
		return &property{name: name, value: t.UTC().Format(icalUTC)}
	}
	if tzid := like.param("TZID"); tzid != "" {
		if l := loadZone(tzid); l != nil {
			return &property{name: name, params: []param{{"TZID", []string{tzid}}}, value: t.In(l).Format(icalLocal)}
		}
	}
	return &property{name: name, value: t.In(display).Format(icalLocal)}
}

var durationPattern = regexp.MustCompile(`^([+-])?P(?:(\d+)W)?(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+)S)?)?$`)

// parseDuration reads an iCalendar duration, like P1D, PT1H30M or P2W.
func parseDuration(s string) (time.Duration, error) {
	m := durationPattern.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(s)))
	if m == nil || s == "P" || strings.HasSuffix(s, "T") {
		return 0, fmt.Errorf("%q is not a duration", s)
	}
	var d time.Duration
	for i, unit := range []time.Duration{7 * 24 * time.Hour, 24 * time.Hour, time.Hour, time.Minute, time.Second} {
		if m[i+2] != "" {
			n, _ := strconv.Atoi(m[i+2])
			d += time.Duration(n) * unit
		}
	}
	if m[1] == "-" {
		d = -d
	}
	return d, nil
}

// span reads when a VEVENT starts and ends: its DTEND, or its DTSTART and
// DURATION; without either, a date lasts the day and a time no time.
func span(ev *component, display *time.Location) (start, end Time, zone string, err error) {
	p := ev.prop("DTSTART")
	if p == nil {
		return Time{}, Time{}, "", errors.New("the event has no start")
	}
	if start, zone, err = readTime(p, display); err != nil {
		return Time{}, Time{}, "", fmt.Errorf("the event's start: %w", err)
	}
	switch {
	case ev.prop("DTEND") != nil:
		if end, _, err = readTime(ev.prop("DTEND"), display); err != nil {
			return Time{}, Time{}, "", fmt.Errorf("the event's end: %w", err)
		}
		if zone == "" && !end.AllDay {
			end.Time = end.In(start.Location())
		}
	case ev.prop("DURATION") != nil:
		d, err := parseDuration(ev.prop("DURATION").value)
		if err != nil {
			return Time{}, Time{}, "", err
		}
		end = Time{Time: start.Add(d), AllDay: start.AllDay}
	case start.AllDay:
		end = Time{Time: start.AddDate(0, 0, 1), AllDay: true}
	default:
		end = start
	}
	return start, end, zone, nil
}

// localZone is this computer's time zone, by its IANA name, for times
// given without one; "" if it can't tell.
func localZone() string {
	if tz := strings.TrimPrefix(os.Getenv("TZ"), ":"); tz != "" {
		if l := loadZone(tz); l != nil {
			return l.String()
		}
	}
	if link, err := os.Readlink("/etc/localtime"); err == nil {
		if i := strings.Index(link, "zoneinfo/"); i >= 0 {
			name := filepath.ToSlash(link[i+len("zoneinfo/"):])
			if _, err := time.LoadLocation(name); err == nil {
				return name
			}
		}
	}
	return ""
}
