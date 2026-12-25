package calendar

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/oauth2"
	googleauth "golang.org/x/oauth2/google"

	"github.com/swarble/swarble/internal/i18n"
)

// Google's addresses. Swarble only ever talks to these,
// never to one from a key file; tests point them elsewhere.
var (
	googleTokenURL = googleauth.JWTTokenURL
	googleAPI      = "https://www.googleapis.com/calendar/v3"
)

// googleScope lets the service account work on the calendars shared with
// it, as far as each is shared, and add them to its own list.
const googleScope = "https://www.googleapis.com/auth/calendar"

// googleCal reaches Google calendars as a service account, which they are
// shared with.
type googleCal struct {
	api   string
	email string
	ids   []string // the calendars agents work on
	hc    *http.Client

	mu   sync.Mutex
	cals []Calendar // found once
}

func newGoogle(key string, ids []string, hc *http.Client, tokenURL, api string) (*googleCal, error) {
	if len(ids) == 0 {
		return nil, i18n.Errorf("name the Google calendars to work on, by their IDs")
	}
	cfg, err := googleauth.JWTConfigFromJSON([]byte(key), googleScope)
	if err != nil {
		return nil, i18n.Errorf("the service account key can't be read: paste its whole JSON key file in Swarble's Settings → Integrations")
	}
	cfg.TokenURL = tokenURL
	// The token source keeps its context for the tokens it fetches later.
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, hc)
	authed := oauth2.NewClient(ctx, cfg.TokenSource(ctx))
	authed.Timeout = hc.Timeout
	return &googleCal{api: api, email: cfg.Email, ids: ids, hc: authed}, nil
}

func (g *googleCal) Account() string { return g.email }
func (g *googleCal) Where() string   { return "Google Calendar" }

// googleError is an error answer of Google Calendar.
type googleError struct {
	status  int
	reason  string // notFound, requiredAccessLevel, accessNotConfigured, …
	message string
	account string
}

// Error is the error in English, as agents read it.
func (e *googleError) Error() string { return e.said().Error() }

// said is the error as a message of i18n's, which people read in their
// language (see toPeople).
func (e *googleError) said() error {
	switch {
	case e.reason == "accessNotConfigured" || e.reason == "SERVICE_DISABLED" || strings.Contains(e.message, "has not been used in project"):
		return i18n.Errorf("The Google Calendar API isn't turned on in the service account's Google Cloud project: turn it on at " +
			"https://console.cloud.google.com/apis/library/calendar-json.googleapis.com, wait a minute and try again.")
	case e.status == http.StatusUnauthorized:
		return i18n.Errorf("Google rejected the service account key. It may have been deleted: make a new key and paste it in Swarble's Settings → Integrations.")
	case e.status == http.StatusTooManyRequests || e.reason == "rateLimitExceeded" || e.reason == "userRateLimitExceeded":
		return i18n.Errorf("Google Calendar's rate limit was reached. Try again in a minute.")
	case e.reason == "requiredAccessLevel" || e.reason == "forbidden" && e.status == http.StatusForbidden:
		return i18n.Errorf("The service account %s may only read this calendar. To let it add and change events, share the calendar with %[1]s "+
			"with Make changes to events, in Google Calendar under the calendar's Settings and sharing.", e.account)
	case e.status == http.StatusNotFound || e.status == http.StatusGone:
		return i18n.Errorf("Google Calendar has no such calendar or event: %s", e.message)
	}
	return i18n.Errorf("Google Calendar answered %d: %s", e.status, e.message)
}

func notFound(err error) bool {
	var ge *googleError
	return errors.As(err, &ge) && (ge.status == http.StatusNotFound || ge.status == http.StatusGone)
}

// call sends a request to Google Calendar's API and decodes its answer
// into out.
func (g *googleCal) call(ctx context.Context, method, path string, query url.Values, body, out any) error {
	u := g.api + path
	if len(query) > 0 {
		u += "?" + query.Encode()
	}
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, u, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := g.hc.Do(req)
	if err != nil {
		var re *oauth2.RetrieveError
		if errors.As(err, &re) {
			// The JWT token source leaves Google's answer unread.
			var answer struct {
				Error       string `json:"error"`
				Description string `json:"error_description"`
			}
			json.Unmarshal(re.Body, &answer)
			why := cmp.Or(re.ErrorDescription, answer.Description, re.ErrorCode, answer.Error, "no reason given")
			return i18n.Errorf("Google rejected the service account key (%s). It may have been deleted or its service account disabled: "+
				"make a new key and paste it in Swarble's Settings → Integrations.", strings.TrimSuffix(why, "."))
		}
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return i18n.Errorf("could not reach Google Calendar: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 16<<20))
	if err != nil {
		return i18n.Errorf("could not read Google Calendar's answer: %w", err)
	}
	if res.StatusCode >= 300 {
		var e struct {
			Error struct {
				Message string `json:"message"`
				Status  string `json:"status"`
				Errors  []struct {
					Reason string `json:"reason"`
				} `json:"errors"`
			} `json:"error"`
		}
		json.Unmarshal(raw, &e)
		ge := &googleError{status: res.StatusCode, message: e.Error.Message, account: g.email}
		if ge.message == "" {
			ge.message = http.StatusText(res.StatusCode)
		}
		if len(e.Error.Errors) > 0 {
			ge.reason = e.Error.Errors[0].Reason
		}
		return ge
	}
	if out == nil {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return i18n.Errorf("Google Calendar's answer can't be read: %v", err)
	}
	return nil
}

// listEntry is a calendar on the service account's calendar list.
type listEntry struct {
	ID              string `json:"id"`
	Summary         string `json:"summary"`
	SummaryOverride string `json:"summaryOverride"`
	Description     string `json:"description"`
	TimeZone        string `json:"timeZone"`
	AccessRole      string `json:"accessRole"`
}

// calendar finds a calendar shared with the service account. A calendar
// shared with it isn't on its calendar list until added, which also says
// how far it may work on it.
func (g *googleCal) calendar(ctx context.Context, id string) (Calendar, error) {
	var e listEntry
	err := g.call(ctx, http.MethodGet, "/users/me/calendarList/"+url.PathEscape(id), nil, nil, &e)
	if notFound(err) {
		err = g.call(ctx, http.MethodPost, "/users/me/calendarList", nil, map[string]string{"id": id}, &e)
	}
	if err != nil {
		return Calendar{}, err
	}
	cal := Calendar{ID: e.ID, Name: e.SummaryOverride, Description: e.Description, TimeZone: e.TimeZone,
		ReadOnly: e.AccessRole != "owner" && e.AccessRole != "writer", loc: loadZone(e.TimeZone)}
	if cal.ID == "" {
		cal.ID = id
	}
	if cal.Name == "" {
		cal.Name = e.Summary
	}
	if cal.Name == "" {
		cal.Name = cal.ID
	}
	return cal, nil
}

func (g *googleCal) Available(ctx context.Context) ([]Calendar, []string, error) {
	cals := []Calendar{}
	var missing []string
	for _, id := range g.ids {
		cal, err := g.calendar(ctx, id)
		switch {
		case notFound(err):
			missing = append(missing, id)
		case err != nil:
			return nil, nil, toPeople(err)
		default:
			cals = append(cals, cal)
		}
	}
	return cals, missing, nil
}

func (g *googleCal) Calendars(ctx context.Context) ([]Calendar, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.cals != nil {
		return g.cals, nil
	}
	cals, missing, err := g.Available(ctx)
	if err != nil {
		return nil, err
	}
	if len(cals) == 0 {
		return nil, fmt.Errorf("the service account %s can't see any of the calendars this integration may work on (%s). "+
			"Ask the user to share them with %[1]s, with Make changes to events, in Google Calendar under each calendar's Settings and sharing.",
			g.email, strings.Join(missing, ", "))
	}
	g.cals = cals
	return cals, nil
}

// gTime is when a Google event starts or ends.
type gTime struct {
	Date     string `json:"date,omitempty"`
	DateTime string `json:"dateTime,omitempty"`
	TimeZone string `json:"timeZone,omitempty"`
}

type gEvent struct {
	ID               string   `json:"id"`
	Status           string   `json:"status"`
	HTMLLink         string   `json:"htmlLink"`
	Summary          string   `json:"summary"`
	Description      string   `json:"description"`
	Location         string   `json:"location"`
	Start            gTime    `json:"start"`
	End              gTime    `json:"end"`
	Recurrence       []string `json:"recurrence"`
	RecurringEventID string   `json:"recurringEventId"`
	Organizer        struct {
		Email       string `json:"email"`
		DisplayName string `json:"displayName"`
	} `json:"organizer"`
	Attendees []struct {
		Email          string `json:"email"`
		DisplayName    string `json:"displayName"`
		ResponseStatus string `json:"responseStatus"`
	} `json:"attendees"`
}

// readGoogleTime reads a gTime: a date, or a moment, in its zone or else
// loc.
func readGoogleTime(t gTime, loc *time.Location) (Time, string, error) {
	if t.Date != "" {
		d, err := time.ParseInLocation(time.DateOnly, t.Date, time.UTC)
		return Time{Time: d, AllDay: true}, "", err
	}
	at, err := time.Parse(time.RFC3339, t.DateTime)
	zone := ""
	if l := loadZone(t.TimeZone); l != nil {
		loc, zone = l, l.String()
	}
	return Time{Time: at.In(loc)}, zone, err
}

func (g *googleCal) event(cal Calendar, ge gEvent) (Event, error) {
	start, zone, err := readGoogleTime(ge.Start, cal.zone())
	if err != nil {
		return Event{}, fmt.Errorf("the event %s's start can't be read: %v", ge.ID, err)
	}
	end, _, err := readGoogleTime(ge.End, cal.zone())
	if err != nil {
		return Event{}, fmt.Errorf("the event %s's end can't be read: %v", ge.ID, err)
	}
	e := Event{ID: ge.ID, Calendar: cal.ID, Title: ge.Summary, Location: ge.Location, Description: ge.Description, Status: ge.Status,
		Recurrence: ge.Recurrence, Series: ge.RecurringEventID, Organizer: ge.Organizer.Email, Link: ge.HTMLLink}
	if !start.AllDay {
		e.TimeZone = zone
		if zone == "" {
			e.TimeZone = cal.TimeZone
		}
	}
	if e.Organizer == "" {
		e.Organizer = ge.Organizer.DisplayName
	}
	for _, a := range ge.Attendees {
		response := a.ResponseStatus
		if response == "needsAction" {
			response = "needs-action"
		}
		e.Attendees = append(e.Attendees, Attendee{Email: a.Email, Name: a.DisplayName, Response: response})
	}
	e.setTimes(start, end)
	return e, nil
}

func (g *googleCal) eventsPath(cal Calendar) string {
	return "/calendars/" + url.PathEscape(cal.ID) + "/events"
}

func (g *googleCal) Events(ctx context.Context, cal Calendar, q Query) ([]Event, error) {
	query := url.Values{"timeMin": {q.From.Format(time.RFC3339)}, "timeMax": {q.To.Format(time.RFC3339)}, "singleEvents": {"true"}, "orderBy": {"startTime"}}
	if q.Max > 0 {
		query.Set("maxResults", strconv.Itoa(min(q.Max, 2500)))
	}
	if q.Text != "" {
		query.Set("q", q.Text)
	}
	if cal.TimeZone != "" {
		query.Set("timeZone", cal.TimeZone)
	}
	var page struct {
		Items []gEvent `json:"items"`
	}
	if err := g.call(ctx, http.MethodGet, g.eventsPath(cal), query, nil, &page); err != nil {
		return nil, err
	}
	out := []Event{}
	for _, item := range page.Items {
		if e, err := g.event(cal, item); err == nil {
			out = append(out, e)
		}
	}
	return out, nil
}

func (g *googleCal) Event(ctx context.Context, cal Calendar, id string) (Event, error) {
	var ge gEvent
	err := g.call(ctx, http.MethodGet, g.eventsPath(cal)+"/"+url.PathEscape(id), nil, nil, &ge)
	if notFound(err) {
		return Event{}, fmt.Errorf("there is no event %s in the calendar %s", id, cal.Name)
	}
	if err != nil {
		return Event{}, err
	}
	return g.event(cal, ge)
}

// googleTimeOf is t as Google takes it: a date, or a moment with the zone
// it was meant in. The other is null, for a change from one to the other.
func googleTimeOf(t Time, zone *time.Location) map[string]any {
	if t.AllDay {
		return map[string]any{"date": t.Format(time.DateOnly), "dateTime": nil}
	}
	out := map[string]any{"dateTime": t.Format(time.RFC3339), "date": nil}
	if name := zoneName(zone); name != "" {
		out["timeZone"] = name
	}
	return out
}

// zoneName is the IANA name of loc, or "" if it has none.
func zoneName(loc *time.Location) string {
	switch {
	case loc == nil:
		return ""
	case loc == time.Local || loc.String() == "Local":
		return localZone()
	}
	return loc.String()
}

// googleChange is what c sets on an event, as Google takes it.
func googleChange(c Change) map[string]any {
	body := map[string]any{}
	if c.Title != nil {
		body["summary"] = *c.Title
	}
	if c.Location != nil {
		body["location"] = *c.Location
	}
	if c.Description != nil {
		body["description"] = *c.Description
	}
	if c.Start != nil {
		body["start"] = googleTimeOf(*c.Start, c.Zone)
	}
	if c.End != nil {
		body["end"] = googleTimeOf(*c.End, c.Zone)
	}
	return body
}

// noUpdates keeps Google from emailing anyone about a change.
var noUpdates = url.Values{"sendUpdates": {"none"}}

func (g *googleCal) Create(ctx context.Context, cal Calendar, c Change) (Event, error) {
	var ge gEvent
	if err := g.call(ctx, http.MethodPost, g.eventsPath(cal), noUpdates, googleChange(c), &ge); err != nil {
		return Event{}, err
	}
	return g.event(cal, ge)
}

func (g *googleCal) Update(ctx context.Context, cal Calendar, id string, c Change) (Event, error) {
	var ge gEvent
	err := g.call(ctx, http.MethodPatch, g.eventsPath(cal)+"/"+url.PathEscape(id), noUpdates, googleChange(c), &ge)
	if notFound(err) {
		return Event{}, fmt.Errorf("there is no event %s in the calendar %s", id, cal.Name)
	}
	if err != nil {
		return Event{}, err
	}
	return g.event(cal, ge)
}
