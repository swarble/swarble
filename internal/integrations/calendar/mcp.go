package calendar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/swarble/swarble/internal/integrations/mcp"
)

// ServerConfig is what the MCP server needs: the calendar service, and the
// calendars the integration is limited to, for telling agents.
type ServerConfig struct {
	Backend   Backend
	Calendars string // "you@gmail.com" or "Home, Work"; empty for every one
}

// NewConfig is the server configuration of an integration of kind (Google
// or CalDAV) with values v.
func NewConfig(kind string, v map[string]string) (ServerConfig, error) {
	b, err := New(kind, v, nil)
	if err != nil {
		return ServerConfig{}, err
	}
	return ServerConfig{Backend: b, Calendars: v[FieldCalendars]}, nil
}

// where names the service for tool descriptions.
func (cfg ServerConfig) where() string {
	if w := cfg.Backend.Where(); w != "Google Calendar" {
		return "the calendars on " + w
	}
	return "Google Calendar"
}

func (cfg ServerConfig) scope() string {
	if cfg.Calendars == "" {
		return ""
	}
	return " Only the calendars " + cfg.Calendars + " can be reached."
}

const (
	defaultSearch = 50
	maxSearch     = 250
	maxRange      = 366 * 24 * time.Hour
	maxTitle      = 1024
	maxText       = 8192
)

func (cfg ServerConfig) tools() []mcp.Tool {
	readOnly := map[string]any{"readOnlyHint": true, "openWorldHint": true}
	write := map[string]any{"readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": true}
	// Changing an event replaces what its fields were.
	update := map[string]any{"readOnlyHint": false, "destructiveHint": true, "idempotentHint": true, "openWorldHint": true}
	str := func(description string) map[string]any { return map[string]any{"type": "string", "description": description} }
	calendar := str("The calendar, by its name or id from list_calendars. Leave it out for the first one.")
	id := str("The event's id, as search_events or get_event gives it.")
	when := func(what string) map[string]any {
		return str(what + ": a time like 2026-10-21T15:00 (in time_zone, or else the calendar's time zone), one with its offset like " +
			"2026-10-21T15:00:00+03:00, or a date like 2026-10-21 for an all-day event.")
	}
	timeZone := str("The time zone of times given without an offset, by its IANA name, like Europe/Istanbul. Default: the calendar's.")
	return []mcp.Tool{
		{
			Name:  "list_calendars",
			Title: "List calendars",
			Description: fmt.Sprintf("List %s that you may work on: each one's id, name, description, time zone, and whether you may only read it (read_only). "+
				"The first is where events go unless you name another.%s", cfg.where(), cfg.scope()),
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: readOnly,
		},
		{
			Name:  "search_events",
			Title: "Find calendar events",
			Description: fmt.Sprintf("Find the events of %s in a time range: by default the 7 days from the start of today, in every calendar. "+
				"Optionally only those with words in their title, place or notes. Each occurrence of a recurring event is listed on its own, with its own id; "+
				"series is the id of its whole series. Returns each event's id, calendar, title, start and end (dates for an all-day event, whose end is "+
				"the day after its last), time zone, place (location), notes (description), status, organizer and attendees, earliest first; "+
				"more is true when there are more than max_results.%s", cfg.where(), cfg.scope()),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"calendar": str("Only this calendar, by its name or id. Leave it out for every calendar."),
					"from":     str("Where the range starts: a time like 2026-10-21T09:00 (in the calendar's time zone), or a date for its start. Default: the start of today."),
					"to":       str("Where it ends: a time, or a date to take in that whole day. Default: 7 days after from. At most a year after from."),
					"query":    str("Words to look for in the events' title, place and notes."),
					"max_results": map[string]any{"type": "integer", "minimum": 1, "maximum": maxSearch,
						"description": fmt.Sprintf("How many events to return (default %d, at most %d).", defaultSearch, maxSearch)},
				},
			},
			Annotations: readOnly,
		},
		{
			Name:        "get_event",
			Title:       "Get a calendar event",
			Description: fmt.Sprintf("Get one event of %s by its id: its title, times, place, notes, status, organizer, attendees and, for a recurring series, its rules.", cfg.where()),
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{"calendar": str("Its calendar, by name or id, as search_events gives it. Leave it out for the first one."), "id": id},
				"required":   []string{"id"},
			},
			Annotations: readOnly,
		},
		{
			Name:  "create_event",
			Title: "Add a calendar event",
			Description: fmt.Sprintf("Add an event to a calendar of %s: a title and a start, with an end or else an hour long; with dates instead of times "+
				"for an all-day event, whose end is the day after its last. It invites no one. Returns the new event with its id.", cfg.where()),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"calendar":    calendar,
					"title":       str("The title."),
					"start":       when("When it starts"),
					"end":         when("When it ends; for an all-day event, the day after its last (default: an hour after the start, or for a date, that one day)"),
					"time_zone":   timeZone,
					"location":    str("Where it is: an address, a room, or a link to a call."),
					"description": str("Its notes, in plain text."),
				},
				"required": []string{"title", "start"},
			},
			Annotations: write,
		},
		{
			Name:  "update_event",
			Title: "Change a calendar event",
			Description: fmt.Sprintf("Change an event of %s by its id: its title, start, end, place or notes. Only the fields you give change; an empty "+
				"one clears it. A new start without an end keeps the event's length. To change one occurrence of a recurring event, use that "+
				"occurrence's id from search_events; a whole series' times can't be changed here. If people are invited, the calendar may tell them. "+
				"Returns the changed event.", cfg.where()),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"calendar":    str("Its calendar, by name or id, as search_events gives it. Leave it out for the first one."),
					"id":          id,
					"title":       str("The new title."),
					"start":       when("The new start"),
					"end":         when("The new end; for an all-day event, the day after its last"),
					"time_zone":   timeZone,
					"location":    str("The new place."),
					"description": str("The new notes, in plain text. They replace the old ones, so read them with get_event first to keep what should stay."),
				},
				"required": []string{"id"},
			},
			Annotations: update,
		},
	}
}

// found is what search_events returns.
type found struct {
	Events []Event `json:"events"`
	More   bool    `json:"more,omitempty"`
}

// calendar finds the calendar ref names, by ID or name: the first when ref
// is empty, unless the event id is in another (on a CalDAV server, an
// event's id is its path in its calendar).
func (cfg ServerConfig) calendar(ctx context.Context, ref, id string) (Calendar, error) {
	cals, err := cfg.Backend.Calendars(ctx)
	if err != nil {
		return Calendar{}, err
	}
	ref = strings.TrimSpace(ref)
	if ref == "" {
		for _, c := range cals {
			if id != "" && c.url != nil && strings.HasPrefix(id, c.ID) {
				return c, nil
			}
		}
		return cals[0], nil
	}
	if i := slices.IndexFunc(cals, func(c Calendar) bool { return c.ID == ref }); i >= 0 {
		return cals[i], nil
	}
	if i := slices.IndexFunc(cals, func(c Calendar) bool { return strings.EqualFold(c.Name, ref) }); i >= 0 {
		return cals[i], nil
	}
	names := make([]string, 0, len(cals))
	for _, c := range cals {
		names = append(names, fmt.Sprintf("%s (%s)", c.Name, c.ID))
	}
	return Calendar{}, fmt.Errorf("there is no calendar %q you may work on; there are %s", ref, strings.Join(names, ", "))
}

// zone is the zone of times given without one: time_zone's, or the
// calendar's.
func zone(name string, cal Calendar) (*time.Location, error) {
	if name = strings.TrimSpace(name); name == "" {
		return cal.zone(), nil
	}
	if l := loadZone(name); l != nil && name != "Local" {
		return l, nil
	}
	return nil, fmt.Errorf("%q is not a time zone: give its IANA name, like Europe/Istanbul", name)
}

// parseTime reads a time as the tools take it: a date, a time with its
// offset, or a time in loc.
func parseTime(what, s string, loc *time.Location) (Time, error) {
	s = strings.TrimSpace(s)
	if t, err := time.ParseInLocation(time.DateOnly, s, time.UTC); err == nil {
		return Time{Time: t, AllDay: true}, nil
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return Time{Time: t.In(loc)}, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return Time{Time: t}, nil
		}
	}
	return Time{}, fmt.Errorf("%s: %q is not a time like 2026-10-21T15:00 or a date like 2026-10-21", what, s)
}

// checkSpan checks that an event's start and end go together.
func checkSpan(start, end Time) error {
	if start.AllDay != end.AllDay {
		return errors.New("start and end must both be dates (an all-day event) or both times")
	}
	if !end.After(start.Time) {
		if start.AllDay {
			return errors.New("an all-day event's end is the day after its last, so it must be after its start")
		}
		return errors.New("the end must be after the start")
	}
	return nil
}

// checkText limits what goes in an event's fields.
func checkText(title, location, description *string) error {
	if title != nil && len(*title) > maxTitle || location != nil && len(*location) > maxTitle {
		return fmt.Errorf("keep the title and the place to %d characters", maxTitle)
	}
	if description != nil && len(*description) > maxText {
		return fmt.Errorf("keep the notes to %d characters", maxText)
	}
	return nil
}

func readOnly(cal Calendar, account string) error {
	if !cal.ReadOnly {
		return nil
	}
	return fmt.Errorf("you may only read the calendar %s: %s can't add or change its events. If you should, ask the user to let it, "+
		"in the calendar's sharing settings", cal.Name, account)
}

// call runs one tool and returns its JSON output.
func (cfg ServerConfig) call(ctx context.Context, name string, args json.RawMessage) (any, error) {
	switch name {
	case "list_calendars":
		return cfg.Backend.Calendars(ctx)
	case "search_events":
		var a struct {
			Calendar   string `json:"calendar"`
			From       string `json:"from"`
			To         string `json:"to"`
			Query      string `json:"query"`
			MaxResults int    `json:"max_results"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		cals, err := cfg.Backend.Calendars(ctx)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(a.Calendar) != "" {
			cal, err := cfg.calendar(ctx, a.Calendar, "")
			if err != nil {
				return nil, err
			}
			cals = []Calendar{cal}
		}
		loc := cals[0].zone()
		now := time.Now().In(loc)
		from := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
		if a.From != "" {
			t, err := parseTime("from", a.From, loc)
			if err != nil {
				return nil, err
			}
			from = t.at(loc)
		}
		to := from.AddDate(0, 0, 7)
		if a.To != "" {
			t, err := parseTime("to", a.To, loc)
			if err != nil {
				return nil, err
			}
			if to = t.at(loc); t.AllDay {
				to = to.AddDate(0, 0, 1)
			}
		}
		switch {
		case !to.After(from):
			return nil, errors.New("to must be after from")
		case to.Sub(from) > maxRange:
			return nil, errors.New("look at most a year at once")
		}
		limit := defaultSearch
		if a.MaxResults > 0 {
			limit = min(a.MaxResults, maxSearch)
		}
		res := found{Events: []Event{}}
		for _, cal := range cals {
			events, err := cfg.Backend.Events(ctx, cal, Query{From: from, To: to, Text: strings.TrimSpace(a.Query), Max: limit + 1})
			if err != nil {
				return nil, err
			}
			res.Events = append(res.Events, events...)
		}
		sortEvents(res.Events, loc)
		if len(res.Events) > limit {
			res.Events, res.More = res.Events[:limit], true
		}
		return res, nil
	case "get_event":
		var a struct {
			Calendar string `json:"calendar"`
			ID       string `json:"id"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil || strings.TrimSpace(a.ID) == "" {
			return nil, errors.New("id is required")
		}
		cal, err := cfg.calendar(ctx, a.Calendar, a.ID)
		if err != nil {
			return nil, err
		}
		return cfg.Backend.Event(ctx, cal, strings.TrimSpace(a.ID))
	case "create_event", "update_event":
		var a struct {
			Calendar    string  `json:"calendar"`
			ID          string  `json:"id"`
			Title       *string `json:"title"`
			Start       string  `json:"start"`
			End         string  `json:"end"`
			TimeZone    string  `json:"time_zone"`
			Location    *string `json:"location"`
			Description *string `json:"description"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		if err := checkText(a.Title, a.Location, a.Description); err != nil {
			return nil, err
		}
		cal, err := cfg.calendar(ctx, a.Calendar, a.ID)
		if err != nil {
			return nil, err
		}
		if err := readOnly(cal, cfg.Backend.Account()); err != nil {
			return nil, err
		}
		loc, err := zone(a.TimeZone, cal)
		if err != nil {
			return nil, err
		}
		c := Change{Title: a.Title, Location: a.Location, Description: a.Description, Zone: loc}
		if name == "create_event" {
			return cfg.create(ctx, cal, c, a.Start, a.End)
		}
		if strings.TrimSpace(a.ID) == "" {
			return nil, errors.New("id is required")
		}
		return cfg.update(ctx, cal, strings.TrimSpace(a.ID), c, a.Start, a.End)
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}

func (cfg ServerConfig) create(ctx context.Context, cal Calendar, c Change, start, end string) (Event, error) {
	if c.Title == nil || strings.TrimSpace(*c.Title) == "" {
		return Event{}, errors.New("title is required")
	}
	if strings.TrimSpace(start) == "" {
		return Event{}, errors.New("start is required")
	}
	s, err := parseTime("start", start, c.Zone)
	if err != nil {
		return Event{}, err
	}
	e := Time{Time: s.Add(time.Hour)}
	if s.AllDay {
		e = Time{Time: s.AddDate(0, 0, 1), AllDay: true}
	}
	if strings.TrimSpace(end) != "" {
		if e, err = parseTime("end", end, c.Zone); err != nil {
			return Event{}, err
		}
	}
	if err := checkSpan(s, e); err != nil {
		return Event{}, err
	}
	c.Start, c.End = &s, &e
	return cfg.Backend.Create(ctx, cal, c)
}

func (cfg ServerConfig) update(ctx context.Context, cal Calendar, id string, c Change, start, end string) (Event, error) {
	start, end = strings.TrimSpace(start), strings.TrimSpace(end)
	if c.Title == nil && c.Location == nil && c.Description == nil && start == "" && end == "" {
		return Event{}, errors.New("give what to change: title, start, end, location or description")
	}
	if c.Title != nil && strings.TrimSpace(*c.Title) == "" {
		return Event{}, errors.New("an event needs a title")
	}
	if start != "" || end != "" {
		cur, err := cfg.Backend.Event(ctx, cal, id)
		if err != nil {
			return Event{}, err
		}
		if len(cur.Recurrence) > 0 {
			return Event{}, errSeriesTimes
		}
		s, e := cur.start, cur.end
		if start != "" {
			if s, err = parseTime("start", start, c.Zone); err != nil {
				return Event{}, err
			}
			// The event keeps its length, or gets a usual one when it
			// turns from times to dates or back.
			switch {
			case s.AllDay == cur.start.AllDay && s.AllDay:
				e = Time{Time: s.AddDate(0, 0, daysBetween(cur.start, cur.end)), AllDay: true}
			case s.AllDay == cur.start.AllDay:
				e = Time{Time: s.Add(cur.end.Sub(cur.start.Time))}
			case s.AllDay:
				e = Time{Time: s.AddDate(0, 0, 1), AllDay: true}
			default:
				e = Time{Time: s.Add(time.Hour)}
			}
		}
		if end != "" {
			if e, err = parseTime("end", end, c.Zone); err != nil {
				return Event{}, err
			}
		}
		if err := checkSpan(s, e); err != nil {
			return Event{}, err
		}
		c.Start, c.End = &s, &e
	}
	return cfg.Backend.Update(ctx, cal, id, c)
}

// daysBetween is how many days an all-day event lasts: at least one.
func daysBetween(start, end Time) int {
	return max(int(end.Sub(start.Time).Round(24*time.Hour)/(24*time.Hour)), 1)
}

// NewServer is the calendar MCP server. Its tools list the calendars, find
// and read events, and add and change them, as the integration's account
// and on its calendars only; none deletes an event or invites anyone.
func NewServer(cfg ServerConfig) mcp.Server {
	scope := "every calendar of the account"
	if cfg.Calendars != "" {
		scope = "the calendars " + cfg.Calendars + " only"
	}
	return mcp.Server{
		Name:    "swarble-calendar",
		Title:   "Calendar (Swarble)",
		Version: "1.0.0",
		Instructions: fmt.Sprintf("Access to %s as %s, set up in Swarble's Settings → Integrations, for %s. These tools list the calendars, "+
			"find and read events, and add and change them. There is no tool to delete an event or to invite people. Times given without an "+
			"offset are in the calendar's time zone.", cfg.where(), cfg.Backend.Account(), scope),
		Tools: cfg.tools(),
		Call:  cfg.call,
	}
}

// Serve runs the calendar MCP server over newline-delimited JSON-RPC (the
// stdio transport) until in is closed or ctx is done.
func Serve(ctx context.Context, in io.Reader, out io.Writer, cfg ServerConfig) error {
	return mcp.Serve(ctx, in, out, NewServer(cfg))
}
