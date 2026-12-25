package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations"
	"github.com/swarble/swarble/internal/integrations/slack"
	"github.com/swarble/swarble/internal/integrations/telegram"
	"github.com/swarble/swarble/internal/models"
	"github.com/swarble/swarble/internal/store"
)

// listIntegrations answers GET /api/integrations: the integrations, by
// name, without their secrets, the kinds there are, and the manifest of
// the Slack app to make for Swarble ({integrations, types,
// slack_manifest}), for everyone who picks them for agents, in the
// company's language.
func (s *server) listIntegrations(c *gin.Context) {
	list, err := s.store.Integrations(c.Request.Context())
	if err != nil {
		fail(c, err)
		return
	}
	lang := i18n.Language(c.Request.Context())
	for i := range list {
		list[i] = integrations.View(lang, list[i])
	}
	c.JSON(http.StatusOK, gin.H{"integrations": list, "types": integrations.KindsIn(lang), "slack_manifest": slack.Manifest(lang, "Swarble")})
}

// integrationInput is an integration as an admin adds or changes it, or
// tests its settings.
type integrationInput struct {
	ID     string            `json:"id"`   // of the integration whose stored secrets fill in those left out (test)
	Type   string            `json:"type"` // of a new one
	Name   *string           `json:"name"` // empty or left out names a new one after its account
	Values map[string]string `json:"values"`
}

// cleanName collapses the spaces of an integration's name.
func cleanName(s string) string { return strings.Join(strings.Fields(s), " ") }

// checkIntegration checks the name of integration in, and that no other
// of list has it, nor, for a Telegram integration, its bot. If something is
// wrong, it answers the request and returns false.
func checkIntegration(c *gin.Context, in models.Integration, list []models.Integration) bool {
	for _, o := range list {
		if o.ID == in.ID {
			continue
		}
		if strings.EqualFold(o.Name, in.Name) {
			writeError(c, http.StatusConflict, "There is an integration called %s already: give this one another name.", o.Name)
			return false
		}
		if in.Type == "telegram" && o.Type == "telegram" && in.Secrets[telegram.FieldToken] != "" && o.Secrets[telegram.FieldToken] == in.Secrets[telegram.FieldToken] {
			writeError(c, http.StatusConflict, "Another Telegram integration has this bot: Telegram lets one program at a time hear a bot, so make another with @BotFather")
			return false
		}
	}
	if r := []rune(in.Name); len(r) == 0 || len(r) > models.MaxIntegrationName {
		writeError(c, http.StatusBadRequest, "An integration's name is 1 to 60 characters.")
		return false
	}
	return true
}

// addIntegration answers POST /api/integrations: it adds the integration
// in the body ({type, name, values}).
func (s *server) addIntegration(c *gin.Context) {
	var body integrationInput
	if !readJSON(c, &body) {
		return
	}
	k := integrations.KindOf(body.Type)
	if k == nil {
		writeError(c, http.StatusBadRequest, "Swarble has no integration of that kind.")
		return
	}
	ctx := c.Request.Context()
	list, err := s.store.Integrations(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	if len(list) >= models.MaxIntegrations {
		writeError(c, http.StatusBadRequest, "Swarble keeps at most 50 integrations: remove one first.")
		return
	}
	values, secrets, err := integrations.Merge(i18n.Language(c.Request.Context()), k, models.Integration{}, body.Values)
	if err != nil {
		writeErr(c, http.StatusBadRequest, err)
		return
	}
	in := models.Integration{Type: k.Type, Values: values, Secrets: secrets}
	if body.Name != nil {
		in.Name = cleanName(*body.Name)
	}
	if in.Name == "" {
		in.Name = uniqueName(integrations.DefaultName(k, in.Settings()), list)
	}
	if !checkIntegration(c, in, list) {
		return
	}
	in, err = s.store.AddIntegration(ctx, in, currentUser(c).ID)
	if err != nil {
		fail(c, err)
		return
	}
	slog.Info("integration added", "integration", in.ID, "type", in.Type)
	s.wakeBots()
	c.JSON(http.StatusCreated, integrations.View(i18n.Language(c.Request.Context()), in))
}

// uniqueName is name, or "name 2", "name 3"… if an integration of list has
// it.
func uniqueName(name string, list []models.Integration) string {
	out := name
	for n := 2; slices.ContainsFunc(list, func(o models.Integration) bool { return strings.EqualFold(o.Name, out) }); n++ {
		out = name + " " + strconv.Itoa(n)
	}
	return out
}

// updateIntegration answers PUT /api/integrations/:id: it changes the
// integration's name or settings ({name, values}). A secret setting left
// out or empty keeps its value.
func (s *server) updateIntegration(c *gin.Context) {
	var body integrationInput
	if !readJSON(c, &body) {
		return
	}
	ctx := c.Request.Context()
	in, err := s.store.Integration(ctx, c.Param("id"))
	if err != nil {
		fail(c, err)
		return
	}
	k := integrations.KindOf(in.Type)
	if k == nil {
		writeError(c, http.StatusConflict, "This Swarble doesn't know integrations of the kind %s: remove it.", in.Type)
		return
	}
	if body.Values != nil {
		values, secrets, err := integrations.Merge(i18n.Language(c.Request.Context()), k, in, body.Values)
		if err != nil {
			writeErr(c, http.StatusBadRequest, err)
			return
		}
		in.Values, in.Secrets = values, secrets
	}
	if body.Name != nil {
		in.Name = cleanName(*body.Name)
	}
	list, err := s.store.Integrations(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	if !checkIntegration(c, in, list) {
		return
	}
	in, err = s.store.UpdateIntegration(ctx, in, currentUser(c).ID)
	if err != nil {
		fail(c, err)
		return
	}
	slog.Info("integration changed", "integration", in.ID)
	s.wakeBots()
	c.JSON(http.StatusOK, integrations.View(i18n.Language(c.Request.Context()), in))
}

// deleteIntegration answers DELETE /api/integrations/:id. The agents that
// used it stop having it: their AGENT.md lists it no more.
func (s *server) deleteIntegration(c *gin.Context) {
	ctx := c.Request.Context()
	id := c.Param("id")
	if err := s.store.DeleteIntegration(ctx, id); err != nil {
		fail(c, err)
		return
	}
	if err := s.dropIntegration(ctx, id); err != nil {
		fail(c, err)
		return
	}
	slog.Info("integration removed", "integration", id)
	s.wakeBots()
	c.Status(http.StatusNoContent)
}

// dropIntegration takes integration id out of every agent that uses it.
func (s *server) dropIntegration(ctx context.Context, id string) error {
	agents, err := s.store.Agents(ctx)
	if err != nil {
		return err
	}
	for _, a := range agents {
		if !slices.Contains(a.Integrations, id) {
			continue
		}
		a.Integrations = slices.DeleteFunc(a.Integrations, func(x string) bool { return x == id })
		if _, err := s.store.UpdateAgent(ctx, a); err != nil {
			return err
		}
	}
	return nil
}

// testIntegration answers POST /api/integrations/test: it checks the
// settings in the body ({type, values}, or {id, values} for one that
// exists, whose stored secrets fill in those left out) against the
// service, without saving them. It answers with what it found
// (integrations.TestResult), which says whether it connected.
func (s *server) testIntegration(c *gin.Context) {
	var body integrationInput
	if !readJSON(c, &body) {
		return
	}
	stored := models.Integration{}
	if body.ID != "" {
		in, err := s.store.Integration(c.Request.Context(), body.ID)
		if err != nil {
			fail(c, err)
			return
		}
		stored, body.Type = in, in.Type
	}
	k := integrations.KindOf(body.Type)
	if k == nil {
		writeError(c, http.StatusBadRequest, "Swarble has no integration of that kind.")
		return
	}
	values, secrets, err := integrations.Merge(i18n.Language(c.Request.Context()), k, stored, body.Values)
	if err != nil {
		writeErr(c, http.StatusBadRequest, err)
		return
	}
	res := integrations.Test(c.Request.Context(), k, models.Integration{Values: values, Secrets: secrets}.Settings())
	c.JSON(http.StatusOK, res)
}

// telegramOf returns the Telegram integration of the request's path, and
// the bots. If there is none, or no bot to hear it, it answers the request
// and returns false.
func (s *server) telegramOf(c *gin.Context) (models.Integration, bool) {
	in, err := s.store.Integration(c.Request.Context(), c.Param("id"))
	if err == nil && in.Type != "telegram" {
		err = store.ErrNotFound
	}
	if err != nil {
		fail(c, err)
		return in, false
	}
	if s.host.Bots == nil {
		writeError(c, http.StatusConflict, "Swarble doesn't hear Telegram bots here.")
		return in, false
	}
	if in.Secrets[telegram.FieldToken] == "" {
		writeError(c, http.StatusConflict, "Give the integration its bot's token first.")
		return in, false
	}
	return in, true
}

// telegramLink answers POST /api/integrations/:id/telegram/link: the links
// that add the integration's bot to a chat and link the chat to it (see
// integrations.Link), which work once, for an hour.
func (s *server) telegramLink(c *gin.Context) {
	in, ok := s.telegramOf(c)
	if !ok {
		return
	}
	link, err := s.host.Bots.Link(c.Request.Context(), in)
	if err != nil {
		writeErr(c, http.StatusBadGateway, errors.New(sentence(i18n.Text(i18n.Language(c.Request.Context()), err)))) // what Telegram said
		return
	}
	c.JSON(http.StatusOK, link)
}

// telegramChats answers GET /api/integrations/:id/telegram/chats: the
// chats linked to the integration, and its bot ({bot, chats}).
func (s *server) telegramChats(c *gin.Context) {
	in, ok := s.telegramOf(c)
	if !ok {
		return
	}
	bot, chats, err := s.host.Bots.Chats(c.Request.Context(), in)
	if err != nil {
		writeErr(c, http.StatusBadGateway, errors.New(sentence(i18n.Text(i18n.Language(c.Request.Context()), err)))) // what Telegram said
		return
	}
	c.JSON(http.StatusOK, gin.H{"bot": bot, "chats": chats})
}

// unlinkTelegramChat answers DELETE /api/integrations/:id/telegram/chats/:chat:
// the bot leaves the chat, and agents send there no more.
func (s *server) unlinkTelegramChat(c *gin.Context) {
	in, ok := s.telegramOf(c)
	if !ok {
		return
	}
	if err := s.host.Bots.Unlink(c.Request.Context(), in, c.Param("chat")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(c, http.StatusNotFound, "That chat isn't linked to this integration.")
			return
		}
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// wakeBots tells the Telegram bots that the integrations changed.
func (s *server) wakeBots() {
	if s.host.Bots != nil {
		s.host.Bots.Wake()
	}
}

// sentence is s from a capital letter.
func sentence(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}
