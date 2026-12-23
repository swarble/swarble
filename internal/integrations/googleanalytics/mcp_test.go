package googleanalytics

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// newConfig is the MCP server's configuration for the properties, at
// 22:30 UTC on 2026-10-22: already the 23rd in Istanbul. Reports are saved
// in a folder of the test's.
func newConfig(t *testing.T, properties string) ServerConfig {
	t.Helper()
	cfg, err := NewConfig(testKey(t), properties)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Dir = t.TempDir()
	cfg.now = func() time.Time { return time.Date(2026, 10, 22, 22, 30, 0, 0, time.UTC) }
	return cfg
}

// callTool runs a tool and returns its answer as JSON.
func callTool(t *testing.T, cfg ServerConfig, name, args string) (string, error) {
	t.Helper()
	out, err := cfg.call(context.Background(), name, json.RawMessage(args))
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	return string(b), nil
}

// sameJSON reports whether two JSON texts hold the same values.
func sameJSON(t *testing.T, got, want string) bool {
	t.Helper()
	var g, w any
	if err := json.Unmarshal([]byte(got), &g); err != nil {
		t.Fatalf("%v: %s", err, got)
	}
	if err := json.Unmarshal([]byte(want), &w); err != nil {
		t.Fatalf("%v: %s", err, want)
	}
	return reflect.DeepEqual(g, w)
}

func TestNewConfig(t *testing.T) {
	cfg, err := NewConfig(testKey(t), "properties/123 456")
	if err != nil || cfg.Properties != "123, 456" || cfg.Client.Account() != serviceAccount {
		t.Errorf("NewConfig = %+v, %v", cfg, err)
	}
	if _, err := NewConfig(testKey(t), "G-ABC123"); err == nil {
		t.Error("NewConfig took a measurement ID")
	}
	if _, err := NewConfig("nope", ""); err == nil || !strings.Contains(err.Error(), "can't be read") {
		t.Errorf("NewConfig of a bad key = %v", err)
	}
}

func TestServe(t *testing.T) {
	f := newFakeGA(t)
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go Serve(context.Background(), inR, outW, newConfig(t, "123, 456"))
	t.Cleanup(func() { inW.Close() })
	out := bufio.NewScanner(outR)
	out.Buffer(nil, 1<<20)
	recv := func() map[string]any {
		t.Helper()
		got := make(chan map[string]any, 1)
		go func() {
			var m map[string]any
			if out.Scan() {
				json.Unmarshal(out.Bytes(), &m)
			}
			got <- m
		}()
		select {
		case m := <-got:
			return m
		case <-time.After(5 * time.Second):
			t.Fatal("no response from the MCP server")
			return nil
		}
	}
	io.WriteString(inW, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{}}}`+"\n")
	result, _ := recv()["result"].(map[string]any)
	instructions, _ := result["instructions"].(string)
	if info, _ := result["serverInfo"].(map[string]any); info["name"] != "swarble-google-analytics" ||
		!strings.Contains(instructions, "as the service account "+serviceAccount) || !strings.Contains(instructions, "for the properties 123, 456 only") {
		t.Errorf("initialize = %v", result)
	}
	io.WriteString(inW, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`+"\n")
	tools, _ := recv()["result"].(map[string]any)["tools"].([]any)
	var names []string
	for _, tool := range tools {
		tm := tool.(map[string]any)
		names = append(names, tm["name"].(string))
		// Every tool only reads, so any can feed an artifact's page.
		if tm["annotations"].(map[string]any)["readOnlyHint"] != true {
			t.Errorf("%s isn't read-only: %v", tm["name"], tm["annotations"])
		}
	}
	if !slices.Equal(names, []string{"list_properties", "get_property", "get_metadata", "run_report", "run_realtime_report", "check_compatibility"}) {
		t.Errorf("tools = %q", names)
	}
	call := func(id int, tool, args string) (string, bool) {
		t.Helper()
		io.WriteString(inW, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":%s}}`, id, tool, args)+"\n")
		res, _ := recv()["result"].(map[string]any)
		content, _ := res["content"].([]any)
		if len(content) == 0 {
			t.Fatalf("%s = %v", tool, res)
		}
		return content[0].(map[string]any)["text"].(string), res["isError"] == true
	}
	// Of two properties, run_report is told which; the model sees why.
	if text, isError := call(3, "run_report", `{"metrics":["sessions"]}`); !isError || text != "give the property: one of 123 (Acme web), 456 (Acme app)" {
		t.Errorf("run_report without a property = %q, %v", text, isError)
	}
	if text, isError := call(4, "run_report", `{"property":"456","metrics":["sessions"]}`); isError || !strings.Contains(text, `"property":"456"`) {
		t.Errorf("run_report = %q, %v", text, isError)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.calls, []string{"456:runReport"}) {
		t.Errorf("Data API calls = %q", f.calls)
	}
}

func TestReportRequest(t *testing.T) {
	f := newFakeGA(t)
	cfg := newConfig(t, "")
	_, err := callTool(t, cfg, "run_report", `{"property": "properties/123",
		"date_ranges": [{"start_date": "7daysAgo", "end_date": "yesterday", "name": "current"}, {"start_date": "14daysago", "end_date": "8daysAgo", "name": "previous"}],
		"dimensions": ["date", "country"], "metrics": ["sessions", "bounceRate"],
		"dimension_filter": [{"field": "country", "match": "in_list", "values": ["Turkey", "Germany"]}, {"field": "pagePath", "match": "begins_with", "value": "/blog/", "not": true}],
		"metric_filter": [{"field": "sessions", "op": ">", "value": 10}, {"field": "bounceRate", "op": "<=", "value": "0.5"}],
		"order_bys": [{"field": "sessions", "desc": true}, {"field": "date"}, {"field": "dateRange"}],
		"limit": 50, "offset": 100, "totals": true}`)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"dateRanges": [{"startDate": "7daysAgo", "endDate": "yesterday", "name": "current"}, {"startDate": "14daysAgo", "endDate": "8daysAgo", "name": "previous"}],
		"dimensions": [{"name": "date"}, {"name": "country"}], "metrics": [{"name": "sessions"}, {"name": "bounceRate"}],
		"dimensionFilter": {"andGroup": {"expressions": [
			{"filter": {"fieldName": "country", "inListFilter": {"values": ["Turkey", "Germany"], "caseSensitive": false}}},
			{"notExpression": {"filter": {"fieldName": "pagePath", "stringFilter": {"matchType": "BEGINS_WITH", "value": "/blog/", "caseSensitive": false}}}}]}},
		"metricFilter": {"andGroup": {"expressions": [
			{"filter": {"fieldName": "sessions", "numericFilter": {"operation": "GREATER_THAN", "value": {"int64Value": "10"}}}},
			{"filter": {"fieldName": "bounceRate", "numericFilter": {"operation": "LESS_THAN_OR_EQUAL", "value": {"doubleValue": 0.5}}}}]}},
		"orderBys": [{"desc": true, "metric": {"metricName": "sessions"}}, {"dimension": {"dimensionName": "date"}}, {"dimension": {"dimensionName": "dateRange"}}],
		"limit": 50, "offset": 100, "metricAggregations": ["TOTAL"], "returnPropertyQuota": true}`
	if len(f.bodies) != 1 || f.calls[0] != "123:runReport" || !sameJSON(t, f.bodies[0], want) {
		t.Errorf("request %q = %s", f.calls, f.bodies)
	}

	// The only property, the last 28 days, Google's own FilterExpression,
	// ordered by the first metric.
	cfg = newConfig(t, "456")
	f.calls, f.bodies = nil, nil
	_, err = callTool(t, cfg, "run_report", `{"dimensions": ["sessionDefaultChannelGroup"], "metrics": ["sessions"],
		"dimension_filter": {"orGroup": {"expressions": [{"filter": {"fieldName": "country", "stringFilter": {"value": "Turkey"}}}]}},
		"metric_filter": {"field": "sessions", "op": "!=", "value": 0}}`)
	if err != nil {
		t.Fatal(err)
	}
	want = `{"dateRanges": [{"startDate": "28daysAgo", "endDate": "yesterday"}], "dimensions": [{"name": "sessionDefaultChannelGroup"}], "metrics": [{"name": "sessions"}],
		"dimensionFilter": {"orGroup": {"expressions": [{"filter": {"fieldName": "country", "stringFilter": {"value": "Turkey"}}}]}},
		"metricFilter": {"notExpression": {"filter": {"fieldName": "sessions", "numericFilter": {"operation": "EQUAL", "value": {"int64Value": "0"}}}}},
		"orderBys": [{"desc": true, "metric": {"metricName": "sessions"}}], "limit": 100, "returnPropertyQuota": true}`
	if len(f.bodies) != 1 || f.calls[0] != "456:runReport" || !sameJSON(t, f.bodies[0], want) {
		t.Errorf("request %q = %s", f.calls, f.bodies)
	}

	// Realtime: activeUsers by default, by minutes ago.
	f.calls, f.bodies = nil, nil
	if _, err := callTool(t, cfg, "run_realtime_report", `{"property": "Acme app", "dimensions": ["minutesAgo"], "limit": 20000, "offset": 5,
		"date_ranges": [{"start_date": "today"}], "dimension_filter": [{"field": "country", "value": 90}]}`); err != nil {
		t.Fatal(err)
	}
	want = `{"dimensions": [{"name": "minutesAgo"}], "metrics": [{"name": "activeUsers"}],
		"dimensionFilter": {"filter": {"fieldName": "country", "stringFilter": {"matchType": "EXACT", "value": "90", "caseSensitive": false}}},
		"orderBys": [{"dimension": {"dimensionName": "minutesAgo"}}], "limit": 10000, "returnPropertyQuota": true}`
	if len(f.bodies) != 1 || f.calls[0] != "456:runRealtimeReport" || !sameJSON(t, f.bodies[0], want) {
		t.Errorf("request %q = %s", f.calls, f.bodies)
	}

	// What is wrong with the arguments is said before anything is asked.
	f.calls = nil
	for args, want := range map[string]string{
		`{"metrics": []}`: "give at least one metric",
		`{"metrics": ["sessions"], "date_ranges": [{"start_date": "a"}, {"start_date": "b"}, {"start_date": "c"}]}`: "at most 2 date ranges",
		`{"metrics": ["sessions"], "date_ranges": [{"start_date": "last week"}]}`:                                   `"last week" isn't a date`,
		`{"metrics": ["sessions"], "date_ranges": [{"start_date": "2026-02-30"}]}`:                                  `"2026-02-30" isn't a date`,
		`{"metrics": ["sessions"], "date_ranges": [{"end_date": "today"}]}`:                                         "needs a start_date",
		`{"metrics": ["sessions"], "dimension_filter": [{"field": "country", "match": "like", "value": "x"}]}`:      "match is exact, contains",
		`{"metrics": ["sessions"], "dimension_filter": [{"match": "exact", "value": "x"}]}`:                         "needs a field",
		`{"metrics": ["sessions"], "dimension_filter": {"country": "Turkey"}}`:                                      "FilterExpression",
		`{"metrics": ["sessions"], "metric_filter": [{"field": "sessions", "op": "~", "value": 1}]}`:                "op is >, >=",
		`{"metrics": ["sessions"], "order_bys": [{"field": "country"}]}`:                                            "country isn't a dimension or metric of the report",
	} {
		if _, err := callTool(t, cfg, "run_report", args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("run_report %s = %v, want %q", args, err, want)
		}
	}
	if len(f.calls) != 0 {
		t.Errorf("Data API calls = %q", f.calls)
	}
}

func TestReportAnswer(t *testing.T) {
	f := newFakeGA(t)
	f.report = `{"dimensionHeaders": [{"name": "date"}, {"name": "dateRange"}],
		"metricHeaders": [{"name": "sessions", "type": "TYPE_INTEGER"}, {"name": "bounceRate", "type": "TYPE_FLOAT"}],
		"rows": [{"dimensionValues": [{"value": "20261020"}, {"value": "current"}], "metricValues": [{"value": "120"}, {"value": "0.4512"}]},
			{"dimensionValues": [{"value": "20261013"}, {"value": "previous"}], "metricValues": [{"value": "98"}, {"value": "0.5"}]}],
		"totals": [{"dimensionValues": [{"value": "RESERVED_TOTAL"}, {"value": "current"}], "metricValues": [{"value": "1200"}, {"value": "0.47"}]},
			{"dimensionValues": [{"value": "RESERVED_TOTAL"}, {"value": "previous"}], "metricValues": [{"value": "1000"}, {"value": "0.52"}]}],
		"rowCount": 250,
		"metadata": {"currencyCode": "TRY", "timeZone": "Europe/Istanbul", "subjectToThresholding": true, "dataLossFromOtherRow": true,
			"samplingMetadatas": [{"samplesReadCount": "120000", "samplingSpaceSize": "1000000"}]},
		"propertyQuota": {"tokensPerDay": {"consumed": 12, "remaining": 15000}, "tokensPerHour": {"consumed": 12, "remaining": 3900}}}`
	got, err := callTool(t, newConfig(t, "123"), "run_report", `{"metrics": ["sessions", "bounceRate"], "dimensions": ["date"], "totals": true, "offset": 100,
		"date_ranges": [{"start_date": "7daysAgo", "end_date": "yesterday", "name": "current"}, {"start_date": "2026-10-09", "end_date": "8daysAgo", "name": "previous"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"property": "123",
		"date_ranges": [{"start_date": "2026-10-16", "end_date": "2026-10-22", "name": "current"}, {"start_date": "2026-10-09", "end_date": "2026-10-15", "name": "previous"}],
		"dimensions": ["date", "dateRange"], "metrics": ["sessions", "bounceRate"], "metric_types": ["integer", "float"],
		"rows": [["20261020", "current", 120, 0.4512], ["20261013", "previous", 98, 0.5]],
		"row_count": 250, "next_offset": 102,
		"totals": [{"date_range": "current", "metrics": [1200, 0.47]}, {"date_range": "previous", "metrics": [1000, 0.52]}],
		"currency": "TRY", "time_zone": "Europe/Istanbul",
		"notes": [
			"Sampled: Google Analytics read 12.0% of the events, so the numbers are estimates. A shorter date range or fewer dimensions may avoid sampling.",
			"Thresholds applied: Google Analytics withholds rows with few users to protect their privacy (often with demographics, or with Google signals on), so small numbers may be missing and totals may be lower than in fact.",
			"Some rows are grouped into (other): the report has too many distinct values for Google Analytics' tables. Totals are right, but smaller rows are folded together; fewer dimensions or a shorter date range help.",
			"The property has 15000 tokens of its daily Google Analytics quota left: keep further reports few and small."]}`
	if !sameJSON(t, got, want) {
		t.Errorf("run_report =\n%s\nwant\n%s", got, want)
	}

	// A range to today says its numbers may still grow.
	f.report = `{"dimensionHeaders": [], "metricHeaders": [{"name": "sessions", "type": "TYPE_INTEGER"}], "rows": [{"metricValues": [{"value": "5"}]}],
		"rowCount": 1, "metadata": {"timeZone": "Europe/Istanbul"}}`
	got, err = callTool(t, newConfig(t, "123"), "run_report", `{"metrics": ["sessions"], "date_ranges": [{"start_date": "yesterday"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `"date_ranges":[{"start_date":"2026-10-22","end_date":"2026-10-23"}]`) || !strings.Contains(got, `"rows":[[5]]`) ||
		!strings.Contains(got, "The range ends today") || strings.Contains(got, "next_offset") {
		t.Errorf("run_report to today = %s", got)
	}
}

func TestReportSaved(t *testing.T) {
	f := newFakeGA(t)
	var rows []string
	for i := range 600 {
		rows = append(rows, fmt.Sprintf(`{"dimensionValues": [{"value": "/page-%d"}], "metricValues": [{"value": "%d"}]}`, i, 600-i))
	}
	f.report = `{"dimensionHeaders": [{"name": "pagePath"}], "metricHeaders": [{"name": "screenPageViews", "type": "TYPE_INTEGER"}],
		"rows": [` + strings.Join(rows, ",") + `], "rowCount": 600}`
	cfg := newConfig(t, "")
	var r Report
	got, err := callTool(t, cfg, "run_report", `{"property": "123", "dimensions": ["pagePath"], "metrics": ["screenPageViews"], "limit": 1000}`)
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal([]byte(got), &r)
	if r.Saved != "google-analytics/123-20261022-223000.csv" || len(r.Rows) != 25 || r.RowCount != 600 ||
		!slices.Contains(r.Notes, "All 600 rows returned are in google-analytics/123-20261022-223000.csv, in the company's files; the first 25 are here.") {
		t.Errorf("run_report of 600 rows = %s", got)
	}
	b, _ := os.ReadFile(filepath.Join(cfg.Dir, r.Saved))
	if lines := strings.Split(strings.TrimSpace(string(b)), "\n"); len(lines) != 601 || lines[0] != "pagePath,screenPageViews" || lines[600] != "/page-599,1" {
		t.Errorf("the file has %d lines: %q…", len(lines), lines[:min(2, len(lines))])
	}
	// As the company's other files, people and agents may change it.
	if info, err := os.Stat(filepath.Join(cfg.Dir, r.Saved)); err != nil || info.Mode().Perm() != 0o660 {
		t.Errorf("the file = %v, %v", info, err)
	}

	// A name of the agent's stays in the folder, whatever it says.
	for saveAs, want := range map[string]string{
		"../October traffic.CSV": "google-analytics/october-traffic.csv",
		"/etc/passwd":            "google-analytics/passwd.csv",
		"..":                     "google-analytics/123-20261022-223000.csv",
	} {
		got, err = callTool(t, cfg, "run_report", `{"property": "123", "dimensions": ["pagePath"], "metrics": ["screenPageViews"], "save_as": `+
			string(must(json.Marshal(saveAs)))+`}`)
		if err != nil {
			t.Fatal(err)
		}
		r = Report{}
		json.Unmarshal([]byte(got), &r)
		if _, err := os.Stat(filepath.Join(cfg.Dir, want)); err != nil || r.Saved != want {
			t.Errorf("run_report saved as %q = %s (%v)", saveAs, r.Saved, err)
		}
	}

	// Without the company's files, a large report can't be saved, and says so.
	cfg.Dir = ""
	if _, err := callTool(t, cfg, "run_report", `{"property": "123", "dimensions": ["pagePath"], "metrics": ["screenPageViews"], "limit": 1000}`); err == nil ||
		!strings.Contains(err.Error(), "could not save the report in the company's files") {
		t.Errorf("run_report without a folder = %v", err)
	}
}

func TestPropertyScope(t *testing.T) {
	f := newFakeGA(t)
	cfg := newConfig(t, "123, 999")
	for _, tc := range []struct{ tool, args string }{
		{"run_report", `{"property": "456", "metrics": ["sessions"]}`},
		{"run_realtime_report", `{"property": "properties/456"}`},
		{"get_property", `{"property": "https://analytics.google.com/analytics/web/#/p456/reports"}`},
		{"get_metadata", `{"property": "456"}`},
		{"check_compatibility", `{"property": "456", "metrics": ["sessions"]}`},
	} {
		_, err := callTool(t, cfg, tc.tool, tc.args)
		if err == nil || err.Error() != "the property 456 isn't one this Google Analytics integration may work on (only 123, 999). "+
			"If it should be, ask the user to add it in Swarble's Settings → Integrations." {
			t.Errorf("%s %s = %v", tc.tool, tc.args, err)
		}
	}
	// By its name, it is found only among those allowed.
	if _, err := callTool(t, cfg, "get_property", `{"property": "Acme app"}`); err == nil || !strings.Contains(err.Error(), `"Acme app" is not a property this integration may work on`) {
		t.Errorf("get_property by the name of another = %v", err)
	}
	if _, err := callTool(t, cfg, "get_property", `{"property": "G-ABC123"}`); err == nil || !strings.Contains(err.Error(), "is a measurement ID") {
		t.Errorf("get_property by a measurement ID = %v", err)
	}
	if len(f.calls) != 0 {
		t.Errorf("Data API calls = %q", f.calls)
	}
	// Without one, the only one it may and can read.
	if _, err := callTool(t, cfg, "run_report", `{"metrics": ["sessions"]}`); err != nil || !slices.Equal(f.calls, []string{"123:runReport"}) {
		t.Errorf("run_report without a property = %v; Data API calls %q", err, f.calls)
	}
	if _, err := callTool(t, newConfig(t, ""), "run_report", `{"metrics": ["sessions"]}`); err == nil ||
		err.Error() != "give the property: one of 123 (Acme web), 456 (Acme app), 789 (Acme everything)" {
		t.Errorf("run_report without a property, of several = %v", err)
	}

	got, err := callTool(t, cfg, "list_properties", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	want := `[{"id": "123", "name": "Acme web", "account": "Acme", "account_id": "1", "time_zone": "Europe/Istanbul", "currency": "TRY"},
		{"id": "999", "problem": "the service account ` + serviceAccount + ` can't see it. Ask the user to add it to the property in Google Analytics, under Admin → Property access management, as a Viewer."}]`
	if !sameJSON(t, got, want) {
		t.Errorf("list_properties = %s", got)
	}

	// Without a list, every property it sees.
	got, err = callTool(t, newConfig(t, ""), "list_properties", `{}`)
	if err != nil || strings.Count(got, `"id"`) != 3 || !strings.Contains(got, `"kind":"rollup"`) {
		t.Errorf("list_properties of all = %s, %v", got, err)
	}
}

func TestToolErrors(t *testing.T) {
	f := newFakeGA(t)
	f.properties = f.properties[:2] // 789 isn't shared with it
	cfg := newConfig(t, "")
	_, err := callTool(t, cfg, "run_report", `{"property": "789", "metrics": ["sessions"]}`)
	if err == nil || err.Error() != "The Google Analytics Data API refused the service account "+serviceAccount+": User does not have sufficient permissions "+
		"for this property. To learn more about Property ID, see https://developers.google.com/analytics/devguides/reporting/data/v1/property-id. "+
		"Add it to the property in Google Analytics, under Admin → Property access management, as a Viewer." {
		t.Errorf("run_report of a property it can't see = %v", err)
	}
	_, err = callTool(t, cfg, "run_report", `{"property": "123", "dimensions": ["fooBar"], "metrics": ["sessions"]}`)
	if err == nil || !strings.HasPrefix(err.Error(), "The Google Analytics Data API refused the request: Field fooBar is not a valid dimension.") ||
		!strings.HasSuffix(err.Error(), "get_metadata lists the property's dimensions and metrics, and check_compatibility says which can go together.") {
		t.Errorf("run_report with a wrong dimension = %v", err)
	}
	_, err = callTool(t, cfg, "run_report", `{"property": "123", "metrics": ["quotaGone"]}`)
	if err == nil || err.Error() != "The Google Analytics Data API's rate limit or the property's quota was reached (Exhausted property tokens per hour "+
		"for a project per property). Try again later." {
		t.Errorf("run_report past the quota = %v", err)
	}
	f.disabled = "data"
	_, err = callTool(t, cfg, "run_report", `{"property": "123", "metrics": ["sessions"]}`)
	if err == nil || err.Error() != "The Google Analytics Data API isn't turned on in the service account's Google Cloud project: "+
		"turn it on at https://console.cloud.google.com/apis/library/analyticsdata.googleapis.com, wait a minute and try again." {
		t.Errorf("run_report without the Data API = %v", err)
	}
	f.disabled = "admin"
	if _, err = callTool(t, cfg, "list_properties", `{}`); err == nil || !strings.Contains(err.Error(), "The Google Analytics Admin API isn't turned on") {
		t.Errorf("list_properties without the Admin API = %v", err)
	}
	if _, err = callTool(t, cfg, "delete_property", `{}`); err == nil {
		t.Error("an unknown tool ran")
	}
}

func TestMetadataAndCompatibility(t *testing.T) {
	newFakeGA(t)
	cfg := newConfig(t, "123")
	got, err := callTool(t, cfg, "get_metadata", `{}`)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"dimensions": [{"api_name": "date", "ui_name": "Date", "category": "Time"}, {"api_name": "country", "ui_name": "Country", "category": "Geography"},
			{"api_name": "customEvent:plan", "ui_name": "Plan", "category": "Custom", "custom": true}],
		"metrics": [{"api_name": "sessions", "ui_name": "Sessions", "category": "Session", "type": "integer"},
			{"api_name": "totalRevenue", "ui_name": "Total revenue", "category": "Revenue", "type": "currency", "blocked": "the service account may not see revenue metrics"}]}`
	if !sameJSON(t, got, want) {
		t.Errorf("get_metadata = %s", got)
	}
	got, err = callTool(t, cfg, "get_metadata", `{"search": "Revenue PURCHASES", "kind": "metrics"}`)
	if err != nil || !sameJSON(t, got, `{"dimensions": [], "metrics": [{"api_name": "totalRevenue", "ui_name": "Total revenue", "category": "Revenue",
		"type": "currency", "blocked": "the service account may not see revenue metrics", "description": "The sum of revenue from purchases, subscriptions, and advertising."}]}`) {
		t.Errorf("get_metadata of revenue = %s, %v", got, err)
	}
	got, err = callTool(t, cfg, "get_metadata", `{"custom_only": true}`)
	if err != nil || !sameJSON(t, got, `{"dimensions": [{"api_name": "customEvent:plan", "ui_name": "Plan", "category": "Custom", "custom": true,
		"description": "An event scoped custom dimension for your event parameter"}], "metrics": []}`) {
		t.Errorf("get_metadata of custom ones = %s, %v", got, err)
	}

	got, err = callTool(t, cfg, "check_compatibility", `{"dimensions": ["itemName", "date"], "metrics": ["sessions", "itemRevenue"]}`)
	if err != nil || !sameJSON(t, got, `{"compatible": false, "incompatible_dimensions": ["itemName"], "incompatible_metrics": ["sessions"]}`) {
		t.Errorf("check_compatibility = %s, %v", got, err)
	}
	got, err = callTool(t, cfg, "check_compatibility", `{"dimensions": ["date"], "metrics": ["itemRevenue"]}`)
	if err != nil || got != `{"compatible":true}` {
		t.Errorf("check_compatibility of those that fit = %s, %v", got, err)
	}
	if _, err = callTool(t, cfg, "check_compatibility", `{}`); err == nil || !strings.Contains(err.Error(), "give the dimensions and metrics") {
		t.Errorf("check_compatibility of nothing = %v", err)
	}
}
