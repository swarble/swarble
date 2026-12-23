package server

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestIntegrations(t *testing.T) {
	o := newOffice(t, testUI)
	ctx := context.Background()
	var list struct {
		Integrations  []models.Integration `json:"integrations"`
		Types         []struct{ Type string } `json:"types"`
		SlackManifest string               `json:"slack_manifest"`
	}
	if w := o.do(o.member, "GET", "/api/integrations", "", &list); w.Code != http.StatusOK || len(list.Integrations) != 0 || len(list.Types) != 8 ||
		!strings.Contains(list.SlackManifest, "chat:write") {
		t.Fatalf("list: %d %+v", w.Code, list)
	}

	mailbox := `{"type":"email","name":"","values":{"address":"ada@acme.com","password":"app-pass-1234"}}`
	if w := o.do(o.member, "POST", "/api/integrations", mailbox, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member adds one: %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/integrations", `{"type":"fax","values":{}}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("an unknown kind: %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/integrations", `{"type":"jira","values":{"site":"acme.atlassian.net"}}`, nil); w.Code != http.StatusBadRequest ||
		!strings.Contains(w.Body.String(), "API token is needed") {
		t.Errorf("a Jira without a token: %d %s", w.Code, w.Body)
	}

	// Added without a name, it is named after the account; its secrets never come back.
	var mail models.Integration
	w := o.do(o.admin, "POST", "/api/integrations", mailbox, &mail)
	if w.Code != http.StatusCreated || mail.ID != "ada-acme-com" || mail.Name != "ada@acme.com" || !mail.SecretsSet["password"] || !mail.Configured ||
		mail.Summary != "ada@acme.com · drafts only" || strings.Contains(w.Body.String(), "app-pass-1234") {
		t.Fatalf("added: %d %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "GET", "/api/integrations", "", &list); strings.Contains(w.Body.String(), "app-pass-1234") || len(list.Integrations) != 1 {
		t.Errorf("list: %s", w.Body)
	}
	if w := o.do(o.admin, "POST", "/api/integrations", `{"type":"email","name":"ADA@acme.com","values":{"address":"bo@acme.com","password":"x"}}`, nil); w.Code != http.StatusConflict {
		t.Errorf("a name taken: %d", w.Code)
	}

	// Changing it without a password keeps the password.
	if w := o.do(o.admin, "PUT", "/api/integrations/"+mail.ID, `{"name":"Support inbox","values":{"address":"ada@acme.com","password":"","send":"true"}}`, &mail); w.Code != http.StatusOK ||
		mail.Name != "Support inbox" || mail.Summary != "ada@acme.com · sends" {
		t.Fatalf("changed: %d %s", w.Code, w.Body)
	}
	if in, _ := o.st.Integration(ctx, mail.ID); in.Secrets["password"] != "app-pass-1234" {
		t.Errorf("the password after a change: %+v", in.Secrets)
	}

	// Two Telegram integrations can't share a bot.
	bot := `{"type":"telegram","name":"%s","values":{"bot_token":"123456789:AAH-abcdefghijklmnopqrstuvwxyz0123"}}`
	if w := o.do(o.admin, "POST", "/api/integrations", strings.Replace(bot, "%s", "Telegram", 1), nil); w.Code != http.StatusCreated {
		t.Fatalf("telegram: %d %s", w.Code, w.Body)
	}
	if w := o.do(o.admin, "POST", "/api/integrations", strings.Replace(bot, "%s", "Telegram again", 1), nil); w.Code != http.StatusConflict {
		t.Errorf("the same bot again: %d %s", w.Code, w.Body)
	}
	// A test with settings that can't be right fails before reaching anything.
	if w := o.do(o.admin, "POST", "/api/integrations/test", `{"type":"telegram","values":{"bot_token":"nope"}}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("testing a wrong token: %d", w.Code)
	}
	if w := o.do(o.member, "POST", "/api/integrations/test", `{"type":"telegram","values":{}}`, nil); w.Code != http.StatusForbidden {
		t.Errorf("a member tests: %d", w.Code)
	}

	// Agents pick them; removing one takes it off the agents that used it.
	var agent models.Agent
	if w := o.do(o.member, "POST", "/api/agents", `{"name":"Support","integrations":["ada-acme-com"," ada-acme-com ","telegram"]}`, &agent); w.Code != http.StatusCreated ||
		!slices.Equal(agent.Integrations, []string{"ada-acme-com", "telegram"}) {
		t.Fatalf("agent: %d %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "POST", "/api/agents", `{"name":"Odd","integrations":["../x"]}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("an integration's ID that can't be: %d", w.Code)
	}
	if w := o.do(o.member, "DELETE", "/api/integrations/"+mail.ID, "", nil); w.Code != http.StatusForbidden {
		t.Errorf("a member removes one: %d", w.Code)
	}
	if w := o.do(o.admin, "DELETE", "/api/integrations/"+mail.ID, "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", w.Code, w.Body)
	}
	if a, _ := o.st.Agent(ctx, agent.ID); !slices.Equal(a.Integrations, []string{"telegram"}) {
		t.Errorf("the agent's integrations after removing one: %v", a.Integrations)
	}
	if w := o.do(o.admin, "DELETE", "/api/integrations/"+mail.ID, "", nil); w.Code != http.StatusNotFound {
		t.Errorf("removed twice: %d", w.Code)
	}
	// Telegram's chats need its bots, which this office hasn't.
	if w := o.do(o.admin, "GET", "/api/integrations/telegram/telegram/chats", "", nil); w.Code != http.StatusConflict {
		t.Errorf("chats without bots: %d %s", w.Code, w.Body)
	}
}
