package googleanalytics

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// What run_report and run_realtime_report take, and how it becomes a
// report as the Data API takes it: date ranges, filters in a simple form
// or in Google's own, and orders.

// DateRange is a range of days of a report: dates as YYYY-MM-DD, or as
// today, yesterday or NdaysAgo.
type DateRange struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
	Name      string `json:"name,omitempty"`
}

var datePattern = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2}|today|yesterday|[0-9]{1,4}daysAgo)$`)

// normalizeDate checks a date of a report, given as GA takes it.
func normalizeDate(s string) (string, error) {
	d := strings.TrimSpace(s)
	switch l := strings.ToLower(d); {
	case l == "today" || l == "yesterday":
		d = l
	case strings.HasSuffix(l, "daysago"):
		d = strings.TrimSuffix(l, "daysago") + "daysAgo"
	}
	if !datePattern.MatchString(d) {
		return "", fmt.Errorf("%q isn't a date: give YYYY-MM-DD, today, yesterday or NdaysAgo, like 28daysAgo", s)
	}
	if len(d) == 10 && d[4] == '-' {
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			return "", fmt.Errorf("%q isn't a date: give YYYY-MM-DD", s)
		}
	}
	return d, nil
}

// dateRanges are the date ranges of a report as GA takes them: the last
// 28 days without any.
func dateRanges(in []DateRange) ([]gaDateRange, error) {
	if len(in) == 0 {
		return []gaDateRange{{StartDate: "28daysAgo", EndDate: "yesterday"}}, nil
	}
	if len(in) > 2 {
		return nil, errors.New("give at most 2 date ranges: the period, and the one to compare it with")
	}
	out := make([]gaDateRange, 0, len(in))
	for _, r := range in {
		if strings.TrimSpace(r.StartDate) == "" {
			return nil, errors.New("each date range needs a start_date")
		}
		start, err := normalizeDate(r.StartDate)
		if err != nil {
			return nil, err
		}
		end := "today"
		if strings.TrimSpace(r.EndDate) != "" {
			if end, err = normalizeDate(r.EndDate); err != nil {
				return nil, err
			}
		}
		out = append(out, gaDateRange{StartDate: start, EndDate: end, Name: strings.TrimSpace(r.Name)})
	}
	return out, nil
}

// day is a date of a report in the property's time zone on now: "7daysAgo"
// → "2026-10-16".
func day(d string, now time.Time) string {
	switch {
	case d == "today":
	case d == "yesterday":
		now = now.AddDate(0, 0, -1)
	case strings.HasSuffix(d, "daysAgo"):
		n, err := strconv.Atoi(strings.TrimSuffix(d, "daysAgo"))
		if err != nil {
			return d
		}
		now = now.AddDate(0, 0, -n)
	default:
		return d
	}
	return now.Format(time.DateOnly)
}

// text is a value given as a string, or as a number or a boolean.
type text string

func (t *text) UnmarshalJSON(b []byte) error {
	var s string
	if json.Unmarshal(b, &s) == nil {
		*t = text(s)
		return nil
	}
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch v.(type) {
	case float64, bool:
		*t = text(bytes.TrimSpace(b))
		return nil
	}
	return errors.New("give a string")
}

// dimensionCondition is one condition on a dimension of the simple form
// of a filter.
type dimensionCondition struct {
	Field         string `json:"field"`
	Match         string `json:"match"`
	Value         text   `json:"value"`
	Values        []text `json:"values"`
	Not           bool   `json:"not"`
	CaseSensitive bool   `json:"case_sensitive"`
}

// metricCondition is one condition on a metric of the simple form of a
// filter.
type metricCondition struct {
	Field string      `json:"field"`
	Op    string      `json:"op"`
	Value json.Number `json:"value"`
}

var matchTypes = map[string]string{
	"exact": "EXACT", "contains": "CONTAINS", "begins_with": "BEGINS_WITH", "ends_with": "ENDS_WITH", "regex": "PARTIAL_REGEXP",
	"full_regex": "FULL_REGEXP",
}

var operations = map[string]string{
	"=": "EQUAL", "==": "EQUAL", "!=": "EQUAL", ">": "GREATER_THAN", ">=": "GREATER_THAN_OR_EQUAL", "<": "LESS_THAN", "<=": "LESS_THAN_OR_EQUAL",
}

// filterExpression is a filter of a report as GA takes it, its
// FilterExpression: one given as such goes as it is; a list of conditions
// in the simple form (or one of them) becomes their AND.
func filterExpression(raw json.RawMessage, metrics bool) (json.RawMessage, error) {
	raw = bytes.TrimSpace(raw)
	arg := "dimension_filter"
	if metrics {
		arg = "metric_filter"
	}
	if len(raw) == 0 || string(raw) == "null" || string(raw) == "[]" || string(raw) == "{}" {
		return nil, nil
	}
	if raw[0] == '"' {
		// Some clients send an object as JSON text.
		var s string
		if json.Unmarshal(raw, &s) == nil && strings.TrimSpace(s) != "" {
			return filterExpression(json.RawMessage(s), metrics)
		}
	}
	if raw[0] == '{' {
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil {
			return nil, fmt.Errorf("%s: %v", arg, err)
		}
		for _, k := range []string{"filter", "andGroup", "orGroup", "notExpression", "and_group", "or_group", "not_expression"} {
			if _, ok := obj[k]; ok {
				return raw, nil
			}
		}
		if _, ok := obj["field"]; !ok {
			return nil, fmt.Errorf("%s is either Google Analytics' FilterExpression (an object with filter, andGroup, orGroup or notExpression) "+
				"or a list of conditions, like %s", arg, filterExample(metrics))
		}
		raw = append(append([]byte{'['}, raw...), ']')
	}
	if raw[0] != '[' {
		return nil, fmt.Errorf("%s is a list of conditions, like %s", arg, filterExample(metrics))
	}
	var exprs []any
	if metrics {
		var conds []metricCondition
		if err := json.Unmarshal(raw, &conds); err != nil {
			return nil, fmt.Errorf("%s is a list of conditions, like %s: %v", arg, filterExample(metrics), err)
		}
		for _, c := range conds {
			e, err := c.expression()
			if err != nil {
				return nil, err
			}
			exprs = append(exprs, e)
		}
	} else {
		var conds []dimensionCondition
		if err := json.Unmarshal(raw, &conds); err != nil {
			return nil, fmt.Errorf("%s is a list of conditions, like %s: %v", arg, filterExample(metrics), err)
		}
		for _, c := range conds {
			e, err := c.expression()
			if err != nil {
				return nil, err
			}
			exprs = append(exprs, e)
		}
	}
	var out any = map[string]any{"andGroup": map[string]any{"expressions": exprs}}
	if len(exprs) == 1 {
		out = exprs[0]
	}
	return json.Marshal(out)
}

func filterExample(metrics bool) string {
	if metrics {
		return `[{"field": "sessions", "op": ">", "value": 100}]`
	}
	return `[{"field": "country", "match": "exact", "value": "Turkey"}]`
}

func (c dimensionCondition) expression() (any, error) {
	field := strings.TrimSpace(c.Field)
	if field == "" {
		return nil, errors.New("each condition of dimension_filter needs a field, a dimension like country")
	}
	match := strings.ToLower(strings.TrimSpace(c.Match))
	if match == "" {
		match = "exact"
		if len(c.Values) > 0 {
			match = "in_list"
		}
	}
	filter := map[string]any{"fieldName": field}
	switch {
	case match == "in_list":
		values := make([]string, 0, len(c.Values)+1)
		for _, v := range c.Values {
			values = append(values, string(v))
		}
		if c.Value != "" {
			values = append(values, string(c.Value))
		}
		if len(values) == 0 {
			return nil, fmt.Errorf("the condition on %s matches in_list: give its values", field)
		}
		filter["inListFilter"] = map[string]any{"values": values, "caseSensitive": c.CaseSensitive}
	case matchTypes[match] != "":
		if c.Value == "" && match != "exact" {
			return nil, fmt.Errorf("the condition on %s needs a value", field)
		}
		filter["stringFilter"] = map[string]any{"matchType": matchTypes[match], "value": string(c.Value), "caseSensitive": c.CaseSensitive}
	default:
		return nil, fmt.Errorf("the condition on %s: match is exact, contains, begins_with, ends_with, regex, full_regex or in_list, not %q", field, c.Match)
	}
	var e any = map[string]any{"filter": filter}
	if c.Not {
		e = map[string]any{"notExpression": e}
	}
	return e, nil
}

func (c metricCondition) expression() (any, error) {
	field := strings.TrimSpace(c.Field)
	if field == "" {
		return nil, errors.New("each condition of metric_filter needs a field, a metric like sessions")
	}
	op := strings.TrimSpace(c.Op)
	operation := operations[op]
	if operation == "" {
		return nil, fmt.Errorf("the condition on %s: op is >, >=, <, <=, = or !=, not %q", field, c.Op)
	}
	if c.Value == "" {
		return nil, fmt.Errorf("the condition on %s needs a number as its value", field)
	}
	value := map[string]any{}
	if n, err := c.Value.Int64(); err == nil {
		value["int64Value"] = strconv.FormatInt(n, 10)
	} else if f, err := c.Value.Float64(); err == nil {
		value["doubleValue"] = f
	} else {
		return nil, fmt.Errorf("the condition on %s needs a number as its value, not %q", field, c.Value)
	}
	var e any = map[string]any{"filter": map[string]any{"fieldName": field, "numericFilter": map[string]any{"operation": operation, "value": value}}}
	if op == "!=" {
		e = map[string]any{"notExpression": e}
	}
	return e, nil
}

// orderBy orders a report's rows by one of its dimensions or metrics.
type orderBy struct {
	Field     string `json:"field"`
	Metric    string `json:"metric"`
	Dimension string `json:"dimension"`
	Desc      bool   `json:"desc"`
}

// timeDimensions order a report by time when it has one and is given no
// order.
var timeDimensions = []string{"date", "dateHour", "dateHourMinute", "yearMonth", "yearWeek", "isoYearIsoWeek", "year", "minutesAgo"}

// orderBys are the orders of a report as GA takes them. Without any, rows
// come by time when a dimension is one, else by the first metric, largest
// first.
func orderBys(in []orderBy, dims, metrics []string) ([]gaOrderBy, error) {
	byMetric := func(name string, desc bool) gaOrderBy {
		o := gaOrderBy{Desc: desc}
		o.Metric = &struct {
			MetricName string `json:"metricName"`
		}{name}
		return o
	}
	byDimension := func(name string, desc bool) gaOrderBy {
		o := gaOrderBy{Desc: desc}
		o.Dimension = &struct {
			DimensionName string `json:"dimensionName"`
		}{name}
		return o
	}
	if len(in) == 0 {
		for _, d := range dims {
			if slices.Contains(timeDimensions, d) {
				return []gaOrderBy{byDimension(d, false)}, nil
			}
		}
		if len(metrics) > 0 {
			return []gaOrderBy{byMetric(metrics[0], true)}, nil
		}
		return nil, nil
	}
	out := make([]gaOrderBy, 0, len(in))
	for _, o := range in {
		switch m, d, f := strings.TrimSpace(o.Metric), strings.TrimSpace(o.Dimension), strings.TrimSpace(o.Field); {
		case m != "":
			out = append(out, byMetric(m, o.Desc))
		case d != "":
			out = append(out, byDimension(d, o.Desc))
		case slices.Contains(metrics, f):
			out = append(out, byMetric(f, o.Desc))
		case slices.Contains(dims, f) || f == "dateRange": // a report of two date ranges has it
			out = append(out, byDimension(f, o.Desc))
		case f == "":
			return nil, errors.New("each of order_bys needs a field: a dimension or metric of the report")
		default:
			return nil, fmt.Errorf("order_bys: %s isn't a dimension or metric of the report", f)
		}
	}
	return out, nil
}

// names are names given to a tool, without blanks.
func names(in []string) []string {
	var out []string
	for _, n := range in {
		if n = strings.TrimSpace(n); n != "" {
			out = append(out, n)
		}
	}
	return out
}

func gaNames(in []string) []gaName {
	out := make([]gaName, 0, len(in))
	for _, n := range in {
		out = append(out, gaName{Name: n})
	}
	return out
}

// reportArgs are run_report's and run_realtime_report's arguments, and
// check_compatibility's.
type reportArgs struct {
	Property        string          `json:"property"`
	DateRanges      []DateRange     `json:"date_ranges"`
	Dimensions      []string        `json:"dimensions"`
	Metrics         []string        `json:"metrics"`
	DimensionFilter json.RawMessage `json:"dimension_filter"`
	MetricFilter    json.RawMessage `json:"metric_filter"`
	OrderBys        []orderBy       `json:"order_bys"`
	Limit           int             `json:"limit"`
	Offset          int             `json:"offset"`
	KeepEmptyRows   bool            `json:"keep_empty_rows"`
	Totals          bool            `json:"totals"`
	SaveAs          string          `json:"save_as"`
}

// request is the report args ask for, as GA takes it.
func (a reportArgs) request(realtime bool) (reportRequest, error) {
	dims, metrics := names(a.Dimensions), names(a.Metrics)
	if len(metrics) == 0 {
		if !realtime {
			return reportRequest{}, errors.New("give at least one metric, like sessions or totalUsers; get_metadata lists the property's")
		}
		metrics = []string{"activeUsers"}
	}
	req := reportRequest{Dimensions: gaNames(dims), Metrics: gaNames(metrics), ReturnPropertyQuota: true}
	var err error
	if req.DimensionFilter, err = filterExpression(a.DimensionFilter, false); err != nil {
		return reportRequest{}, err
	}
	if req.MetricFilter, err = filterExpression(a.MetricFilter, true); err != nil {
		return reportRequest{}, err
	}
	if req.OrderBys, err = orderBys(a.OrderBys, dims, metrics); err != nil {
		return reportRequest{}, err
	}
	req.Limit = 100
	if a.Limit > 0 {
		req.Limit = min(a.Limit, maxRows)
	}
	if a.Totals {
		req.MetricAggregations = []string{"TOTAL"}
	}
	if realtime {
		return req, nil
	}
	if req.DateRanges, err = dateRanges(a.DateRanges); err != nil {
		return reportRequest{}, err
	}
	req.Offset, req.KeepEmptyRows = max(a.Offset, 0), a.KeepEmptyRows
	return req, nil
}

// hint adds to an error of a report what helps with it.
func hint(err error) error {
	msg := err.Error()
	if strings.Contains(msg, "refused the request") && (strings.Contains(msg, "dimension") || strings.Contains(msg, "metric")) {
		return fmt.Errorf("%w get_metadata lists the property's dimensions and metrics, and check_compatibility says which can go together.", err)
	}
	return err
}
