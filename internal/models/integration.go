package models

import "time"

// Integration connects agents to an outside service, such as a Jira site,
// a GitHub account, a calendar or a mailbox. An admin adds it once, for the
// whole company, and picks which agents use it on each agent's page; the
// agent's AGENT.md lists it by ID (Agent.Integrations). There may be
// several of a kind, such as two Jira sites.
//
// What an integration lets an agent do is a set of tools, which Swarble
// serves to the agent's runs itself: its secrets, such as an API token,
// never leave Swarble, and the agent never sees them.
type Integration struct {
	ID         string            `json:"id"`          // made from its first name, e.g. "acme-jira"; it never changes
	Type       string            `json:"type"`        // its kind, e.g. "jira" (see integrations.Kinds)
	Name       string            `json:"name"`        // what people call it, e.g. "Acme Jira"
	Values     map[string]string `json:"values"`      // its settings, without the secret ones
	SecretsSet map[string]bool   `json:"secrets_set"` // which secret settings have a value
	Configured bool              `json:"configured"`  // every setting it needs has a value
	Summary    string            `json:"summary"`     // what it reaches, in a few words, e.g. "acme.atlassian.net"
	Problem    string            `json:"problem,omitempty"`
	UpdatedBy  string            `json:"updated_by"` // who changed it last
	UpdatedAt  int64             `json:"updated_at"` // Unix milliseconds

	// Secrets are its secret settings, such as an API token: for testing it
	// and for runs only, never sent to the web UI.
	Secrets map[string]string `json:"-"`
}

// Setting returns the setting key of the integration, secret or not.
func (in Integration) Setting(key string) string {
	if v, ok := in.Secrets[key]; ok {
		return v
	}
	return in.Values[key]
}

// Settings returns every setting of the integration, the secret ones too.
func (in Integration) Settings() map[string]string {
	out := make(map[string]string, len(in.Values)+len(in.Secrets))
	for k, v := range in.Values {
		out[k] = v
	}
	for k, v := range in.Secrets {
		out[k] = v
	}
	return out
}

// The most integrations Swarble keeps, and the longest name of one.
const (
	MaxIntegrations    = 50
	MaxIntegrationName = 60
)

// TelegramMessage is a message said in a chat linked to a Telegram
// integration, which Swarble keeps for a day (TelegramKeep), for agents
// to read.
type TelegramMessage struct {
	IntegrationID string
	Chat          string // the chat's ID
	ChatName      string
	ID            int64 // the message's ID in the chat
	From          string
	Text          string
	File          string // the name of the file sent with it, if any
	ReplyTo       int64  // the ID of the message it answers, if any
	At            int64  // Unix milliseconds
}

// TelegramKeep is how long Swarble keeps what is said in linked chats.
const TelegramKeep = 24 * time.Hour
