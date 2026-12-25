package integrations

import (
	"context"
	"fmt"
	"net/url"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/calendar"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
)

// googleCalendarKind lets agents work on the Google calendars shared with a
// Google Cloud service account.
var googleCalendarKind = Kind{
	Type: calendar.Google,
	Name: "Google Calendar",
	Description: i18n.Mark("Lets agents find and read the events of Google calendars, add events and change them, through a Google Cloud service account " +
		"the calendars are shared with, as far as each is shared. They can't delete events or invite people."),
	Fields: []Field{
		{Key: calendar.FieldKey, Label: i18n.Mark("Service account key"), Kind: "textarea", Secret: true, Required: true,
			Help:    i18n.Mark("The JSON key file of a Google Cloud service account, from its Keys tab, in a project with the Google Calendar API turned on."),
			HelpURL: "https://console.cloud.google.com/iam-admin/serviceaccounts", normalize: calendar.NormalizeKey},
		{Key: calendar.FieldAccount, Label: i18n.Mark("Service account"), Placeholder: "swarble@project.iam.gserviceaccount.com",
			Help: i18n.Mark("The service account's email, which the calendars are shared with. Filled in from the key."), normalize: calendar.NormalizeAccount},
		{Key: calendar.FieldCalendars, Label: i18n.Mark("Calendars"), Placeholder: "you@gmail.com", Required: true, List: true,
			Help: i18n.Mark("Calendar IDs: your Gmail address for your main calendar, or the one under a calendar's Settings → Integrate calendar. Share each " +
				"with the service account, with Make changes to events. Agents reach only these, and add events to the first unless they name another."),
			normalize: calendar.ParseCalendarIDs},
	},
	// "ada@gmail.com, team@group.calendar.google.com"
	summary:     func(lang string, v map[string]string) string { return v[calendar.FieldCalendars] },
	defaultName: func(map[string]string) string { return "Google Calendar" },
	fill: func(v map[string]string) map[string]string {
		if a := calendar.KeyAccount(v[calendar.FieldKey]); a != "" {
			return map[string]string{calendar.FieldAccount: a}
		}
		return nil
	},
	test: func(ctx context.Context, v map[string]string) (TestResult, error) {
		return testCalendar(ctx, calendar.Google, v)
	},
	tools: calendarTools,
	note:  calendarNote,
}

// caldavKind lets agents work on iCloud's calendars, or those of another
// CalDAV server, with an app-specific password.
var caldavKind = Kind{
	Type: calendar.CalDAV,
	Name: "Apple Calendar",
	Description: i18n.Mark("Lets agents find and read the events of iCloud calendars, or those of any CalDAV server such as Fastmail's or Nextcloud's, " +
		"add events and change them, as the account. They can't delete events or invite people."),
	Fields: []Field{
		{Key: calendar.FieldServer, Label: i18n.Mark("Server"), Placeholder: "caldav.icloud.com",
			Help: i18n.Mark("Empty for iCloud. For another service, the CalDAV address its help gives."), normalize: calendar.NormalizeServer},
		{Key: calendar.FieldUsername, Label: i18n.Mark("User name"), Placeholder: "you@icloud.com", Required: true,
			Help: i18n.Mark("For iCloud, your Apple Account's email."), normalize: calendar.NormalizeUsername},
		{Key: calendar.FieldPassword, Label: i18n.Mark("App-specific password"), Secret: true, Required: true,
			Help: i18n.Mark("For iCloud, make one at account.apple.com under Sign-In and Security → App-Specific Passwords. Your Apple Account's own " +
				"password doesn't work here."), HelpURL: "https://account.apple.com/account/manage/section/security", normalize: calendar.NormalizePassword},
		{Key: calendar.FieldCalendars, Label: i18n.Mark("Calendars to work on"), Placeholder: i18n.Mark("Home, Work"), List: true,
			Help: i18n.Mark("Calendar names. Agents reach only these; empty means every calendar of the account."), normalize: calendar.ParseNames},
	},
	// "ada@icloud.com · Home, Work"; "ada on dav.fastmail.com"
	summary: func(lang string, v map[string]string) string {
		who := v[calendar.FieldUsername]
		if server := v[calendar.FieldServer]; server != "" && calendar.HostName(server) != "iCloud" {
			who = i18n.Sprintf(lang, "%s on %s", who, hostOf(server))
		}
		if c := v[calendar.FieldCalendars]; c != "" {
			who += " · " + c
		}
		return who
	},
	// caldav.icloud.com → "iCloud Calendar"; dav.fastmail.com → "Fastmail Calendar"
	defaultName: func(v map[string]string) string { return calendar.HostName(v[calendar.FieldServer]) + " Calendar" },
	test: func(ctx context.Context, v map[string]string) (TestResult, error) {
		return testCalendar(ctx, calendar.CalDAV, v)
	},
	tools: calendarTools,
	note:  calendarNote,
}

// testCalendar connects to the service of a calendar integration of kind
// with settings v, and lists the calendars to pick from: every calendar of
// a CalDAV account, a Google integration's own. What it says is in the
// language of ctx (see i18n.Language).
func testCalendar(ctx context.Context, kind string, v map[string]string) (TestResult, error) {
	lang := i18n.Language(ctx)
	b, err := calendar.New(kind, v, nil)
	if err != nil {
		return TestResult{}, err
	}
	cals, missing, err := b.Available(ctx)
	if err != nil {
		return TestResult{}, err
	}
	names := make([]string, 0, len(cals))
	var readOnly []string
	for _, c := range cals {
		names = append(names, c.Name)
		if c.ReadOnly {
			readOnly = append(readOnly, c.Name)
		}
	}
	res := TestResult{Calendars: cals}
	if kind == calendar.Google {
		res.ServiceAccount = b.Account()
		if len(missing) > 0 {
			return TestResult{}, i18n.Errorf("the service account %s can't see %s. In Google Calendar, open each one's Settings and sharing, and under "+
				"Share with specific people add %[1]s with Make changes to events", b.Account(), strings.Join(missing, ", "))
		}
		res.Message = i18n.Sprintf(lang, "Connected to Google Calendar as %s: %s.", b.Account(), strings.Join(names, ", "))
	} else {
		if len(missing) > 0 {
			return TestResult{}, i18n.Errorf("the account has no calendar named %s. Its calendars are %s", either(lang, missing), strings.Join(names, ", "))
		}
		switch len(cals) {
		case 0:
			res.Message = i18n.Sprintf(lang, "Connected to %s as %s, but it has no calendars of events.", b.Where(), b.Account())
		case 1:
			res.Message = i18n.Sprintf(lang, "Connected to %s as %s. It has 1 calendar.", b.Where(), b.Account())
		default:
			res.Message = i18n.Sprintf(lang, "Connected to %s as %s. It has %d calendars.", b.Where(), b.Account(), len(cals))
		}
	}
	if len(readOnly) > 0 {
		res.Message += " " + i18n.Sprintf(lang, "Agents may only read %s.", strings.Join(readOnly, ", "))
	}
	return res, nil
}

// either is one of names, one at least, in language lang: "Home", "Home
// or Work", "Home or Work or Family".
func either(lang string, names []string) string {
	s := names[0]
	for _, n := range names[1:] {
		s = i18n.Sprintf(lang, "%s or %s", s, n)
	}
	return s
}

func calendarTools(in models.Integration, run Run) (mcp.Server, error) {
	cfg, err := calendar.NewConfig(in.Type, in.Settings())
	if err != nil {
		return mcp.Server{}, err
	}
	return calendar.NewServer(cfg), nil
}

// calendarNote tells an agent what it can do with the calendar integration
// in, of Google Calendar or a CalDAV server.
func calendarNote(in models.Integration, server string) string {
	where, who := "Google Calendar", "the service account "+in.Setting(calendar.FieldAccount)
	if in.Type == calendar.CalDAV {
		where, who = calendar.HostName(in.Setting(calendar.FieldServer))+"'s calendars", in.Setting(calendar.FieldUsername)
		if where == "iCloud's calendars" {
			where = "iCloud's calendars (Apple Calendar)"
		}
	}
	note := fmt.Sprintf("Calendar (%s): you work on %s as %s. With the %s tools (list_calendars, search_events, get_event, create_event, "+
		"update_event) you can list the calendars, find the events of a time range or with some words, read them, add events and change their "+
		"title, times, place and notes, one occurrence of a recurring event at a time; they can't delete events or invite people. Times "+
		"without an offset are in the calendar's time zone. Before you add an event, look for one like it, so you don't add it twice.",
		in.Name, where, who, server)
	if c := in.Setting(calendar.FieldCalendars); c != "" {
		note += " You work only on the calendars " + c + "; events go to the first unless you name another."
	}
	return note
}

// hostOf is the host of an address, without its port: "dav.fastmail.com".
func hostOf(address string) string {
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	u, err := url.Parse(address)
	if err != nil {
		return address
	}
	return u.Hostname()
}
