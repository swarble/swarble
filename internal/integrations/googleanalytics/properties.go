package googleanalytics

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/swarble/swarble/internal/i18n"
)

// listAll reads every page of a list of the Admin API at path, whose items
// are in field.
func listAll[T any](ctx context.Context, c *Client, path, field string) ([]T, error) {
	var out []T
	token := ""
	// 50 pages of 200 are more than any property has.
	for range 50 {
		q := url.Values{"pageSize": {"200"}}
		if token != "" {
			q.Set("pageToken", token)
		}
		var page map[string]json.RawMessage
		if err := c.do(ctx, adminAPI, http.MethodGet, adminURL+path+"?"+q.Encode(), nil, &page); err != nil {
			return nil, err
		}
		if raw := page[field]; len(raw) > 0 {
			var items []T
			if err := json.Unmarshal(raw, &items); err != nil {
				return nil, i18n.Errorf("the answer of the %s can't be read: %v", adminAPI.name, err)
			}
			out = append(out, items...)
		}
		token = ""
		json.Unmarshal(page["nextPageToken"], &token)
		if token == "" {
			break
		}
	}
	return out, nil
}

// Property is a property the service account can see.
type Property struct {
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Account   string `json:"account,omitempty"`
	AccountID string `json:"account_id,omitempty"`
	// Kind is "rollup" or "subproperty" for those, empty for an ordinary
	// property.
	Kind     string `json:"kind,omitempty"`
	TimeZone string `json:"time_zone,omitempty"`
	Currency string `json:"currency,omitempty"`
	// Problem says why agents can't read it.
	Problem string `json:"problem,omitempty"`
}

// kind is what a property's type says about it.
func kind(propertyType string) string {
	switch propertyType {
	case "PROPERTY_TYPE_ROLLUP":
		return "rollup"
	case "PROPERTY_TYPE_SUBPROPERTY":
		return "subproperty"
	}
	return ""
}

// Properties lists the properties the service account can see, by
// account.
func (c *Client) Properties(ctx context.Context) ([]Property, error) {
	type summary struct {
		Account     string `json:"account"`
		DisplayName string `json:"displayName"`
		Properties  []struct {
			Property     string `json:"property"`
			DisplayName  string `json:"displayName"`
			PropertyType string `json:"propertyType"`
		} `json:"propertySummaries"`
	}
	sums, err := listAll[summary](ctx, c, "/accountSummaries", "accountSummaries")
	if err != nil {
		return nil, err
	}
	out := []Property{}
	for _, s := range sums {
		for _, p := range s.Properties {
			out = append(out, Property{ID: strings.TrimPrefix(p.Property, "properties/"), Name: p.DisplayName, Account: s.DisplayName,
				AccountID: strings.TrimPrefix(s.Account, "accounts/"), Kind: kind(p.PropertyType)})
		}
	}
	return out, nil
}

// rawProperty is a property as the Admin API gives it.
type rawProperty struct {
	Name             string `json:"name"`
	DisplayName      string `json:"displayName"`
	PropertyType     string `json:"propertyType"`
	Account          string `json:"account"`
	Parent           string `json:"parent"`
	IndustryCategory string `json:"industryCategory"`
	TimeZone         string `json:"timeZone"`
	CurrencyCode     string `json:"currencyCode"`
	ServiceLevel     string `json:"serviceLevel"`
	CreateTime       string `json:"createTime"`
}

func (c *Client) rawProperty(ctx context.Context, id string) (rawProperty, error) {
	var p rawProperty
	err := c.do(ctx, adminAPI, http.MethodGet, adminURL+"/properties/"+id, nil, &p)
	return p, err
}

func (p rawProperty) property(id string) Property {
	return Property{ID: id, Name: p.DisplayName, AccountID: strings.TrimPrefix(cmp.Or(p.Account, p.Parent), "accounts/"), Kind: kind(p.PropertyType),
		TimeZone: p.TimeZone, Currency: p.CurrencyCode}
}

// Property returns the property id, with its time zone and currency.
func (c *Client) Property(ctx context.Context, id string) (Property, error) {
	p, err := c.rawProperty(ctx, id)
	if err != nil {
		return Property{}, err
	}
	return p.property(id), nil
}

// Details is a property with its settings: what get_property answers.
type Details struct {
	Property
	Industry string `json:"industry,omitempty"`
	// Level is "standard", or "360" for Google Analytics 360.
	Level            string     `json:"level,omitempty"`
	Created          string     `json:"created,omitempty"`
	Streams          []Stream   `json:"streams"`
	KeyEvents        []KeyEvent `json:"key_events"`
	CustomDimensions []Custom   `json:"custom_dimensions"`
	CustomMetrics    []Custom   `json:"custom_metrics"`
	// Notes say what couldn't be read.
	Notes []string `json:"notes,omitempty"`
}

// Stream is where a property's data comes from: a website, or an Android
// or iOS app.
type Stream struct {
	// ID is what the streamId dimension says.
	ID            string `json:"id"`
	Name          string `json:"name"`
	Kind          string `json:"kind"` // web, android or ios
	MeasurementID string `json:"measurement_id,omitempty"`
	URL           string `json:"url,omitempty"`
	Package       string `json:"package,omitempty"`
	BundleID      string `json:"bundle_id,omitempty"`
}

// KeyEvent is an event the property counts as a key event (a conversion).
type KeyEvent struct {
	Event string `json:"event"`
	// Counting is "once per event" or "once per session".
	Counting string `json:"counting,omitempty"`
	Custom   bool   `json:"custom,omitempty"`
}

// Custom is a custom dimension or metric of a property.
type Custom struct {
	// APIName is what reports call it, like customEvent:plan.
	APIName     string `json:"api_name"`
	Name        string `json:"name"`
	Scope       string `json:"scope"`          // event, user or item
	Unit        string `json:"unit,omitempty"` // a metric's: standard, currency, seconds…
	Description string `json:"description,omitempty"`
}

// customAPIName is what reports call a custom definition of parameter in
// scope.
func customAPIName(scope, parameter string) string {
	switch scope {
	case "USER":
		return "customUser:" + parameter
	case "ITEM":
		return "customItem:" + parameter
	}
	return "customEvent:" + parameter
}

// Details returns the property id with its data streams, key events and
// custom dimensions and metrics. What of them can't be read is in Notes.
func (c *Client) Details(ctx context.Context, id string) (Details, error) {
	type stream struct {
		Name        string `json:"name"`
		Type        string `json:"type"`
		DisplayName string `json:"displayName"`
		Web         *struct {
			MeasurementID string `json:"measurementId"`
			DefaultURI    string `json:"defaultUri"`
		} `json:"webStreamData"`
		Android *struct {
			PackageName string `json:"packageName"`
		} `json:"androidAppStreamData"`
		IOS *struct {
			BundleID string `json:"bundleId"`
		} `json:"iosAppStreamData"`
	}
	type keyEvent struct {
		EventName      string `json:"eventName"`
		Custom         bool   `json:"custom"`
		CountingMethod string `json:"countingMethod"`
	}
	type custom struct {
		ParameterName   string `json:"parameterName"`
		DisplayName     string `json:"displayName"`
		Description     string `json:"description"`
		Scope           string `json:"scope"`
		MeasurementUnit string `json:"measurementUnit"`
	}
	var (
		p         rawProperty
		streams   []stream
		keyEvents []keyEvent
		dims, ms  []custom
		errs      [5]error
		wg        sync.WaitGroup
	)
	base := "/properties/" + id
	wg.Go(func() { p, errs[0] = c.rawProperty(ctx, id) })
	wg.Go(func() { streams, errs[1] = listAll[stream](ctx, c, base+"/dataStreams", "dataStreams") })
	wg.Go(func() { keyEvents, errs[2] = listAll[keyEvent](ctx, c, base+"/keyEvents", "keyEvents") })
	wg.Go(func() { dims, errs[3] = listAll[custom](ctx, c, base+"/customDimensions", "customDimensions") })
	wg.Go(func() { ms, errs[4] = listAll[custom](ctx, c, base+"/customMetrics", "customMetrics") })
	wg.Wait()
	if errs[0] != nil {
		return Details{}, errs[0]
	}
	d := Details{Property: p.property(id), Industry: lower(strings.TrimPrefix(p.IndustryCategory, "INDUSTRY_CATEGORY_")), Streams: []Stream{},
		KeyEvents: []KeyEvent{}, CustomDimensions: []Custom{}, CustomMetrics: []Custom{}}
	if d.Industry == "unspecified" {
		d.Industry = ""
	}
	switch p.ServiceLevel {
	case "GOOGLE_ANALYTICS_STANDARD":
		d.Level = "standard"
	case "GOOGLE_ANALYTICS_360":
		d.Level = "360"
	}
	if len(p.CreateTime) >= 10 {
		d.Created = p.CreateTime[:10]
	}
	for i, what := range []string{"", "data streams", "key events", "custom dimensions", "custom metrics"} {
		if errs[i] != nil {
			d.Notes = append(d.Notes, fmt.Sprintf("Its %s can't be read. %v", what, errs[i]))
		}
	}
	for _, s := range streams {
		out := Stream{ID: s.Name[strings.LastIndex(s.Name, "/")+1:], Name: s.DisplayName}
		switch {
		case s.Web != nil:
			out.Kind, out.MeasurementID, out.URL = "web", s.Web.MeasurementID, s.Web.DefaultURI
		case s.Android != nil:
			out.Kind, out.Package = "android", s.Android.PackageName
		case s.IOS != nil:
			out.Kind, out.BundleID = "ios", s.IOS.BundleID
		default:
			out.Kind = lower(strings.TrimSuffix(s.Type, "_DATA_STREAM"))
		}
		d.Streams = append(d.Streams, out)
	}
	for _, k := range keyEvents {
		e := KeyEvent{Event: k.EventName, Custom: k.Custom}
		switch k.CountingMethod {
		case "ONCE_PER_EVENT":
			e.Counting = "once per event"
		case "ONCE_PER_SESSION":
			e.Counting = "once per session"
		}
		d.KeyEvents = append(d.KeyEvents, e)
	}
	for _, x := range dims {
		d.CustomDimensions = append(d.CustomDimensions, Custom{APIName: customAPIName(x.Scope, x.ParameterName), Name: x.DisplayName,
			Scope: lower(x.Scope), Description: x.Description})
	}
	for _, x := range ms {
		d.CustomMetrics = append(d.CustomMetrics, Custom{APIName: customAPIName(x.Scope, x.ParameterName), Name: x.DisplayName,
			Scope: lower(x.Scope), Unit: lower(x.MeasurementUnit), Description: x.Description})
	}
	return d, nil
}

// lower turns an API's enum into words: TYPE_CURRENCY → "type currency".
func lower(s string) string {
	return strings.ToLower(strings.ReplaceAll(s, "_", " "))
}
