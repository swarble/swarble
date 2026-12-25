// Package connect is what an integration's connection test finds, in a
// form every kind shares: who it connected as, the settings that follow
// from the connection, and what agents could work on, for people to pick
// from in the integration's settings. The integrations added after Apify
// answer with it; the settings page shows any of them the same way.
package connect

// Result is a successful connection test.
type Result struct {
	// Message says what it connected to, as whom, in a sentence or two, in
	// the language of the test's context (see i18n.Language):
	// "Connected to Google Analytics as swarble@acme.iam.gserviceaccount.com.
	// It sees 3 properties."
	Message string `json:"message"`
	// Fill are settings that follow from the connection, such as the
	// account's email or name. They aren't secret.
	Fill map[string]string `json:"fill,omitempty"`
	// Field is the list setting Choices are picked for, like properties.
	Field string `json:"field,omitempty"`
	// Choices are what the account can see that agents could work on: the
	// properties, sites, accounts, apps or folders to pick from.
	Choices []Choice `json:"choices,omitempty"`
}

// Choice is one thing to pick: ID is what the setting keeps (a property
// ID, a site's address), Name what people see, and Detail a few words
// more about it, if any.
type Choice struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Detail string `json:"detail,omitempty"`
}
