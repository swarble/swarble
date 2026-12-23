package googleanalytics

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/swarble/swarble/internal/integrations/companyfiles"
)

// Field is a dimension or a metric a property's reports can have.
type Field struct {
	APIName  string `json:"api_name"`
	UIName   string `json:"ui_name"`
	Category string `json:"category,omitempty"`
	// Type is a metric's: integer, float, seconds, currency…
	Type   string `json:"type,omitempty"`
	Custom bool   `json:"custom,omitempty"`
	// Blocked says why the service account can't see a metric.
	Blocked     string `json:"blocked,omitempty"`
	Description string `json:"description,omitempty"`
}

// Metadata are the dimensions and metrics of a property's reports, its
// custom ones too.
type Metadata struct {
	Dimensions []Field `json:"dimensions"`
	Metrics    []Field `json:"metrics"`
}

// Metadata returns the dimensions and metrics the property id has.
func (c *Client) Metadata(ctx context.Context, id string) (Metadata, error) {
	type field struct {
		APIName          string   `json:"apiName"`
		UIName           string   `json:"uiName"`
		Description      string   `json:"description"`
		Category         string   `json:"category"`
		Type             string   `json:"type"`
		CustomDefinition bool     `json:"customDefinition"`
		BlockedReasons   []string `json:"blockedReasons"`
	}
	var raw struct {
		Dimensions []field `json:"dimensions"`
		Metrics    []field `json:"metrics"`
	}
	if err := c.do(ctx, dataAPI, http.MethodGet, dataURL+"/properties/"+id+"/metadata", nil, &raw); err != nil {
		return Metadata{}, err
	}
	convert := func(in []field) []Field {
		out := make([]Field, 0, len(in))
		for _, f := range in {
			x := Field{APIName: f.APIName, UIName: f.UIName, Category: f.Category, Type: metricType(f.Type), Custom: f.CustomDefinition,
				Description: f.Description}
			var why []string
			for _, r := range f.BlockedReasons {
				switch r {
				case "NO_REVENUE_METRICS":
					why = append(why, "the service account may not see revenue metrics")
				case "NO_COST_METRICS":
					why = append(why, "the service account may not see cost metrics")
				}
			}
			x.Blocked = strings.Join(why, "; ")
			out = append(out, x)
		}
		return out
	}
	return Metadata{Dimensions: convert(raw.Dimensions), Metrics: convert(raw.Metrics)}, nil
}

// metricType is a metric's type in a word: TYPE_CURRENCY → "currency".
func metricType(t string) string {
	return lower(strings.TrimPrefix(t, "TYPE_"))
}

// reportRequest is a report as the Data API takes it: runReport's, or
// runRealtimeReport's, which has no date ranges, offset or empty rows.
type reportRequest struct {
	DateRanges          []gaDateRange   `json:"dateRanges,omitempty"`
	Dimensions          []gaName        `json:"dimensions,omitempty"`
	Metrics             []gaName        `json:"metrics,omitempty"`
	DimensionFilter     json.RawMessage `json:"dimensionFilter,omitempty"`
	MetricFilter        json.RawMessage `json:"metricFilter,omitempty"`
	OrderBys            []gaOrderBy     `json:"orderBys,omitempty"`
	Limit               int             `json:"limit,omitempty"`
	Offset              int             `json:"offset,omitempty"`
	KeepEmptyRows       bool            `json:"keepEmptyRows,omitempty"`
	MetricAggregations  []string        `json:"metricAggregations,omitempty"`
	ReturnPropertyQuota bool            `json:"returnPropertyQuota,omitempty"`
}

type gaDateRange struct {
	StartDate string `json:"startDate"`
	EndDate   string `json:"endDate"`
	Name      string `json:"name,omitempty"`
}

type gaName struct {
	Name string `json:"name"`
}

type gaOrderBy struct {
	Desc   bool `json:"desc,omitempty"`
	Metric *struct {
		MetricName string `json:"metricName"`
	} `json:"metric,omitempty"`
	Dimension *struct {
		DimensionName string `json:"dimensionName"`
	} `json:"dimension,omitempty"`
}

// reportResponse is the Data API's answer to a report.
type reportResponse struct {
	DimensionHeaders []struct {
		Name string `json:"name"`
	} `json:"dimensionHeaders"`
	MetricHeaders []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"metricHeaders"`
	Rows     []gaRow `json:"rows"`
	Totals   []gaRow `json:"totals"`
	RowCount int     `json:"rowCount"`
	Metadata struct {
		DataLossFromOtherRow  bool   `json:"dataLossFromOtherRow"`
		CurrencyCode          string `json:"currencyCode"`
		TimeZone              string `json:"timeZone"`
		EmptyReason           string `json:"emptyReason"`
		SubjectToThresholding bool   `json:"subjectToThresholding"`
		SamplingMetadatas     []struct {
			SamplesReadCount  json.Number `json:"samplesReadCount"`
			SamplingSpaceSize json.Number `json:"samplingSpaceSize"`
		} `json:"samplingMetadatas"`
	} `json:"metadata"`
	PropertyQuota *struct {
		TokensPerDay  *quotaStatus `json:"tokensPerDay"`
		TokensPerHour *quotaStatus `json:"tokensPerHour"`
	} `json:"propertyQuota"`
}

type gaRow struct {
	DimensionValues []struct {
		Value string `json:"value"`
	} `json:"dimensionValues"`
	MetricValues []struct {
		Value string `json:"value"`
	} `json:"metricValues"`
}

type quotaStatus struct {
	Consumed  int `json:"consumed"`
	Remaining int `json:"remaining"`
}

// runReport runs a report of the property id; realtime, one of its last
// 30 minutes.
func (c *Client) runReport(ctx context.Context, id string, realtime bool, req reportRequest) (reportResponse, error) {
	method := ":runReport"
	if realtime {
		method = ":runRealtimeReport"
	}
	var res reportResponse
	err := c.do(ctx, dataAPI, http.MethodPost, dataURL+"/properties/"+id+method, req, &res)
	return res, err
}

// compatibilityRequest asks which dimensions and metrics can go with
// others.
type compatibilityRequest struct {
	Dimensions          []gaName        `json:"dimensions,omitempty"`
	Metrics             []gaName        `json:"metrics,omitempty"`
	DimensionFilter     json.RawMessage `json:"dimensionFilter,omitempty"`
	MetricFilter        json.RawMessage `json:"metricFilter,omitempty"`
	CompatibilityFilter string          `json:"compatibilityFilter,omitempty"`
}

// incompatible returns the dimensions and metrics of the property id that
// can't be in a report with those of req.
func (c *Client) incompatible(ctx context.Context, id string, req compatibilityRequest) (dims, metrics []string, err error) {
	req.CompatibilityFilter = "INCOMPATIBLE"
	var res struct {
		Dimensions []struct {
			Metadata struct {
				APIName string `json:"apiName"`
			} `json:"dimensionMetadata"`
			Compatibility string `json:"compatibility"`
		} `json:"dimensionCompatibilities"`
		Metrics []struct {
			Metadata struct {
				APIName string `json:"apiName"`
			} `json:"metricMetadata"`
			Compatibility string `json:"compatibility"`
		} `json:"metricCompatibilities"`
	}
	if err := c.do(ctx, dataAPI, http.MethodPost, dataURL+"/properties/"+id+":checkCompatibility", req, &res); err != nil {
		return nil, nil, err
	}
	for _, d := range res.Dimensions {
		if d.Compatibility == "INCOMPATIBLE" {
			dims = append(dims, d.Metadata.APIName)
		}
	}
	for _, m := range res.Metrics {
		if m.Compatibility == "INCOMPATIBLE" {
			metrics = append(metrics, m.Metadata.APIName)
		}
	}
	return dims, metrics, nil
}

// Report is a report as the tools answer it: for each row, its dimension
// values, then its metric values.
type Report struct {
	Property string `json:"property"`
	// DateRanges are the report's, in dates of the property's time zone.
	DateRanges  []DateRange `json:"date_ranges,omitempty"`
	Dimensions  []string    `json:"dimensions"`
	Metrics     []string    `json:"metrics"`
	MetricTypes []string    `json:"metric_types,omitempty"`
	Rows        [][]any     `json:"rows"`
	// RowCount is how many rows the whole report has, past those
	// returned.
	RowCount   int     `json:"row_count"`
	NextOffset int     `json:"next_offset,omitempty"`
	Totals     []Total `json:"totals,omitempty"`
	// Saved is the CSV file with all the rows, by its path in the
	// company's files folder.
	Saved    string   `json:"saved,omitempty"`
	Currency string   `json:"currency,omitempty"`
	TimeZone string   `json:"time_zone,omitempty"`
	Notes    []string `json:"notes,omitempty"`
}

// Total is the totals of a report's metrics, for one of its date ranges.
type Total struct {
	DateRange string `json:"date_range,omitempty"`
	Metrics   []any  `json:"metrics"`
}

// Rows in an answer: up to maxShown; more go to a file, and the answer
// shows the first shownSaved of them. A report has at most maxRows.
const (
	maxShown   = 500
	shownSaved = 25
	maxRows    = 10000
)

// Where reports are saved in the company's files folder, and the largest
// file of one.
const (
	reportsFolder = "google-analytics"
	maxFile       = 50 << 20
)

var number = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?([eE][-+]?[0-9]+)?$`)

// value is a metric's value as a JSON number, when it is one.
func value(s string) any {
	if number.MatchString(s) {
		return json.Number(s)
	}
	return s
}

// newReport turns GA's answer to a report of the property id into a
// Report. ranges are the report's date ranges, which offset and now
// resolve.
func newReport(id string, res reportResponse, ranges []gaDateRange, offset int, now time.Time) Report {
	r := Report{Property: id, Dimensions: []string{}, Metrics: []string{}, Rows: [][]any{}, RowCount: res.RowCount,
		Currency: res.Metadata.CurrencyCode, TimeZone: res.Metadata.TimeZone}
	for _, h := range res.DimensionHeaders {
		r.Dimensions = append(r.Dimensions, h.Name)
	}
	for _, h := range res.MetricHeaders {
		r.Metrics = append(r.Metrics, h.Name)
		r.MetricTypes = append(r.MetricTypes, metricType(h.Type))
	}
	for _, row := range res.Rows {
		out := make([]any, 0, len(row.DimensionValues)+len(row.MetricValues))
		for _, v := range row.DimensionValues {
			out = append(out, v.Value)
		}
		for _, v := range row.MetricValues {
			out = append(out, value(v.Value))
		}
		r.Rows = append(r.Rows, out)
	}
	if next := offset + len(res.Rows); len(res.Rows) > 0 && next < res.RowCount {
		r.NextOffset = next
	}
	dateRange := slices.Index(r.Dimensions, "dateRange")
	for _, t := range res.Totals {
		total := Total{Metrics: []any{}}
		if dateRange >= 0 && dateRange < len(t.DimensionValues) {
			total.DateRange = t.DimensionValues[dateRange].Value
		}
		for _, v := range t.MetricValues {
			total.Metrics = append(total.Metrics, value(v.Value))
		}
		r.Totals = append(r.Totals, total)
	}

	if loc, err := time.LoadLocation(res.Metadata.TimeZone); err == nil && res.Metadata.TimeZone != "" {
		now = now.In(loc)
	}
	today := false
	for i, d := range ranges {
		name := d.Name
		if name == "" && len(ranges) > 1 {
			name = fmt.Sprintf("date_range_%d", i)
		}
		r.DateRanges = append(r.DateRanges, DateRange{StartDate: day(d.StartDate, now), EndDate: day(d.EndDate, now), Name: name})
		today = today || day(d.EndDate, now) >= now.Format(time.DateOnly)
	}

	md := res.Metadata
	if md.EmptyReason != "" {
		r.Notes = append(r.Notes, "Google Analytics says why the report is empty: "+md.EmptyReason)
	}
	for i, s := range md.SamplingMetadatas {
		read, _ := s.SamplesReadCount.Float64()
		space, _ := s.SamplingSpaceSize.Float64()
		if space <= 0 {
			continue
		}
		which := ""
		if len(md.SamplingMetadatas) > 1 {
			which = fmt.Sprintf(" (date range %d)", i+1)
		}
		r.Notes = append(r.Notes, fmt.Sprintf("Sampled%s: Google Analytics read %.1f%% of the events, so the numbers are estimates. "+
			"A shorter date range or fewer dimensions may avoid sampling.", which, 100*read/space))
	}
	if md.SubjectToThresholding {
		r.Notes = append(r.Notes, "Thresholds applied: Google Analytics withholds rows with few users to protect their privacy "+
			"(often with demographics, or with Google signals on), so small numbers may be missing and totals may be lower than in fact.")
	}
	if md.DataLossFromOtherRow {
		r.Notes = append(r.Notes, "Some rows are grouped into (other): the report has too many distinct values for Google Analytics' tables. "+
			"Totals are right, but smaller rows are folded together; fewer dimensions or a shorter date range help.")
	}
	if today {
		r.Notes = append(r.Notes, "The range ends today: Google Analytics takes up to a day or two to process data, so the latest numbers may still grow.")
	}
	if q := res.PropertyQuota; q != nil {
		switch {
		case q.TokensPerDay != nil && q.TokensPerDay.Remaining < 20000:
			r.Notes = append(r.Notes, fmt.Sprintf("The property has %d tokens of its daily Google Analytics quota left: keep further reports few and small.",
				q.TokensPerDay.Remaining))
		case q.TokensPerHour != nil && q.TokensPerHour.Remaining < 4000:
			r.Notes = append(r.Notes, fmt.Sprintf("The property has %d tokens of its hourly Google Analytics quota left: keep further reports few and small.",
				q.TokensPerHour.Remaining))
		}
	}
	return r
}

// keep shows the rows of r in the answer when there are few. Otherwise, or
// when asked to (saveAs), it saves them all as CSV in the company's files
// folder dir, under google-analytics/, and shows the first few.
func (r *Report) keep(dir, saveAs string, now time.Time) error {
	if saveAs = strings.TrimSpace(saveAs); saveAs == "" && len(r.Rows) <= maxShown {
		return nil
	}
	name := csvName(saveAs)
	if name == "" {
		name = fmt.Sprintf("%s-%s.csv", r.Property, now.Format("20060102-150405"))
	}
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	w.Write(append(append([]string{}, r.Dimensions...), r.Metrics...))
	for _, row := range r.Rows {
		rec := make([]string, len(row))
		for i, v := range row {
			rec[i] = fmt.Sprint(v)
		}
		w.Write(rec)
	}
	w.Flush()
	rel := filepath.Join(reportsFolder, name)
	if _, err := companyfiles.Save(dir, rel, &b, maxFile); err != nil {
		return fmt.Errorf("could not save the report in the company's files: %w", err)
	}
	r.Saved = filepath.ToSlash(rel)
	r.Notes = append(r.Notes, fmt.Sprintf("All %d rows returned are in %s, in the company's files; the first %d are here.",
		len(r.Rows), r.Saved, min(shownSaved, len(r.Rows))))
	r.Rows = r.Rows[:min(shownSaved, len(r.Rows))]
	return nil
}

// csvName is a file name made of s, with no folders, ending in .csv.
func csvName(s string) string {
	s = filepath.Base(strings.ReplaceAll(strings.TrimSpace(s), "\\", "/"))
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.' {
			return r
		}
		return '-'
	}, s)
	s = strings.Trim(strings.TrimSuffix(strings.ToLower(s), ".csv"), ".-")
	if s == "" {
		return ""
	}
	if r := []rune(s); len(r) > 100 {
		s = string(r[:100])
	}
	return s + ".csv"
}
