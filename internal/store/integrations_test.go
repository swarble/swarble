package store

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/swarble/swarble/internal/models"
)

func TestIntegrations(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	jira := models.Integration{Type: "jira", Name: "Acme Jira", Values: map[string]string{"site": "acme.atlassian.net"},
		Secrets: map[string]string{"api_token": "tok-secret-123"}}
	in, err := s.AddIntegration(ctx, jira, 0)
	if err != nil {
		t.Fatal(err)
	}
	if in.ID != "acme-jira" || in.Values["site"] != "acme.atlassian.net" || in.Secrets["api_token"] != "tok-secret-123" || in.UpdatedAt == 0 {
		t.Fatalf("added = %+v", in)
	}
	// A second of the same name gets an ID of its own.
	second, err := s.AddIntegration(ctx, jira, 0)
	if err != nil || second.ID != "acme-jira-2" {
		t.Fatalf("second = %+v, %v", second, err)
	}

	// The secrets are encrypted in the database.
	s.Close()
	data, err := os.ReadFile(filepath.Join(s.dir, "swarble.db"))
	if err != nil {
		t.Fatal(err)
	}
	wal, _ := os.ReadFile(filepath.Join(s.dir, "swarble.db-wal"))
	if bytes.Contains(append(data, wal...), []byte("tok-secret-123")) {
		t.Error("the token is in the database as it is")
	}
	s, err = Open(s.dir, "", templates)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	in.Name, in.Values["projects"], in.Secrets["api_token"] = "Jira", "PROJ", "tok-new"
	if in, err = s.UpdateIntegration(ctx, in, 0); err != nil || in.Name != "Jira" || in.Values["projects"] != "PROJ" || in.Secrets["api_token"] != "tok-new" {
		t.Fatalf("updated = %+v, %v", in, err)
	}
	// What Swarble finds out by itself keeps the secrets.
	if err := s.SetIntegrationValue(ctx, in.ID, "bot", "@acme_bot"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Integration(ctx, in.ID); got.Values["bot"] != "@acme_bot" || got.Secrets["api_token"] != "tok-new" {
		t.Errorf("after setting a value = %+v", got)
	}
	list, err := s.Integrations(ctx)
	if err != nil || len(list) != 2 || list[0].Name != "Acme Jira" || list[1].Name != "Jira" {
		t.Fatalf("list = %+v, %v", list, err)
	}

	// A removed integration's ID isn't used again: agents that had it
	// don't get the next one of its name.
	if err := s.DeleteIntegration(ctx, in.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Integration(ctx, in.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted: %v", err)
	}
	if err := s.DeleteIntegration(ctx, in.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleted twice: %v", err)
	}
	again, err := s.AddIntegration(ctx, jira, 0)
	if err != nil || again.ID != "acme-jira-3" {
		t.Errorf("added again = %q, %v", again.ID, err)
	}
	// A name without letters is named after its kind.
	if odd, err := s.AddIntegration(ctx, models.Integration{Type: "email", Name: "✉︎"}, 0); err != nil || odd.ID != "email" {
		t.Errorf("odd = %q, %v", odd.ID, err)
	}
}

func TestIntegrationSecretsUnreadable(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	in, err := s.AddIntegration(ctx, models.Integration{Type: "jira", Name: "Jira", Secrets: map[string]string{"api_token": "tok"}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Sealed for another row, the secrets can't be read.
	if _, err := s.db.ExecContext(ctx, "UPDATE integrations SET secrets = (SELECT secrets FROM integrations WHERE id = ?) WHERE id = ?", in.ID, in.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.ExecContext(ctx, "UPDATE integrations SET id = 'other' WHERE id = ?", in.ID); err != nil {
		t.Fatal(err)
	}
	got, err := s.Integration(ctx, "other")
	if err != nil || got.Problem == "" || len(got.Secrets) != 0 {
		t.Errorf("moved secrets = %+v, %v", got, err)
	}
}

func TestTelegramMessages(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	at := time.Now().UnixMilli()
	for i, m := range []models.TelegramMessage{
		{IntegrationID: "tg", Chat: "-1", ChatName: "Team", ID: 1, From: "Ada", Text: "first", At: at - 3000},
		{IntegrationID: "tg", Chat: "-1", ChatName: "Team", ID: 2, From: "Bo", Text: "second", At: at - 2000},
		{IntegrationID: "tg", Chat: "-2", ChatName: "Ops", ID: 1, From: "Cy", Text: "ops", At: at - 1000},
		{IntegrationID: "tg", Chat: "-1", ChatName: "Team", ID: 2, From: "Bo", Text: "sent again", At: at},            // Telegram sent it again
		{IntegrationID: "tg", Chat: "-1", ChatName: "Team", ID: 0, Text: "old", At: at - 25*time.Hour.Milliseconds()}, // older than a day
		{IntegrationID: "other", Chat: "-1", ID: 9, Text: "another integration's", At: at},
	} {
		if err := s.SaveTelegramMessage(ctx, m); err != nil {
			t.Fatalf("message %d: %v", i, err)
		}
	}
	got, err := s.TelegramMessages(ctx, "tg", "", 10)
	if err != nil || len(got) != 3 || got[0].Text != "first" || got[1].Text != "second" || got[2].Text != "ops" {
		t.Fatalf("messages = %+v, %v", got, err)
	}
	if got, _ := s.TelegramMessages(ctx, "tg", "-1", 1); len(got) != 1 || got[0].Text != "second" {
		t.Errorf("the last of a chat = %+v", got)
	}
	if err := s.ForgetTelegramChat(ctx, "tg", "-1"); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.TelegramMessages(ctx, "tg", "", 10); len(got) != 1 || got[0].Chat != "-2" {
		t.Errorf("after forgetting a chat = %+v", got)
	}
}

func TestAgentIntegrations(t *testing.T) {
	s := open(t)
	ctx := context.Background()
	a := writer
	a.Integrations = []string{"acme-jira", "team-calendar"}
	a, err := s.CreateAgent(ctx, a, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.Agent(ctx, a.ID); len(got.Integrations) != 2 || got.Integrations[1] != "team-calendar" {
		t.Errorf("integrations = %v", got.Integrations)
	}
	file, _ := os.ReadFile(filepath.Join(a.Folder, models.AgentFile))
	if !bytes.Contains(file, []byte("integrations:\n- acme-jira\n- team-calendar\n")) {
		t.Errorf("AGENT.md:\n%s", file)
	}
	// An agent without integrations has none in its AGENT.md.
	a.Integrations = nil
	if a, err = s.UpdateAgent(ctx, a); err != nil || a.Integrations == nil || len(a.Integrations) != 0 {
		t.Fatalf("updated = %v, %v", a.Integrations, err)
	}
	if file, _ := os.ReadFile(filepath.Join(a.Folder, models.AgentFile)); bytes.Contains(file, []byte("integrations")) {
		t.Errorf("AGENT.md:\n%s", file)
	}
}
