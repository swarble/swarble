package server

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swarble/swarble/internal/i18n"
	"github.com/swarble/swarble/internal/integrations/chattext"
)

// attentionItem is something that waits for the person signed in, as a
// notification shows it. ID names the notification, which a newer one
// about the same takes the place of; Key changes when there is something
// new to say about it.
type attentionItem struct {
	ID    string `json:"id"`
	Key   string `json:"key"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Link  string `json:"link"` // its page, relative to Swarble's address
	Count int    `json:"count"`
}

// attention answers GET /api/attention: what waits for the person signed
// in, in their language: the open questions to them or to everyone, and the
// agents' replies they haven't read. Badge is how many. Swarble for Mac asks
// it every few seconds, even while its window is closed, for the number on
// its icons and its notifications (the apple repository's Attention.swift):
// what counts, and what a notification says, is decided here.
func (s *server) attention(c *gin.Context) {
	ctx := c.Request.Context()
	lang := i18n.Language(ctx)
	me := currentUser(c)
	agents, err := s.store.Agents(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	questions, err := s.store.OpenQuestions(ctx)
	if err != nil {
		fail(c, err)
		return
	}
	unread, err := s.store.Unread(ctx, me.ID, me.CreatedAt)
	if err != nil {
		fail(c, err)
		return
	}
	names := make(map[string]string, len(agents))
	for _, a := range agents {
		names[a.ID] = a.Name
	}
	items := []attentionItem{}
	badge := 0
	for _, q := range questions {
		name, ok := names[q.AgentID]
		if !ok || (q.To != 0 && q.To != me.ID) {
			continue
		}
		title := i18n.Sprintf(lang, "%s asks you", name)
		if q.To == 0 {
			title = i18n.Sprintf(lang, "%s asks everyone", name)
		}
		body := q.Title
		if body == "" {
			body = chattext.Plain(q.About)
		}
		id := fmt.Sprintf("question-%d", q.ID)
		items = append(items, attentionItem{ID: id, Key: id, Title: title, Body: clipped(body, 180), Link: fmt.Sprintf("#/posts/%d", q.RootID), Count: 1})
		badge++
	}
	for _, a := range agents {
		u, ok := unread[a.ID]
		if !ok || u.Count <= 0 {
			continue
		}
		title := i18n.Sprintf(lang, "%s replied", a.Name)
		if u.Count > 1 {
			title = i18n.Sprintf(lang, "%s replied %d times", a.Name, u.Count)
		}
		items = append(items, attentionItem{
			ID:    "unread-" + a.ID,
			Key:   fmt.Sprintf("unread-%s-%d-%d", a.ID, u.RunID, u.Count),
			Title: title,
			Body:  clipped(chattext.Plain(u.Text), 180),
			Link:  fmt.Sprintf("#/posts/%d", u.RootID),
			Count: u.Count,
		})
		badge += u.Count
	}
	c.JSON(http.StatusOK, gin.H{"badge": badge, "items": items})
}

// clipped cuts text to n characters at most, with an ellipsis where it cut.
func clipped(text string, n int) string {
	text = strings.Join(strings.Fields(text), " ")
	if r := []rune(text); len(r) > n {
		return strings.TrimSpace(string(r[:n-1])) + "…"
	}
	return text
}
