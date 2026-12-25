package integrations

import (
	"cmp"
	"context"
	"fmt"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/calendar"
	"github.com/swarble/swarble/internal/integrations/googleanalytics"
	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
)

// googleAnalyticsKind lets agents read Google Analytics 4 properties
// through a Google Cloud service account that is a Viewer of them. Its key
// and email are checked as Google Calendar's are.
var googleAnalyticsKind = Kind{
	Type: "google_analytics",
	Name: "Google Analytics",
	Description: i18n.Mark("Lets agents read Google Analytics 4: list the properties, look up their websites and apps, key events, dimensions and metrics, " +
		"and run reports and realtime reports, through a Google Cloud service account that is a Viewer of the properties. They can't change " +
		"anything in Google Analytics."),
	Fields: []Field{
		{Key: googleanalytics.FieldKey, Label: i18n.Mark("Service account key"), Kind: "textarea", Secret: true, Required: true,
			Help: i18n.Mark("The JSON key file of a Google Cloud service account, from its Keys tab, in a project with the Google Analytics Data API and the " +
				"Google Analytics Admin API turned on."),
			HelpURL: "https://console.cloud.google.com/iam-admin/serviceaccounts", normalize: calendar.NormalizeKey},
		{Key: googleanalytics.FieldAccount, Label: i18n.Mark("Service account"), Placeholder: "swarble@project.iam.gserviceaccount.com",
			Help: i18n.Mark("The service account's email, which you add to each property as a Viewer, under Admin → Property access management. Filled in " +
				"from the key."), normalize: calendar.NormalizeAccount},
		{Key: googleanalytics.FieldProperties, Label: i18n.Mark("Properties to work on"), Placeholder: "123456789, 987654321", List: true,
			Help: i18n.Mark("Property IDs, under Admin → Property details, or links to the properties' reports. Agents reach only these; empty means every " +
				"property the service account sees."), normalize: googleanalytics.ParseProperties},
	},
	// "123456789, 987654321"; "3 properties"; the service account
	summary: func(lang string, v map[string]string) string {
		switch ids := googleanalytics.PropertyIDs(v[googleanalytics.FieldProperties]); {
		case len(ids) > 2:
			return i18n.Sprintf(lang, "%d properties", len(ids))
		case len(ids) > 0:
			return v[googleanalytics.FieldProperties]
		}
		return cmp.Or(v[googleanalytics.FieldAccount], "Google Analytics")
	},
	defaultName: func(map[string]string) string { return "Google Analytics" },
	fill: func(v map[string]string) map[string]string {
		if a := calendar.KeyAccount(v[googleanalytics.FieldKey]); a != "" {
			return map[string]string{googleanalytics.FieldAccount: a}
		}
		return nil
	},
	test: func(ctx context.Context, v map[string]string) (TestResult, error) {
		return fromConnect(googleanalytics.Check(ctx, nil, v))
	},
	tools: func(in models.Integration, run Run) (mcp.Server, error) {
		cfg, err := googleanalytics.NewConfig(in.Setting(googleanalytics.FieldKey), in.Setting(googleanalytics.FieldProperties))
		if err != nil {
			return mcp.Server{}, err
		}
		cfg.Dir = run.Dir
		return googleanalytics.NewServer(cfg), nil
	},
	note: func(in models.Integration, server string) string {
		note := fmt.Sprintf("Google Analytics (%s): you read Google Analytics 4 as the service account %s. With the %s tools (list_properties, "+
			"get_property, get_metadata, run_report, run_realtime_report, check_compatibility) you can list the properties with their time zones "+
			"and currencies, read a property's websites and apps, key events and custom dimensions and metrics, look up the dimensions and metrics "+
			"it has by the API names reports take, run reports over one date range or two to compare, filtered, ordered and with totals, see who "+
			"is on the site or app in the last 30 minutes, and check which dimensions and metrics can go together. A report of more than 500 "+
			"rows is saved as a CSV file in the company's files, under google-analytics/. Nothing changes Google Analytics. When you give "+
			"numbers, say the property and the dates they are for, and what the report's notes say about sampling or thresholds.",
			in.Name, cmp.Or(in.Setting(googleanalytics.FieldAccount), "of the integration"), server)
		if p := in.Setting(googleanalytics.FieldProperties); p != "" {
			note += " You work only on the properties " + p + ": the tools refuse others."
		}
		return note
	},
}
