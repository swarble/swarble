package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestPeople(t *testing.T) {
	o := newOffice(t, testUI)

	var created struct {
		Invite models.Invite `json:"invite"`
		Token  string        `json:"token"`
	}
	if w := o.do(o.admin, "POST", "/api/invites", `{"role":"member"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("invite with a role that doesn't exist: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/invites", `{"role":"editor"}`, &created); w.Code != http.StatusCreated || created.Token == "" {
		t.Fatalf("invite: status %d: %s", w.Code, w.Body)
	}
	var invites []models.Invite
	if o.do(o.admin, "GET", "/api/invites", "", &invites); len(invites) != 1 || invites[0].InvitedBy != "Alex Morgan" {
		t.Fatalf("invites %+v", invites)
	}

	// The person opens the link, signed out.
	var invite struct {
		Role      string `json:"role"`
		InvitedBy string `json:"invited_by"`
	}
	if w := o.do("", "GET", "/api/join/"+created.Token, "", &invite); w.Code != http.StatusOK || invite.InvitedBy != "Alex Morgan" {
		t.Fatalf("invite by link: status %d: %s", w.Code, w.Body)
	}
	join := `{"name":"Priya Shah","email":"priya@example.com","password":"` + password + `"}`
	w := o.do("", "POST", "/api/join/"+created.Token, join, nil)
	if w.Code != http.StatusCreated || cookie(w) == "" {
		t.Fatalf("join: status %d: %s", w.Code, w.Body)
	}
	if w := o.do("", "POST", "/api/join/"+created.Token, join, nil); w.Code != http.StatusNotFound {
		t.Fatalf("second use of the link: status %d", w.Code)
	}
	if w := o.do("", "GET", "/api/join/not-a-token", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("made-up link: status %d", w.Code)
	}

	var users []models.User
	if o.do(o.admin, "GET", "/api/users", "", &users); len(users) != 3 {
		t.Fatalf("people %+v", users)
	}
	sam := fmt.Sprintf("/api/users/%d", o.sam.ID)
	var u models.User
	if w := o.do(o.admin, "PUT", sam, `{"role":"admin"}`, &u); w.Code != http.StatusOK || u.Role != models.RoleAdmin {
		t.Fatalf("make Sam an admin: status %d: %s", w.Code, w.Body)
	}
	// Only an owner makes an owner, or changes one.
	if w := o.do(o.member, "PUT", sam, `{"role":"owner"}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("an admin makes themselves an owner: status %d", w.Code)
	}
	if w := o.do(o.member, "PUT", fmt.Sprintf("/api/users/%d", o.alex.ID), `{"title":"Boss"}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("an admin changes an owner: status %d", w.Code)
	}
	// A profile: the person's own, or one an admin changes.
	var me models.User
	if w := o.do(o.member, "PUT", "/api/me", `{"title":" Head of sales ","about":"I sell."}`, &me); w.Code != http.StatusOK || me.Title != "Head of sales" || me.About != "I sell." {
		t.Fatalf("profile: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "PUT", "/api/me", `{"title":"`+strings.Repeat("x", 61)+`"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("a title too long: status %d", w.Code)
	}
	if w := o.do(o.admin, "PUT", sam, `{"title":"Sales"}`, &u); w.Code != http.StatusOK || u.Title != "Sales" || u.About != "I sell." {
		t.Fatalf("an owner changes Sam's title: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.admin, "DELETE", fmt.Sprintf("/api/users/%d", o.alex.ID), "", nil); w.Code != http.StatusConflict {
		t.Fatalf("removing yourself: status %d", w.Code)
	}
	if w := o.do(o.admin, "DELETE", sam, "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("remove Sam: status %d", w.Code)
	}
	if w := o.do(o.member, "GET", "/api/agents", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("Sam, removed, still signed in: status %d", w.Code)
	}
	if w := o.do(o.admin, "PUT", fmt.Sprintf("/api/users/%d", o.alex.ID), `{"role":"admin"}`, nil); w.Code != http.StatusConflict {
		t.Fatalf("last owner made an admin: status %d", w.Code)
	}
}

func TestProviders(t *testing.T) {
	o := newOffice(t, testUI)
	// The providers aren't asked: a stand-in answers for them.
	asked := 0
	askProvider = func(ctx context.Context, p models.Provider, key, address string) ([]string, error) {
		asked++
		switch {
		case key == "sk-ant-api03-refused-refused-refused":
			return nil, fmt.Errorf("%w: invalid x-api-key", errKeyRefused)
		case address == "http://10.0.0.9:11434":
			return nil, errors.New("connection refused")
		}
		return []string{p.ID + "-model"}, nil
	}
	t.Cleanup(func() { askProvider = providerModels })

	const key = "sk-ant-api03-0123456789abcdef4f2a"
	var res struct {
		Provider models.Provider `json:"provider"`
		Models   []string        `json:"models"`
	}
	if w := o.do(o.admin, "PUT", "/api/providers/anthropic", `{"key":"`+key+`"}`, &res); w.Code != http.StatusOK || !res.Provider.Ready || !res.Provider.Added ||
		res.Provider.KeyHint != "sk-ant-…4f2a" || len(res.Models) != 1 {
		t.Fatalf("set key: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.admin, "GET", "/api/providers", "", nil); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "0123456789abcdef") {
		t.Fatalf("providers show the key: %s", w.Body)
	}
	if w := o.do(o.admin, "PUT", "/api/providers/anthropic", `{"key":"two words"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("key with a space: status %d", w.Code)
	}
	if w := o.do(o.admin, "PUT", "/api/providers/anthropic", `{"key":"sk-ant-api03-refused-refused-refused","force":true}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("a key the provider refuses: status %d", w.Code)
	}
	if p, _ := o.st.Provider(context.Background(), "anthropic"); p.KeyHint != "sk-ant-…4f2a" {
		t.Fatalf("a refused key was saved: %+v", p)
	}
	if w := o.do(o.admin, "PUT", "/api/providers/ollama", `{"address":"not an address"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("bad Ollama address: status %d", w.Code)
	}
	// An Ollama that doesn't answer is saved only if the admin says so.
	if w := o.do(o.admin, "PUT", "/api/providers/ollama", `{"address":"http://10.0.0.9:11434"}`, nil); w.Code != http.StatusBadGateway {
		t.Fatalf("Ollama that doesn't answer: status %d", w.Code)
	}
	if w := o.do(o.admin, "PUT", "/api/providers/ollama", `{"address":"http://10.0.0.9:11434/","force":true}`, &res); w.Code != http.StatusOK || res.Provider.Address != "http://10.0.0.9:11434" {
		t.Fatalf("Ollama address: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.admin, "PUT", "/api/providers/nothing", `{"key":"x"}`, nil); w.Code != http.StatusNotFound {
		t.Fatalf("provider that doesn't exist: status %d", w.Code)
	}

	// Members see the models, which the provider is asked for once in a while.
	var list struct {
		Models []string `json:"models"`
		Error  string   `json:"error"`
	}
	before := asked
	if o.do(o.member, "GET", "/api/models?provider=anthropic", "", &list); len(list.Models) != 1 || list.Models[0] != "anthropic-model" || asked != before {
		t.Fatalf("models %+v, asked %d times", list, asked-before)
	}
	if o.do(o.member, "GET", "/api/models?provider=anthropic&fresh=1", "", &list); asked != before+1 {
		t.Fatalf("fresh models didn't ask the provider")
	}
	if o.do(o.member, "GET", "/api/models?provider=openai", "", &list); len(list.Models) != 0 || !strings.Contains(list.Error, "no OpenAI API key") {
		t.Fatalf("models without a key %+v", list)
	}

	var p models.Provider
	if w := o.do(o.admin, "DELETE", "/api/providers/anthropic", "", &p); w.Code != http.StatusOK || p.HasKey || p.Added {
		t.Fatalf("remove: status %d: %s", w.Code, w.Body)
	}
}
