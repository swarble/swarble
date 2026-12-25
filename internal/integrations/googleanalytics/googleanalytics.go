// Package googleanalytics reads Google Analytics 4 as a Google Cloud
// service account that people add to their properties as a Viewer:
// reports through the Google Analytics Data API, and the properties with
// their settings through its Admin API. It backs the Google Analytics
// integration: Swarble uses it to test the settings and list the
// properties to pick from (Check), and serves its MCP server (NewServer)
// to the agents that use one. Nothing in it changes Google Analytics.
package googleanalytics

import (
	"context"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/connect"
)

// Keys of the integration's values.
const (
	// FieldKey is a Google Cloud service account's JSON key, and
	// FieldAccount its email, which is a Viewer of the properties.
	FieldKey     = "service_account_key"
	FieldAccount = "account"
	// FieldProperties are the properties agents work on, and reach only,
	// by their IDs: none for every property the service account sees.
	FieldProperties = "properties"
)

// MaxProperties is how many properties an integration may pick.
const MaxProperties = 50

var (
	propertyID = regexp.MustCompile(`^[0-9]{1,20}$`)
	// propertyInLink is a property's ID in a link to its reports:
	// …/analytics/web/#/p123456789/reports/…, or #/a1w2p123456789/ in
	// older ones.
	propertyInLink = regexp.MustCompile(`(?:^|[^A-Za-z])p([0-9]{1,20})(?:[/?&#]|$)`)
)

// NormalizeProperty turns a property's ID, its name in the API or a link
// to its reports into its ID: "properties/123" and
// "https://analytics.google.com/analytics/web/#/p123/reports" → "123".
func NormalizeProperty(s string) (string, error) {
	p := strings.TrimSpace(s)
	if id := strings.TrimPrefix(p, "properties/"); propertyID.MatchString(id) {
		return id, nil
	}
	if _, fragment, ok := strings.Cut(p, "#"); ok && strings.Contains(p, "analytics.google.com") {
		if m := propertyInLink.FindStringSubmatch(fragment); m != nil {
			return m[1], nil
		}
	}
	switch u := strings.ToUpper(p); {
	case strings.HasPrefix(u, "G-"):
		return "", i18n.Errorf("%s is a measurement ID: give the property's ID, the number under Admin → Property details", p)
	case strings.HasPrefix(u, "UA-"):
		return "", i18n.Errorf("%s is a Universal Analytics property, which Google turned off: give a Google Analytics 4 property's ID", p)
	}
	return "", i18n.Errorf("%q is not a Google Analytics property ID, the number under Admin → Property details, like 123456789", p)
}

// ParseProperties reads property IDs, or links to their reports, separated
// by commas or spaces, and returns their IDs, comma-separated:
// "properties/123 456" → "123, 456".
func ParseProperties(s string) (string, error) {
	ids := []string{}
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == ';' || r == '\n' || r == '\t' }) {
		id, err := NormalizeProperty(p)
		if err != nil {
			return "", err
		}
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	if len(ids) > MaxProperties {
		return "", i18n.Errorf("pick at most %d properties", MaxProperties)
	}
	return strings.Join(ids, ", "), nil
}

// PropertyIDs are the IDs in properties, as ParseProperties writes them.
func PropertyIDs(properties string) []string {
	var out []string
	for _, p := range strings.Split(properties, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Check connects to Google Analytics with the service account key of
// values, through hc (nil for a default client), and lists the properties
// it can see to pick from. The properties picked must be among them, and
// the Data API must answer for one of them. What it says is in the
// language of ctx (see i18n.Language), its errors too.
func Check(ctx context.Context, hc *http.Client, values map[string]string) (connect.Result, error) {
	lang := i18n.Language(ctx)
	key := strings.TrimSpace(values[FieldKey])
	if key == "" {
		return connect.Result{}, i18n.Errorf("choose the service account's JSON key file, or paste it")
	}
	picked, err := ParseProperties(values[FieldProperties])
	if err != nil {
		return connect.Result{}, err
	}
	c, err := NewClient(key, hc)
	if err != nil {
		return connect.Result{}, err
	}
	who := c.Account()
	props, err := c.Properties(ctx)
	if err != nil {
		return connect.Result{}, err
	}
	if len(props) == 0 {
		return connect.Result{}, i18n.Errorf("connected to Google Analytics as %s, but it sees no property yet. In Google Analytics, open each property's "+
			"Admin → Property access management and add %[1]s as a Viewer, then connect again", who)
	}
	visible := map[string]bool{}
	var seen []string
	for _, p := range props {
		visible[p.ID] = true
		if len(seen) < 5 {
			seen = append(seen, fmt.Sprintf("%s (%s)", p.Name, p.ID))
		}
	}
	var missing []string
	for _, id := range PropertyIDs(picked) {
		if !visible[id] {
			missing = append(missing, id)
		}
	}
	switch {
	case len(missing) == 1:
		return connect.Result{}, i18n.Errorf("the service account %s can't see the property %s. In Google Analytics, open Admin → Property access "+
			"management and add %[1]s as a Viewer, or check the ID: it sees %[3]s", who, missing[0], strings.Join(seen, ", "))
	case len(missing) > 1:
		return connect.Result{}, i18n.Errorf("the service account %s can't see the properties %s. In Google Analytics, open Admin → Property access "+
			"management and add %[1]s as a Viewer, or check the IDs: it sees %[3]s", who, strings.Join(missing, ", "), strings.Join(seen, ", "))
	}
	// The Admin API lists them; reports need the Data API too.
	probe := props[0].ID
	if ids := PropertyIDs(picked); len(ids) > 0 {
		probe = ids[0]
	}
	if _, err := c.Metadata(ctx, probe); err != nil {
		return connect.Result{}, err
	}
	res := connect.Result{Fill: map[string]string{FieldAccount: who}, Field: FieldProperties, Choices: []connect.Choice{}}
	for _, p := range props {
		detail := p.Account
		switch p.Kind {
		case "rollup":
			detail = i18n.Sprintf(lang, "%s · roll-up property", p.Account)
		case "subproperty":
			detail = i18n.Sprintf(lang, "%s · subproperty", p.Account)
		}
		res.Choices = append(res.Choices, connect.Choice{ID: p.ID, Name: p.Name, Detail: detail})
	}
	if len(props) == 1 {
		res.Message = i18n.Sprintf(lang, "Connected to Google Analytics as %s. It sees 1 property.", who)
	} else {
		res.Message = i18n.Sprintf(lang, "Connected to Google Analytics as %s. It sees %d properties.", who, len(props))
	}
	return res, nil
}
