package googleanalytics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/swarble/swarble/internal/integrations/mcp"
)

// ServerConfig is what the MCP server needs: a client with the service
// account's key, the properties the integration is limited to (none: every
// property the service account sees), and where large reports are saved.
type ServerConfig struct {
	Client     *Client
	Properties string // "123, 456"
	// Dir is the company's files folder, where reports of many rows are
	// saved.
	Dir string
	// now is the time, for tests.
	now func() time.Time
}

// NewConfig is the server configuration for a service account's key and
// the properties it is limited to ("123, 456"; empty for every property it
// sees).
func NewConfig(key, properties string) (ServerConfig, error) {
	properties, err := ParseProperties(properties)
	if err != nil {
		return ServerConfig{}, err
	}
	// A long report can take a while.
	c, err := NewClient(key, &http.Client{Timeout: 90 * time.Second})
	if err != nil {
		return ServerConfig{}, err
	}
	return ServerConfig{Client: c, Properties: properties}, nil
}

func (cfg ServerConfig) clock() time.Time {
	if cfg.now != nil {
		return cfg.now()
	}
	return time.Now()
}

// allowed checks a property a tool was asked about, by its ID: when the
// integration is limited to some properties, it must be one of them.
func (cfg ServerConfig) allowed(id string) error {
	ids := PropertyIDs(cfg.Properties)
	if len(ids) == 0 || slices.Contains(ids, id) {
		return nil
	}
	return fmt.Errorf("the property %s isn't one this Google Analytics integration may work on (only %s). "+
		"If it should be, ask the user to add it in Swarble's Settings → Integrations.", id, strings.Join(ids, ", "))
}

// property is the ID of the property a tool was asked about: by its ID, a
// link to it, or its name. Without one, it is the only property there is.
func (cfg ServerConfig) property(ctx context.Context, p string) (string, error) {
	p = strings.TrimSpace(p)
	ids := PropertyIDs(cfg.Properties)
	if p == "" && len(ids) == 1 {
		return ids[0], nil
	}
	if p != "" {
		if id, err := NormalizeProperty(p); err == nil {
			return id, cfg.allowed(id)
		} else if u := strings.ToUpper(p); strings.HasPrefix(u, "G-") || strings.HasPrefix(u, "UA-") {
			return "", err
		}
	}
	// By its name, or the only one it sees.
	props, err := cfg.visible(ctx)
	if err != nil {
		return "", err
	}
	var all []string
	for _, x := range props {
		if p != "" && strings.EqualFold(x.Name, p) {
			return x.ID, nil
		}
		all = append(all, fmt.Sprintf("%s (%s)", x.ID, x.Name))
	}
	switch {
	case p == "" && len(props) == 1:
		return props[0].ID, nil
	case len(props) == 0:
		return "", fmt.Errorf("the service account %s sees no Google Analytics property this integration may work on. Ask the user to add it to "+
			"the property in Google Analytics, under Admin → Property access management, as a Viewer.", cfg.Client.Account())
	case p == "":
		return "", fmt.Errorf("give the property: one of %s", strings.Join(all, ", "))
	}
	return "", fmt.Errorf("%q is not a property this integration may work on: give the ID of one of %s", p, strings.Join(all, ", "))
}

// visible are the properties the service account sees that the
// integration may work on.
func (cfg ServerConfig) visible(ctx context.Context) ([]Property, error) {
	props, err := cfg.Client.Properties(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(props, func(p Property) bool { return cfg.allowed(p.ID) != nil }), nil
}

// listProperties lists the properties the integration may work on, with
// their time zones and currencies; those it may but the service account
// can't see, with why.
func (cfg ServerConfig) listProperties(ctx context.Context) ([]Property, error) {
	props, err := cfg.visible(ctx)
	if err != nil {
		return nil, err
	}
	for _, id := range PropertyIDs(cfg.Properties) {
		if !slices.ContainsFunc(props, func(p Property) bool { return p.ID == id }) {
			props = append(props, Property{ID: id, Problem: fmt.Sprintf("the service account %s can't see it. Ask the user to add it to the property "+
				"in Google Analytics, under Admin → Property access management, as a Viewer.", cfg.Client.Account())})
		}
	}
	// The time zones and currencies of the first 50, 8 at a time.
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i := range props[:min(len(props), 50)] {
		if props[i].Problem != "" {
			continue
		}
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			if p, err := cfg.Client.Property(ctx, props[i].ID); err == nil {
				props[i].TimeZone, props[i].Currency = p.TimeZone, p.Currency
			}
		})
	}
	wg.Wait()
	return props, nil
}

// Compatibility says whether a report's dimensions and metrics can go
// together, and which can't.
type Compatibility struct {
	Compatible             bool     `json:"compatible"`
	IncompatibleDimensions []string `json:"incompatible_dimensions,omitempty"`
	IncompatibleMetrics    []string `json:"incompatible_metrics,omitempty"`
}

func (cfg ServerConfig) tools() []mcp.Tool {
	scope := ""
	if ids := PropertyIDs(cfg.Properties); len(ids) > 0 {
		scope = fmt.Sprintf(" It may only read the properties %s; the tools refuse others.", strings.Join(ids, ", "))
	}
	readOnly := map[string]any{"readOnlyHint": true, "openWorldHint": true}
	str := func(description string) map[string]any {
		return map[string]any{"type": "string", "description": description}
	}
	list := func(description string) map[string]any {
		return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": description}
	}
	property := str("The property's ID, like 123456789 (list_properties lists them). It can be left out when there is only one.")
	dims := list("Dimensions by API name, like date, sessionDefaultChannelGroup, country, pagePath or eventName; get_metadata lists the property's.")
	dimensionFilter := map[string]any{
		"description": "Only rows whose dimensions match: a list of conditions, all of which must hold, like " +
			`[{"field": "country", "match": "exact", "value": "Turkey"}, {"field": "pagePath", "match": "begins_with", "value": "/blog/"}]. ` +
			`match is exact (the default), contains, begins_with, ends_with, regex (matches anywhere unless anchored), full_regex or in_list (with values); ` +
			`"not": true turns a condition around; case doesn't matter unless case_sensitive is true. Google Analytics' own FilterExpression ` +
			`(with filter, andGroup, orGroup, notExpression) goes as it is, for an OR or anything else.`,
		"anyOf": []any{
			map[string]any{"type": "array", "items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"field":          str("The dimension, by API name."),
					"match":          map[string]any{"type": "string", "enum": []string{"exact", "contains", "begins_with", "ends_with", "regex", "full_regex", "in_list"}},
					"value":          str("The value to match."),
					"values":         list("The values for in_list."),
					"not":            map[string]any{"type": "boolean", "description": "Rows that don't match."},
					"case_sensitive": map[string]any{"type": "boolean"},
				},
				"required": []string{"field"},
			}},
			map[string]any{"type": "object", "description": "Google Analytics' FilterExpression."},
		},
	}
	metricFilter := map[string]any{
		"description": `Only rows whose metrics match: a list of conditions, all of which must hold, like [{"field": "sessions", "op": ">", "value": 100}]; ` +
			`op is >, >=, <, <=, = or !=. Google Analytics' own FilterExpression goes as it is.`,
		"anyOf": []any{
			map[string]any{"type": "array", "items": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"field": str("The metric, by API name."),
					"op":    map[string]any{"type": "string", "enum": []string{">", ">=", "<", "<=", "=", "!="}},
					"value": map[string]any{"type": "number"},
				},
				"required": []string{"field", "op", "value"},
			}},
			map[string]any{"type": "object", "description": "Google Analytics' FilterExpression."},
		},
	}
	orders := map[string]any{
		"type": "array",
		"items": map[string]any{
			"type": "object",
			"properties": map[string]any{
				"field": str("A dimension or metric of the report."),
				"desc":  map[string]any{"type": "boolean", "description": "Largest or latest first."},
			},
			"required": []string{"field"},
		},
		"description": "How to order the rows, like [{\"field\": \"sessions\", \"desc\": true}]. Without it, rows come by time when a dimension is " +
			"one (date, yearMonth…), else by the first metric, largest first.",
	}
	date := func(what string) map[string]any {
		return str(what + ": YYYY-MM-DD, or today, yesterday or NdaysAgo (like 28daysAgo), in the property's time zone.")
	}
	return []mcp.Tool{
		{
			Name:  "list_properties",
			Title: "List Google Analytics properties",
			Description: "List the Google Analytics 4 properties the service account can read: each one's ID, name, account, time zone and currency, " +
				"and, for one it may read but can't see, why." + scope,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{}},
			Annotations: readOnly,
		},
		{
			Name:  "get_property",
			Title: "Get a Google Analytics property",
			Description: "Get one property's details: its time zone, currency, industry and level (standard or 360), its data streams (websites with " +
				"their URL and measurement ID, Android and iOS apps), its key events (conversions), and its custom dimensions and metrics with the API " +
				"names reports use (customEvent:plan)." + scope,
			InputSchema: map[string]any{"type": "object", "properties": map[string]any{"property": property}},
			Annotations: readOnly,
		},
		{
			Name:  "get_metadata",
			Title: "List a property's dimensions and metrics",
			Description: "List the dimensions and metrics a property's reports can have, its custom ones too: each one's API name (what run_report " +
				"takes), its name in Google Analytics, category and, for metrics, type. With search, only those whose names, category or description " +
				"have the words, with their descriptions. Look names up here rather than guess them.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"property":    property,
					"search":      str("Words to look for, like \"session\" or \"revenue\"."),
					"kind":        map[string]any{"type": "string", "enum": []string{"dimensions", "metrics", "all"}, "description": "Only dimensions, only metrics, or all (default)."},
					"custom_only": map[string]any{"type": "boolean", "description": "Only the property's custom dimensions and metrics."},
				},
			},
			Annotations: readOnly,
		},
		{
			Name:  "run_report",
			Title: "Run a Google Analytics report",
			Description: fmt.Sprintf("Run a report of a property over one date range, or two to compare (a dateRange dimension then says which each row is of): "+
				"its dimensions and metrics, filtered, ordered and paged. Returns the dimension and metric names, the rows as arrays (dimension values, "+
				"then metric values), row_count (all the rows there are; next_offset when there are more), the totals if asked, the date ranges in "+
				"dates, the property's currency and time zone, and notes on sampling, thresholds, (other) rows and quota that say how far to trust the "+
				"numbers. Over %d rows, or with save_as, all the rows go to a CSV file in the company's files, under %s/ (saved says which), and only "+
				"the first %d come back.%s", maxShown, reportsFolder, shownSaved, scope),
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"property": property,
					"date_ranges": map[string]any{
						"type":     "array",
						"maxItems": 2,
						"items": map[string]any{
							"type": "object",
							"properties": map[string]any{
								"start_date": date("The first day"),
								"end_date":   date("The last day (default today)"),
								"name":       str("A name for it, like \"current\" or \"previous\", which the dateRange dimension shows."),
							},
							"required": []string{"start_date"},
						},
						"description": "One or two date ranges (default: the last 28 days, to yesterday). Two compare periods, like " +
							`[{"start_date": "28daysAgo", "end_date": "yesterday", "name": "current"}, {"start_date": "56daysAgo", "end_date": "29daysAgo", "name": "previous"}].`,
					},
					"dimensions":       dims,
					"metrics":          list("At least one metric by API name, like sessions, totalUsers, screenPageViews, keyEvents or totalRevenue."),
					"dimension_filter": dimensionFilter,
					"metric_filter":    metricFilter,
					"order_bys":        orders,
					"limit":            map[string]any{"type": "integer", "minimum": 1, "maximum": maxRows, "description": "How many rows (default 100, at most 10000)."},
					"offset":           map[string]any{"type": "integer", "minimum": 0, "description": "Rows to skip, for the next page (next_offset)."},
					"keep_empty_rows":  map[string]any{"type": "boolean", "description": "Keep rows whose metrics are all 0 (default false)."},
					"totals":           map[string]any{"type": "boolean", "description": "Also return the metrics' totals over all the rows, for each date range."},
					"save_as": str(fmt.Sprintf("Save all the rows as CSV under this name in the company's files, under %s/, like traffic-october.csv. "+
						"A report saved under the same name before is replaced.", reportsFolder)),
				},
				"required": []string{"metrics"},
			},
			Annotations: readOnly,
		},
		{
			Name:  "run_realtime_report",
			Title: "Run a Google Analytics realtime report",
			Description: "Run a report of a property's last 30 minutes: who is on the site or app now. Realtime reports take fewer dimensions " +
				"(country, city, deviceCategory, platform, unifiedScreenName, eventName, minutesAgo, streamId…) and metrics (activeUsers, " +
				"eventCount, keyEvents, screenPageViews). Returns what run_report does." + scope,
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"property":         property,
					"dimensions":       list("Realtime dimensions by API name, like country or unifiedScreenName."),
					"metrics":          list("Realtime metrics by API name (default activeUsers)."),
					"dimension_filter": dimensionFilter,
					"metric_filter":    metricFilter,
					"order_bys":        orders,
					"limit":            map[string]any{"type": "integer", "minimum": 1, "maximum": maxRows, "description": "How many rows (default 100)."},
					"totals":           map[string]any{"type": "boolean", "description": "Also return the metrics' totals."},
				},
			},
			Annotations: readOnly,
		},
		{
			Name:  "check_compatibility",
			Title: "Check Google Analytics dimensions and metrics",
			Description: "Check that dimensions and metrics can be in one report of a property: Google Analytics refuses some together (like item " +
				"dimensions with session metrics). Returns compatible, and those of them that don't fit with the others.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"property":         property,
					"dimensions":       dims,
					"metrics":          list("Metrics by API name."),
					"dimension_filter": dimensionFilter,
					"metric_filter":    metricFilter,
				},
			},
			Annotations: readOnly,
		},
	}
}

// call runs one tool and returns its JSON output.
func (cfg ServerConfig) call(ctx context.Context, name string, args json.RawMessage) (any, error) {
	switch name {
	case "list_properties":
		return cfg.listProperties(ctx)
	case "get_property":
		var a struct {
			Property string `json:"property"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		id, err := cfg.property(ctx, a.Property)
		if err != nil {
			return nil, err
		}
		return cfg.Client.Details(ctx, id)
	case "get_metadata":
		var a struct {
			Property   string `json:"property"`
			Search     string `json:"search"`
			Kind       string `json:"kind"`
			CustomOnly bool   `json:"custom_only"`
		}
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		id, err := cfg.property(ctx, a.Property)
		if err != nil {
			return nil, err
		}
		md, err := cfg.Client.Metadata(ctx, id)
		if err != nil {
			return nil, err
		}
		return filterMetadata(md, a.Search, a.Kind, a.CustomOnly), nil
	case "run_report", "run_realtime_report":
		var a reportArgs
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		realtime := name == "run_realtime_report"
		req, err := a.request(realtime)
		if err != nil {
			return nil, err
		}
		id, err := cfg.property(ctx, a.Property)
		if err != nil {
			return nil, err
		}
		res, err := cfg.Client.runReport(ctx, id, realtime, req)
		if err != nil {
			return nil, hint(err)
		}
		now := cfg.clock()
		r := newReport(id, res, req.DateRanges, req.Offset, now)
		saveAs := a.SaveAs
		if realtime {
			saveAs = ""
		}
		if err := r.keep(cfg.Dir, saveAs, now); err != nil {
			return nil, err
		}
		return r, nil
	case "check_compatibility":
		var a reportArgs
		if err := mcp.DecodeArgs(args, &a); err != nil {
			return nil, fmt.Errorf("invalid arguments: %v", err)
		}
		dims, metrics := names(a.Dimensions), names(a.Metrics)
		if len(dims)+len(metrics) == 0 {
			return nil, errors.New("give the dimensions and metrics to check")
		}
		req := compatibilityRequest{Dimensions: gaNames(dims), Metrics: gaNames(metrics)}
		var err error
		if req.DimensionFilter, err = filterExpression(a.DimensionFilter, false); err != nil {
			return nil, err
		}
		if req.MetricFilter, err = filterExpression(a.MetricFilter, true); err != nil {
			return nil, err
		}
		id, err := cfg.property(ctx, a.Property)
		if err != nil {
			return nil, err
		}
		badDims, badMetrics, err := cfg.Client.incompatible(ctx, id, req)
		if err != nil {
			return nil, hint(err)
		}
		out := Compatibility{}
		for _, d := range dims {
			if slices.Contains(badDims, d) {
				out.IncompatibleDimensions = append(out.IncompatibleDimensions, d)
			}
		}
		for _, m := range metrics {
			if slices.Contains(badMetrics, m) {
				out.IncompatibleMetrics = append(out.IncompatibleMetrics, m)
			}
		}
		out.Compatible = len(out.IncompatibleDimensions)+len(out.IncompatibleMetrics) == 0
		return out, nil
	}
	return nil, fmt.Errorf("unknown tool %q", name)
}

// filterMetadata keeps the dimensions and metrics of md of kind
// (dimensions, metrics or all) that have the words of search, or are
// custom. Descriptions stay only for a search, or custom ones.
func filterMetadata(md Metadata, search, kind string, customOnly bool) Metadata {
	words := strings.Fields(strings.ToLower(search))
	keep := func(in []Field) []Field {
		out := []Field{}
		for _, f := range in {
			if customOnly && !f.Custom {
				continue
			}
			hay := strings.ToLower(f.APIName + " " + f.UIName + " " + f.Category + " " + f.Description)
			if slices.ContainsFunc(words, func(w string) bool { return !strings.Contains(hay, w) }) {
				continue
			}
			if len(words) == 0 && !customOnly {
				f.Description = ""
			}
			out = append(out, f)
		}
		return out
	}
	out := Metadata{Dimensions: []Field{}, Metrics: []Field{}}
	if kind != "metrics" {
		out.Dimensions = keep(md.Dimensions)
	}
	if kind != "dimensions" {
		out.Metrics = keep(md.Metrics)
	}
	return out
}

// NewServer is the Google Analytics MCP server. Its tools read the
// properties, their settings and reports, as the service account and in
// the properties the integration is limited to; none changes anything.
func NewServer(cfg ServerConfig) mcp.Server {
	scope := "every property it can see"
	if ids := PropertyIDs(cfg.Properties); len(ids) > 0 {
		scope = "the properties " + strings.Join(ids, ", ") + " only"
	}
	return mcp.Server{
		Name:    "swarble-google-analytics",
		Title:   "Google Analytics (Swarble)",
		Version: "1.0.0",
		Instructions: fmt.Sprintf("Read-only access to Google Analytics 4 as the service account %s, set up in Swarble's Settings → Integrations, "+
			"for %s. list_properties and get_property show the properties, their data streams, key events and custom definitions; get_metadata "+
			"lists the dimensions and metrics a property has, by the API names run_report and run_realtime_report take. Nothing here changes "+
			"Google Analytics. When you give numbers, say the property and the dates they are for, and what the report's notes say about "+
			"sampling or thresholds.", cfg.Client.Account(), scope),
		Tools: cfg.tools(),
		Call:  cfg.call,
	}
}

// Serve runs the Google Analytics MCP server over newline-delimited
// JSON-RPC (the stdio transport) until in is closed or ctx is done.
func Serve(ctx context.Context, in io.Reader, out io.Writer, cfg ServerConfig) error {
	return mcp.Serve(ctx, in, out, NewServer(cfg))
}
