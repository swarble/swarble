package googleanalytics

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/swarble/swarble/internal/integrations/connect"
)

const serviceAccount = "swarble@acme-ga.iam.gserviceaccount.com"

// privateKey is made once: making one takes a while.
var privateKey = sync.OnceValue(func() string {
	pk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(pk)
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
})

// testKey is a service account's JSON key, whose token_uri Swarble must
// not use.
func testKey(t *testing.T) string {
	t.Helper()
	b, _ := json.Marshal(map[string]string{
		"type": "service_account", "project_id": "acme-ga", "private_key_id": "k1", "client_email": serviceAccount, "client_id": "1",
		"private_key": privateKey(), "token_uri": "https://evil.example/token",
	})
	return string(b)
}

// gaProperty is a property of the fake, in an account.
type gaProperty struct {
	id, name, typ, account, accountName string
}

// fakeGA is Google's token endpoint, and the Google Analytics Admin and
// Data APIs for the properties the service account sees.
type fakeGA struct {
	*httptest.Server
	mu         sync.Mutex
	properties []gaProperty
	// disabled is the API not turned on: "admin" or "data".
	disabled string
	rejected bool // the key was deleted
	// report is what runReport and runRealtimeReport answer.
	report string
	// calls are the Data API's, as "123:runReport", and their bodies.
	calls  []string
	bodies []string
}

func newFakeGA(t *testing.T) *fakeGA {
	f := &fakeGA{properties: []gaProperty{
		{"123", "Acme web", "PROPERTY_TYPE_ORDINARY", "1", "Acme"},
		{"456", "Acme app", "PROPERTY_TYPE_ORDINARY", "1", "Acme"},
		{"789", "Acme everything", "PROPERTY_TYPE_ROLLUP", "2", "Acme Group"},
	}, report: `{"dimensionHeaders":[],"metricHeaders":[{"name":"sessions","type":"TYPE_INTEGER"}],"rows":[],"rowCount":0}`}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.Close)
	oldToken, oldData, oldAdmin := tokenURL, dataURL, adminURL
	tokenURL, dataURL, adminURL = f.URL+"/token", f.URL+"/data/v1beta", f.URL+"/admin/v1beta"
	t.Cleanup(func() { tokenURL, dataURL, adminURL = oldToken, oldData, oldAdmin })
	return f
}

func (f *fakeGA) visible(id string) bool {
	return slices.ContainsFunc(f.properties, func(p gaProperty) bool { return p.id == id })
}

var dataPath = regexp.MustCompile(`^/data/v1beta/properties/([0-9]+)(/metadata|:runReport|:runRealtimeReport|:checkCompatibility)$`)
var adminPath = regexp.MustCompile(`^/admin/v1beta/properties/([0-9]+)(/dataStreams|/keyEvents|/customDimensions|/customMetrics)?$`)

func (f *fakeGA) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	body, _ := io.ReadAll(r.Body)
	reply := func(status int, js string) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		io.WriteString(w, js)
	}
	if r.URL.Path == "/token" {
		form, _ := url.ParseQuery(string(body))
		parts := strings.Split(form.Get("assertion"), ".")
		var claims struct{ Iss, Aud, Scope string }
		if len(parts) == 3 {
			raw, _ := base64.RawURLEncoding.DecodeString(parts[1])
			json.Unmarshal(raw, &claims)
		}
		if f.rejected || form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || claims.Iss != serviceAccount ||
			claims.Aud != "http://"+r.Host+"/token" || claims.Scope != scope {
			reply(http.StatusBadRequest, `{"error":"invalid_grant","error_description":"Invalid JWT Signature."}`)
			return
		}
		reply(http.StatusOK, `{"access_token":"tok-1","token_type":"Bearer","expires_in":3600}`)
		return
	}
	if r.Header.Get("Authorization") != "Bearer tok-1" {
		reply(http.StatusUnauthorized, `{"error":{"code":401,"message":"Request had invalid authentication credentials.","status":"UNAUTHENTICATED"}}`)
		return
	}
	disabled := func(api, host string) {
		reply(http.StatusForbidden, `{"error":{"code":403,"message":"`+api+` has not been used in project 1 before or it is disabled. Enable it by visiting `+
			`https://console.developers.google.com/apis/api/`+host+`/overview?project=1 then retry.","status":"PERMISSION_DENIED",`+
			`"details":[{"@type":"type.googleapis.com/google.rpc.ErrorInfo","reason":"SERVICE_DISABLED","domain":"googleapis.com"}]}}`)
	}
	noAccess := func() {
		reply(http.StatusForbidden, `{"error":{"code":403,"message":"User does not have sufficient permissions for this property. To learn more about `+
			`Property ID, see https://developers.google.com/analytics/devguides/reporting/data/v1/property-id.","status":"PERMISSION_DENIED"}}`)
	}
	path := r.URL.Path
	switch {
	case strings.HasPrefix(path, "/admin/") && f.disabled == "admin":
		disabled("Google Analytics Admin API", "analyticsadmin.googleapis.com")
	case strings.HasPrefix(path, "/data/") && f.disabled == "data":
		disabled("Google Analytics Data API", "analyticsdata.googleapis.com")
	case path == "/admin/v1beta/accountSummaries":
		// Each account on a page of its own.
		var accounts []string
		for _, p := range f.properties {
			if !slices.Contains(accounts, p.account) {
				accounts = append(accounts, p.account)
			}
		}
		page := 0
		if t := r.URL.Query().Get("pageToken"); t != "" {
			fmt.Sscanf(t, "page-%d", &page)
		}
		if page >= len(accounts) {
			reply(http.StatusOK, `{}`)
			return
		}
		var props []string
		name := ""
		for _, p := range f.properties {
			if p.account == accounts[page] {
				name = p.accountName
				props = append(props, fmt.Sprintf(`{"property":"properties/%s","displayName":%q,"propertyType":%q,"parent":"accounts/%s"}`,
					p.id, p.name, p.typ, p.account))
			}
		}
		next := ""
		if page+1 < len(accounts) {
			next = fmt.Sprintf(`,"nextPageToken":"page-%d"`, page+1)
		}
		reply(http.StatusOK, fmt.Sprintf(`{"accountSummaries":[{"name":"accountSummaries/%s","account":"accounts/%[1]s","displayName":%q,"propertySummaries":[%s]}]%s}`,
			accounts[page], name, strings.Join(props, ","), next))
	case adminPath.MatchString(path):
		m := adminPath.FindStringSubmatch(path)
		if !f.visible(m[1]) {
			noAccess()
			return
		}
		switch m[2] {
		case "":
			i := slices.IndexFunc(f.properties, func(p gaProperty) bool { return p.id == m[1] })
			p := f.properties[i]
			reply(http.StatusOK, fmt.Sprintf(`{"name":"properties/%s","propertyType":%q,"createTime":"2024-03-01T10:00:00.000Z","parent":"accounts/%s",`+
				`"displayName":%q,"industryCategory":"TECHNOLOGY","timeZone":"Europe/Istanbul","currencyCode":"TRY","serviceLevel":"GOOGLE_ANALYTICS_STANDARD",`+
				`"account":"accounts/%[3]s"}`, p.id, p.typ, p.account, p.name))
		case "/dataStreams":
			reply(http.StatusOK, `{"dataStreams":[{"name":"properties/123/dataStreams/111","type":"WEB_DATA_STREAM","displayName":"acme.com",`+
				`"webStreamData":{"measurementId":"G-ABC123","defaultUri":"https://acme.com"}},{"name":"properties/123/dataStreams/222",`+
				`"type":"IOS_APP_DATA_STREAM","displayName":"Acme iOS","iosAppStreamData":{"firebaseAppId":"1:2:ios:3","bundleId":"com.acme.app"}}]}`)
		case "/keyEvents":
			reply(http.StatusOK, `{"keyEvents":[{"name":"properties/123/keyEvents/1","eventName":"purchase","custom":false,"countingMethod":"ONCE_PER_EVENT"},`+
				`{"name":"properties/123/keyEvents/2","eventName":"sign_up","custom":true,"countingMethod":"ONCE_PER_SESSION"}]}`)
		case "/customDimensions":
			reply(http.StatusOK, `{"customDimensions":[{"name":"properties/123/customDimensions/1","parameterName":"plan","displayName":"Plan",`+
				`"description":"The plan of the account","scope":"EVENT"},{"name":"properties/123/customDimensions/2","parameterName":"tier","displayName":"Tier","scope":"USER"}]}`)
		case "/customMetrics":
			reply(http.StatusInternalServerError, `{"error":{"code":500,"message":"Internal error encountered.","status":"INTERNAL"}}`)
		}
	case dataPath.MatchString(path):
		m := dataPath.FindStringSubmatch(path)
		if !f.visible(m[1]) {
			noAccess()
			return
		}
		f.calls = append(f.calls, m[1]+m[2])
		f.bodies = append(f.bodies, string(body))
		switch m[2] {
		case "/metadata":
			reply(http.StatusOK, `{"name":"properties/`+m[1]+`/metadata","dimensions":[`+
				`{"apiName":"date","uiName":"Date","description":"The date of the event, formatted as YYYYMMDD.","category":"Time"},`+
				`{"apiName":"country","uiName":"Country","description":"The country from which the user activity originated.","category":"Geography"},`+
				`{"apiName":"customEvent:plan","uiName":"Plan","description":"An event scoped custom dimension for your event parameter","customDefinition":true,"category":"Custom"}],`+
				`"metrics":[{"apiName":"sessions","uiName":"Sessions","description":"The number of sessions that began on your site or app.","type":"TYPE_INTEGER","category":"Session"},`+
				`{"apiName":"totalRevenue","uiName":"Total revenue","description":"The sum of revenue from purchases, subscriptions, and advertising.",`+
				`"type":"TYPE_CURRENCY","category":"Revenue","blockedReasons":["NO_REVENUE_METRICS"]}]}`)
		case ":runReport", ":runRealtimeReport":
			if strings.Contains(string(body), "fooBar") {
				reply(http.StatusBadRequest, `{"error":{"code":400,"message":"Field fooBar is not a valid dimension. For a list of valid dimensions and metrics, `+
					`see https://developers.google.com/analytics/devguides/reporting/data/v1/api-schema","status":"INVALID_ARGUMENT"}}`)
				return
			}
			if strings.Contains(string(body), "quotaGone") {
				reply(http.StatusTooManyRequests, `{"error":{"code":429,"message":"Exhausted property tokens per hour for a project per property.","status":"RESOURCE_EXHAUSTED"}}`)
				return
			}
			reply(http.StatusOK, f.report)
		case ":checkCompatibility":
			reply(http.StatusOK, `{"dimensionCompatibilities":[{"dimensionMetadata":{"apiName":"itemName"},"compatibility":"INCOMPATIBLE"},`+
				`{"dimensionMetadata":{"apiName":"itemBrand"},"compatibility":"INCOMPATIBLE"}],`+
				`"metricCompatibilities":[{"metricMetadata":{"apiName":"sessions"},"compatibility":"INCOMPATIBLE"}]}`)
		}
	default:
		reply(http.StatusNotFound, `{"error":{"code":404,"message":"Not found","status":"NOT_FOUND"}}`)
	}
}

func TestParseProperties(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"", ""},
		{"123", "123"},
		{"properties/123 456,123", "123, 456"},
		{"https://analytics.google.com/analytics/web/#/p789/reports/intelligenthome, 1", "789, 1"},
		{"https://analytics.google.com/analytics/web/#/a1w2p345/", "345"},
		{"https://analytics.google.com/analytics/web/?authuser=0#/p345?params=x", "345"},
	} {
		got, err := ParseProperties(tc.in)
		if err != nil || got != tc.want {
			t.Errorf("ParseProperties(%q) = %q, %v; want %q", tc.in, got, err, tc.want)
		}
	}
	for in, want := range map[string]string{
		"G-ABC123":                       "is a measurement ID",
		"UA-1234-1":                      "Universal Analytics",
		"acme":                           "is not a Google Analytics property ID",
		"https://analytics.google.com/x": "is not a Google Analytics property ID",
		"123/../456":                     "is not a Google Analytics property ID",
	} {
		if _, err := ParseProperties(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("ParseProperties(%q) = %v, want an error with %q", in, err, want)
		}
	}
	many := make([]string, MaxProperties+1)
	for i := range many {
		many[i] = fmt.Sprint(i + 1)
	}
	if _, err := ParseProperties(strings.Join(many, ",")); err == nil {
		t.Error("too many properties were taken")
	}
	if got := PropertyIDs(" 123, ,456 "); !slices.Equal(got, []string{"123", "456"}) {
		t.Errorf("PropertyIDs = %q", got)
	}
}

func TestCheck(t *testing.T) {
	f := newFakeGA(t)
	ctx := context.Background()
	key := testKey(t)
	res, err := Check(ctx, nil, map[string]string{FieldKey: key})
	if err != nil {
		t.Fatal(err)
	}
	want := connect.Result{
		Message: "Connected to Google Analytics as " + serviceAccount + ". It sees 3 properties.",
		Fill:    map[string]string{FieldAccount: serviceAccount},
		Field:   FieldProperties,
		Choices: []connect.Choice{{ID: "123", Name: "Acme web", Detail: "Acme"}, {ID: "456", Name: "Acme app", Detail: "Acme"},
			{ID: "789", Name: "Acme everything", Detail: "Acme Group · roll-up property"}},
	}
	if got, _ := json.Marshal(res); string(got) != string(must(json.Marshal(want))) {
		t.Errorf("Check = %s", got)
	}
	// The Data API answered for the first property.
	if !slices.Equal(f.calls, []string{"123/metadata"}) {
		t.Errorf("Data API calls = %q", f.calls)
	}

	// Those picked: the Data API is tried on the first.
	f.calls = nil
	if _, err := Check(ctx, nil, map[string]string{FieldKey: key, FieldProperties: "456, 789"}); err != nil || !slices.Equal(f.calls, []string{"456/metadata"}) {
		t.Errorf("Check of 456, 789 = %v; Data API calls %q", err, f.calls)
	}
	_, err = Check(ctx, nil, map[string]string{FieldKey: key, FieldProperties: "456, 999"})
	if err == nil || !strings.Contains(err.Error(), "the service account "+serviceAccount+" can't see the property 999. In Google Analytics, "+
		"open Admin → Property access management and add "+serviceAccount+" as a Viewer, or check the ID: it sees Acme web (123)") {
		t.Errorf("Check of a property it can't see = %v", err)
	}
	if _, err = Check(ctx, nil, map[string]string{FieldKey: key, FieldProperties: "G-ABC123"}); err == nil || !strings.Contains(err.Error(), "measurement ID") {
		t.Errorf("Check of a measurement ID = %v", err)
	}

	f.disabled = "data"
	_, err = Check(ctx, nil, map[string]string{FieldKey: key})
	if err == nil || !strings.Contains(err.Error(), "The Google Analytics Data API isn't turned on in the service account's Google Cloud project: "+
		"turn it on at https://console.cloud.google.com/apis/library/analyticsdata.googleapis.com") {
		t.Errorf("Check without the Data API = %v", err)
	}
	f.disabled = "admin"
	if _, err = Check(ctx, nil, map[string]string{FieldKey: key}); err == nil || !strings.Contains(err.Error(), "analyticsadmin.googleapis.com") {
		t.Errorf("Check without the Admin API = %v", err)
	}
	f.disabled = ""

	f.properties = nil
	_, err = Check(ctx, nil, map[string]string{FieldKey: key})
	if err == nil || !strings.Contains(err.Error(), "but it sees no property yet. In Google Analytics, open each property's Admin → Property access "+
		"management and add "+serviceAccount+" as a Viewer") {
		t.Errorf("Check of an account that sees nothing = %v", err)
	}

	f.rejected = true
	if _, err = Check(ctx, nil, map[string]string{FieldKey: key}); err == nil || !strings.Contains(err.Error(), "Google rejected the service account key (Invalid JWT Signature)") {
		t.Errorf("Check with a deleted key = %v", err)
	}
	if _, err = Check(ctx, nil, map[string]string{}); err == nil || !strings.Contains(err.Error(), "JSON key file") {
		t.Errorf("Check without a key = %v", err)
	}
	if _, err = Check(ctx, nil, map[string]string{FieldKey: "{}"}); err == nil || !strings.Contains(err.Error(), "the service account key can't be read") {
		t.Errorf("Check with a key that isn't one = %v", err)
	}
}

func TestDetails(t *testing.T) {
	newFakeGA(t)
	c, err := NewClient(testKey(t), nil)
	if err != nil {
		t.Fatal(err)
	}
	d, err := c.Details(context.Background(), "123")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(d)
	want := `{"id":"123","name":"Acme web","account_id":"1","time_zone":"Europe/Istanbul","currency":"TRY","industry":"technology","level":"standard",` +
		`"created":"2024-03-01","streams":[{"id":"111","name":"acme.com","kind":"web","measurement_id":"G-ABC123","url":"https://acme.com"},` +
		`{"id":"222","name":"Acme iOS","kind":"ios","bundle_id":"com.acme.app"}],` +
		`"key_events":[{"event":"purchase","counting":"once per event"},{"event":"sign_up","counting":"once per session","custom":true}],` +
		`"custom_dimensions":[{"api_name":"customEvent:plan","name":"Plan","scope":"event","description":"The plan of the account"},` +
		`{"api_name":"customUser:tier","name":"Tier","scope":"user"}],"custom_metrics":[],` +
		`"notes":["Its custom metrics can't be read. The Google Analytics Admin API answered 500: Internal error encountered."]}`
	if string(got) != want {
		t.Errorf("Details =\n%s\nwant\n%s", got, want)
	}
}

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
