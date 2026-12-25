package runner

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/swarble/swarble/internal/i18n"
)

// Signing a runner out, from Settings → AI: Swarble runs the runner's own
// sign-out, as the user that runs agents, which removes what the runner
// keeps of its sign-ins. Its agents then think with the company's API keys
// only. On a Mac, where Swarble runs agents as the person who installed it,
// that is the sign-in their own terminal uses too.

// SignOuter is a runner that signs out by itself.
type SignOuter interface {
	// SignOut removes the runner's own sign-ins, as account. Its error is
	// written for the people of the office.
	SignOut(ctx context.Context, account *Account) error
}

// SignOut signs runner id out of every provider it is signed in to by
// itself, and returns how it stands after, checked again. Its error is
// written for the people of the office.
func (q *Queue) SignOut(ctx context.Context, id string) (Status, error) {
	so, ok := q.runners[id].(SignOuter)
	if !ok {
		return q.Status(ctx, id, false), i18n.Errorf("It can't sign out by itself.")
	}
	err := so.SignOut(ctx, q.account)
	return q.Status(ctx, id, true), err
}

// signOutWith runs exe with args, a runner's sign-out, as account. If it
// fails, its error says what the runner said last.
func signOutWith(ctx context.Context, account *Account, exe string, args ...string) error {
	out, err := probeOutput(ctx, account, true, exe, args...)
	if err == nil {
		return nil
	}
	if said := lastSentence(out); said != "" {
		return i18n.Errorf("It says: %s", said)
	}
	return i18n.Errorf("Its sign-out failed (%v).", err)
}

// lastSentence returns the last line of out that says something, without
// a terminal's colors and the marks of its steps; "" if none does.
func lastSentence(out string) string {
	lines := strings.FieldsFunc(ansi.ReplaceAllString(out, ""), func(r rune) bool { return r == '\n' || r == '\r' })
	for i := len(lines) - 1; i >= 0; i-- {
		if text := sentence(lines[i]); text != "" {
			return text
		}
	}
	return ""
}

// sentence returns line without the marks a runner puts before its steps,
// or "" if what is left is one word at most, such as "Failed".
func sentence(line string) string {
	text := strings.TrimSpace(strings.TrimLeft(line, "│┌└├■●◆◇○▲▪•>*-–◒◐◓◑ "))
	if len(strings.Fields(text)) < 2 {
		return ""
	}
	return text
}

// SignOut signs Claude Code out (`claude auth logout`): of a Claude plan,
// or of an Anthropic Console account.
func (c *Claude) SignOut(ctx context.Context, account *Account) error {
	return signOutWith(ctx, account, c.Path(), "auth", "logout")
}

// SignOut signs Codex out (`codex logout`), which removes its sign-in to
// ChatGPT, or the OpenAI API key it keeps.
func (c *Codex) SignOut(ctx context.Context, account *Account) error {
	return signOutWith(ctx, account, c.Path(), "logout")
}

// openCodeIntegration is one of what `opencode auth list --format json`
// lists: a provider opencode has credentials for, each a connection.
type openCodeIntegration struct {
	ID          string `json:"id"` // e.g. "anthropic"
	Connections []struct {
		ID   string `json:"id"`
		Type string `json:"type"` // e.g. "credential"
	} `json:"connections"`
}

// integrations returns the providers opencode has credentials for, as
// opencode 2 lists them. opencode 1 lists them only as text: then it
// returns an error.
func (o *OpenCode) integrations(ctx context.Context, account *Account) ([]openCodeIntegration, error) {
	out, err := probe(ctx, account, o.Path(), "auth", "list", "--format", "json")
	if err != nil {
		return nil, err
	}
	var list []openCodeIntegration
	if err := json.Unmarshal([]byte(out), &list); err != nil {
		return nil, err
	}
	return list, nil
}

// SignOut signs opencode out of every provider it has credentials for: an
// API key, or a sign-in to a plan, each `opencode auth logout <provider>
// <credential>`. Without a credential, opencode would ask which, in a
// terminal.
func (o *OpenCode) SignOut(ctx context.Context, account *Account) error {
	list, err := o.integrations(ctx, account)
	if err != nil {
		return i18n.Errorf("opencode didn't say what it is signed in to (%v). Sign it out in a terminal, with opencode auth logout.", err)
	}
	for _, in := range list {
		for _, c := range in.Connections {
			if c.ID == "" {
				continue
			}
			if err := signOutWith(ctx, account, o.Path(), "auth", "logout", in.ID, c.ID); err != nil {
				return err
			}
		}
	}
	return nil
}
