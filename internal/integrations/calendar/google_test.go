package calendar

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

const serviceAccount = "swarble@acme-cal.iam.gserviceaccount.com"

// testKey is a service account's JSON key, whose token_uri swarble must
// not use.
func testKey(t *testing.T) string {
	t.Helper()
	pk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(pk)
	b, _ := json.MarshalIndent(map[string]string{
		"type": "service_account", "project_id": "acme-cal", "private_key_id": "k1", "client_email": serviceAccount, "client_id": "1",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})), "token_uri": "https://evil.example/token",
	}, "", "  ")
	return string(b)
}

// fakeGoogle is Google's token endpoint and Calendar API: the calendars
// shared with the service account (by ID, with its access), those on its
// list, and the events of ada@gmail.com.
type fakeGoogle struct {
	*httptest.Server
	mu       sync.Mutex
	shared   map[string]string
	listed   map[string]bool
	queries  []url.Values
	bodies   []string
	rejected bool // the key was deleted
}

var googleEvents = map[string]string{
	"st_20261019T060000Z": `{"id":"st_20261019T060000Z","recurringEventId":"st","status":"confirmed","summary":"Standup","htmlLink":"https://calendar.google.com/x",
		"start":{"dateTime":"2026-10-19T09:00:00+03:00","timeZone":"Europe/Istanbul"},"end":{"dateTime":"2026-10-19T09:15:00+03:00","timeZone":"Europe/Istanbul"}}`,
	"lunch": `{"id":"lunch","status":"confirmed","summary":"Lunch","location":"Café","organizer":{"email":"ada@gmail.com"},
		"attendees":[{"email":"ana@example.com","displayName":"Ana","responseStatus":"needsAction"}],
		"start":{"dateTime":"2026-10-21T12:00:00Z"},"end":{"dateTime":"2026-10-21T13:00:00Z"}}`,
	"trip": `{"id":"trip","status":"confirmed","summary":"Trip","start":{"date":"2026-10-23"},"end":{"date":"2026-10-26"}}`,
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	f := &fakeGoogle{shared: map[string]string{"ada@gmail.com": "writer", "team@group.calendar.google.com": "reader", "off@gmail.com": "writer"},
		listed: map[string]bool{"ada@gmail.com": true}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	oldToken, oldAPI := googleTokenURL, googleAPI
	googleTokenURL, googleAPI = f.URL+"/token", f.URL+"/calendar/v3"
	t.Cleanup(func() { googleTokenURL, googleAPI = oldToken, oldAPI })
	return f
}

func (f *fakeGoogle) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	reply := func(status int, js string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, js)
	}
	notFound := func() { reply(http.StatusNotFound, `{"error":{"code":404,"message":"Not Found","errors":[{"reason":"notFound"}]}}`) }
	if r.URL.Path == "/token" {
		form, _ := url.ParseQuery(string(body))
		parts := strings.Split(form.Get("assertion"), ".")
		var claims struct {
			Iss, Aud, Scope string
		}
		if len(parts) == 3 {
			raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
			json.Unmarshal(raw, &claims)
		}
		if f.rejected || form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || claims.Iss != serviceAccount ||
			claims.Aud != "http://"+r.Host+"/token" || claims.Scope != googleScope {
			reply(http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`)
			return
		}
		reply(http.StatusOK, `{"access_token":"tok-1","token_type":"Bearer","expires_in":3600}`)
		return
	}
	if r.Header.Get("Authorization") != "Bearer tok-1" {
		reply(http.StatusUnauthorized, `{"error":{"code":401,"message":"Invalid Credentials"}}`)
		return
	}
	f.queries = append(f.queries, r.URL.Query())
	path := strings.TrimPrefix(r.URL.Path, "/calendar/v3")
	entry := func(id string) string {
		name := map[string]string{"ada@gmail.com": "Ada", "team@group.calendar.google.com": "Team"}[id]
		return `{"id":"` + id + `","summary":"` + name + `","timeZone":"Europe/Istanbul","accessRole":"` + f.shared[id] + `"}`
	}
	switch {
	case r.Method == http.MethodGet && strings.HasPrefix(path, "/users/me/calendarList/"):
		id := strings.TrimPrefix(path, "/users/me/calendarList/")
		switch {
		case id == "off@gmail.com":
			reply(http.StatusForbidden, `{"error":{"code":403,"message":"Google Calendar API has not been used in project 1 before or it is disabled.","errors":[{"reason":"accessNotConfigured"}]}}`)
		case f.listed[id]:
			reply(http.StatusOK, entry(id))
		default:
			notFound()
		}
	case r.Method == http.MethodPost && path == "/users/me/calendarList":
		var in struct{ ID string }
		json.Unmarshal(body, &in)
		if f.shared[in.ID] == "" {
			notFound()
			return
		}
		f.listed[in.ID] = true
		reply(http.StatusOK, entry(in.ID))
	case !strings.HasPrefix(path, "/calendars/ada@gmail.com/events"):
		notFound()
	case r.Method == http.MethodGet && path == "/calendars/ada@gmail.com/events":
		items := []string{googleEvents["st_20261019T060000Z"], googleEvents["lunch"], googleEvents["trip"]}
		reply(http.StatusOK, `{"items":[`+strings.Join(items, ",")+`]}`)
	case r.Method == http.MethodGet:
		if js, ok := googleEvents[strings.TrimPrefix(path, "/calendars/ada@gmail.com/events/")]; ok {
			reply(http.StatusOK, js)
			return
		}
		notFound()
	case r.Method == http.MethodPost || r.Method == http.MethodPatch:
		f.bodies = append(f.bodies, string(body))
		var in map[string]any
		json.Unmarshal(body, &in)
		if r.Method == http.MethodPost {
			in["id"] = "new1"
		} else {
			var old map[string]any
			id := strings.TrimPrefix(path, "/calendars/ada@gmail.com/events/")
			if json.Unmarshal([]byte(googleEvents[id]), &old) != nil {
				notFound()
				return
			}
			for k, v := range in {
				old[k] = v
			}
			in = old
		}
		out, _ := json.Marshal(in)
		reply(http.StatusOK, string(out))
	default:
		notFound()
	}
}

func TestGoogleKey(t *testing.T) {
	key := testKey(t)
	n, err := NormalizeKey(key)
	if err != nil || strings.Contains(n, "\n  ") || KeyAccount(n) != serviceAccount {
		t.Errorf("NormalizeKey = %q, %v", n, err)
	}
	// A key pasted into a one-line field loses its line breaks, which JSON doesn't need.
	if _, err := NormalizeKey(strings.ReplaceAll(key, "\n", "")); err != nil {
		t.Errorf("pasted on one line: %v", err)
	}
	for bad, want := range map[string]string{
		"nope": "whole JSON key", `{"type":"authorized_user","client_email":"a@b"}`: "isn't a service account's key",
		`{"type":"service_account","client_email":"a@b"}`: "no client_email or private_key",
	} {
		if _, err := NormalizeKey(bad); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("NormalizeKey(%q) = %v", bad, err)
		}
	}
	if got, err := ParseCalendarIDs(" ada@gmail.com,team@group.calendar.google.com ada@gmail.com "); err != nil || got != "ada@gmail.com, team@group.calendar.google.com" {
		t.Errorf("ParseCalendarIDs = %q, %v", got, err)
	}
	for _, bad := range []string{"primary", "ada@", "https://calendar.google.com/x@y/z"} {
		if _, err := ParseCalendarIDs(bad); err == nil {
			t.Errorf("ParseCalendarIDs(%q) worked", bad)
		}
	}
}

func TestGoogle(t *testing.T) {
	f := newFakeGoogle(t)
	ctx := context.Background()
	b, err := New(Google, map[string]string{FieldKey: testKey(t), FieldCalendars: "ada@gmail.com, team@group.calendar.google.com, nope@gmail.com"}, f.Client())
	if err != nil {
		t.Fatal(err)
	}
	if b.Account() != serviceAccount || b.Where() != "Google Calendar" {
		t.Errorf("account, where = %q, %q", b.Account(), b.Where())
	}
	cals, missing, err := b.Available(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(cals) != 2 || cals[0].Name != "Ada" || cals[0].ReadOnly || cals[0].TimeZone != "Europe/Istanbul" || cals[1].Name != "Team" || !cals[1].ReadOnly ||
		len(missing) != 1 || missing[0] != "nope@gmail.com" || !f.listed["team@group.calendar.google.com"] {
		t.Errorf("available = %+v, %v", cals, missing)
	}
	ada := cals[0]
	istanbul := ada.zone()

	events, err := b.Events(ctx, ada, Query{From: time.Date(2026, 10, 19, 0, 0, 0, 0, istanbul), To: time.Date(2026, 10, 26, 0, 0, 0, 0, istanbul), Text: "x", Max: 51})
	if err != nil {
		t.Fatal(err)
	}
	q := f.queries[len(f.queries)-1]
	if q.Get("singleEvents") != "true" || q.Get("orderBy") != "startTime" || q.Get("timeMin") != "2026-10-19T00:00:00+03:00" || q.Get("maxResults") != "51" ||
		q.Get("q") != "x" || q.Get("timeZone") != "Europe/Istanbul" {
		t.Errorf("query = %v", q)
	}
	if len(events) != 3 {
		t.Fatalf("events = %+v", events)
	}
	if s := events[0]; s.ID != "st_20261019T060000Z" || s.Series != "st" || s.Start != "2026-10-19T09:00:00+03:00" || s.TimeZone != "Europe/Istanbul" ||
		s.Link == "" || s.Calendar != "ada@gmail.com" {
		t.Errorf("standup = %+v", s)
	}
	if l := events[1]; l.Start != "2026-10-21T15:00:00+03:00" || l.Organizer != "ada@gmail.com" || len(l.Attendees) != 1 || l.Attendees[0].Response != "needs-action" {
		t.Errorf("lunch = %+v", l)
	}
	if trip := events[2]; !trip.AllDay || trip.Start != "2026-10-23" || trip.End != "2026-10-26" {
		t.Errorf("trip = %+v", trip)
	}

	if e, err := b.Event(ctx, ada, "lunch"); err != nil || e.Title != "Lunch" {
		t.Errorf("event = %+v, %v", e, err)
	}
	if _, err := b.Event(ctx, ada, "gone"); err == nil || !strings.Contains(err.Error(), "there is no event gone in the calendar Ada") {
		t.Errorf("a missing event: %v", err)
	}

	str := func(s string) *string { return &s }
	start, end := Time{Time: time.Date(2026, 10, 22, 10, 0, 0, 0, istanbul)}, Time{Time: time.Date(2026, 10, 22, 11, 0, 0, 0, istanbul)}
	e, err := b.Create(ctx, ada, Change{Title: str("Dentist"), Start: &start, End: &end, Zone: istanbul})
	if err != nil || e.ID != "new1" || e.Title != "Dentist" || e.Start != "2026-10-22T10:00:00+03:00" {
		t.Errorf("created = %+v, %v", e, err)
	}
	if body, q := f.bodies[0], f.queries[len(f.queries)-1]; body != `{"end":{"date":null,"dateTime":"2026-10-22T11:00:00+03:00","timeZone":"Europe/Istanbul"},`+
		`"start":{"date":null,"dateTime":"2026-10-22T10:00:00+03:00","timeZone":"Europe/Istanbul"},"summary":"Dentist"}` || q.Get("sendUpdates") != "none" {
		t.Errorf("create = %s %v", body, q)
	}

	day, next := Time{Time: time.Date(2026, 10, 24, 0, 0, 0, 0, time.UTC), AllDay: true}, Time{Time: time.Date(2026, 10, 25, 0, 0, 0, 0, time.UTC), AllDay: true}
	if e, err := b.Update(ctx, ada, "lunch", Change{Location: str(""), Start: &day, End: &next}); err != nil || !e.AllDay || e.Start != "2026-10-24" || e.Location != "" {
		t.Errorf("updated = %+v, %v", e, err)
	}
	if body := f.bodies[1]; body != `{"end":{"date":"2026-10-25","dateTime":null},"location":"","start":{"date":"2026-10-24","dateTime":null}}` {
		t.Errorf("update = %s", body)
	}
	if _, err := b.Update(ctx, ada, "gone", Change{Title: str("x")}); err == nil || !strings.Contains(err.Error(), "there is no event gone") {
		t.Errorf("updating a missing event: %v", err)
	}

	// Calendars it may only read, and those it can't see.
	if cals, err := b.Calendars(ctx); err != nil || len(cals) != 2 {
		t.Errorf("calendars = %v, %v", cals, err)
	}
	none, _ := New(Google, map[string]string{FieldKey: testKey(t), FieldCalendars: "nope@gmail.com"}, f.Client())
	if _, err := none.Calendars(ctx); err == nil || !strings.Contains(err.Error(), "can't see any of the calendars") || !strings.Contains(err.Error(), serviceAccount) {
		t.Errorf("none shared: %v", err)
	}
	off, _ := New(Google, map[string]string{FieldKey: testKey(t), FieldCalendars: "off@gmail.com"}, f.Client())
	if _, _, err := off.Available(ctx); err == nil || !strings.Contains(err.Error(), "turn it on at https://console.cloud.google.com/apis/library/calendar-json.googleapis.com") {
		t.Errorf("the API turned off: %v", err)
	}
	f.rejected = true
	gone, _ := New(Google, map[string]string{FieldKey: testKey(t), FieldCalendars: "ada@gmail.com"}, f.Client())
	if _, _, err := gone.Available(ctx); err == nil || !strings.Contains(err.Error(), "Google rejected the service account key (Invalid JWT Signature)") {
		t.Errorf("a deleted key: %v", err)
	}
	if _, err := New(Google, map[string]string{FieldKey: "{}", FieldCalendars: "ada@gmail.com"}, nil); err == nil {
		t.Error("a key that isn't one worked")
	}
	if _, err := New(Google, map[string]string{FieldKey: testKey(t)}, nil); err == nil {
		t.Error("no calendars worked")
	}
}
