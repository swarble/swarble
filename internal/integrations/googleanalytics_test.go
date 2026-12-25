package integrations

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

// gaKey is a Google Cloud service account's JSON key, as its file has it.
func gaKey(t *testing.T) string {
	t.Helper()
	pk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(pk)
	b, _ := json.MarshalIndent(map[string]string{
		"type": "service_account", "project_id": "acme-ga", "client_email": "swarble@acme-ga.iam.gserviceaccount.com",
		"private_key": string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
	}, "", "  ")
	return string(b)
}

func TestGoogleAnalyticsKind(t *testing.T) {
	key := gaKey(t)
	values, secrets, err := Merge("en", &googleAnalyticsKind, models.Integration{}, map[string]string{
		"service_account_key": key, "properties": "properties/123 https://analytics.google.com/analytics/web/#/p456/reports",
	})
	if err != nil || values["account"] != "swarble@acme-ga.iam.gserviceaccount.com" || values["properties"] != "123, 456" ||
		secrets["service_account_key"] == "" || strings.Contains(secrets["service_account_key"], "\n  ") {
		t.Fatalf("merged = %v %v, %v", values, secrets, err)
	}
	for submitted, want := range map[string]string{
		`{"service_account_key": "nope"}`: "Service account key: Paste the whole JSON key file",
		`{"properties": "G-ABC123"}`:      "Properties to work on: G-ABC123 is a measurement ID",
		`{}`:                              "Service account key is needed.",
	} {
		var v map[string]string
		json.Unmarshal([]byte(submitted), &v)
		if _, _, err := Merge("en", &googleAnalyticsKind, models.Integration{}, v); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("Merge(%s) = %v, want %q", submitted, err, want)
		}
	}

	in := View("en", models.Integration{ID: "google-analytics", Type: "google_analytics", Name: "Google Analytics", Values: values, Secrets: secrets})
	if !in.Configured || !in.SecretsSet["service_account_key"] || in.Summary != "123, 456" {
		t.Errorf("view = %+v", in)
	}
	if DefaultName(&googleAnalyticsKind, values) != "Google Analytics" {
		t.Errorf("named %q", DefaultName(&googleAnalyticsKind, values))
	}
	if s := googleAnalyticsKind.summary("en", map[string]string{"properties": "1, 2, 3"}); s != "3 properties" {
		t.Errorf("summary of three = %q", s)
	}

	// A run gets the tools, and is told of them; never the key.
	h, err := Listen()
	if err != nil {
		t.Fatal(err)
	}
	defer h.Close()
	tools := h.Open([]models.Integration{in}, Run{Agent: models.Agent{Name: "Analyst"}, Dir: t.TempDir()}, func(string) bool { return false })
	defer tools.Close()
	url := tools.Servers["google-analytics"]
	if len(tools.Notes) != 1 || !strings.Contains(tools.Notes[0], "With the google-analytics tools (list_properties,") ||
		!strings.Contains(tools.Notes[0], "as the service account swarble@acme-ga.iam.gserviceaccount.com") ||
		!strings.Contains(tools.Notes[0], "You work only on the properties 123, 456") || url == "" {
		t.Fatalf("tools = %v, notes %q", tools.Servers, tools.Notes)
	}
	res, err := http.Post(url, "application/json", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if strings.Count(string(b), `"readOnlyHint":true`) != 6 || !strings.Contains(string(b), `"run_report"`) {
		t.Errorf("tools/list = %s", b)
	}
	for _, seen := range append([]string{string(b), url}, tools.Notes...) {
		if strings.Contains(seen, "PRIVATE KEY") {
			t.Errorf("the key shows in %q", seen)
		}
	}
}
