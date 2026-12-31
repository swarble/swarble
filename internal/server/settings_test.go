package server

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestAccess(t *testing.T) {
	o := newOffice(t, testUI)
	body := `{"files":"anywhere","commands":true,"sandbox":false,"only":["git"," npm ","git"],"web":true,"sites":["https://GitHub.com/acme"]}`
	if w := o.do(o.member, "PUT", "/api/access", body, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member changes the access: status %d", w.Code)
	}
	var a models.Access
	if w := o.do(o.admin, "PUT", "/api/access", body, &a); w.Code != http.StatusOK {
		t.Fatalf("access: status %d: %s", w.Code, w.Body)
	}
	if a.Files != models.FilesAnywhere || a.Sandbox || !slices.Equal(a.Only, []string{"git", "npm"}) || !slices.Equal(a.Sites, []string{"github.com"}) {
		t.Fatalf("access as kept: %+v", a)
	}
	if w := o.do(o.admin, "PUT", "/api/access", `{"only":["rm -rf /"]}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("a command line for a program: status %d", w.Code)
	}
	var info struct {
		Access models.Access `json:"access"`
	}
	if o.do(o.member, "GET", "/api/info", "", &info); info.Access.Files != models.FilesAnywhere {
		t.Fatalf("info shows the access %+v", info.Access)
	}
}

func TestSecrets(t *testing.T) {
	o := newOffice(t, testUI)
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)
	o.do(o.member, "POST", "/api/agents", `{"name":"Analyst"}`, nil)

	if w := o.do(o.member, "PUT", "/api/secrets/STRIPE_API_KEY", `{"value":"x"}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member adds a secret: status %d", w.Code)
	}
	for _, name := range []string{"PATH", "lowercase", "GIT_ASKPASS", "ANTHROPIC_API_KEY"} {
		if w := o.do(o.admin, "PUT", "/api/secrets/"+name, `{"value":"x"}`, nil); w.Code != http.StatusBadRequest {
			t.Errorf("a secret named %s: status %d", name, w.Code)
		}
	}
	if w := o.do(o.admin, "PUT", "/api/secrets/STRIPE_API_KEY", `{"description":"Stripe"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("a new secret without a value: status %d", w.Code)
	}
	w := o.do(o.admin, "PUT", "/api/secrets/STRIPE_API_KEY", `{"description":"Stripe","value":"rk_live_0123456789abcdef"}`, nil)
	if w.Code != http.StatusOK || strings.Contains(w.Body.String(), "rk_live_0123456789abcdef") || !strings.Contains(w.Body.String(), `"hint":"…cdef"`) {
		t.Fatalf("add a secret: status %d: %s", w.Code, w.Body)
	}
	// Changing what it is for keeps its value; the agents it is picked for get it.
	o.do(o.admin, "PUT", "/api/secrets/STRIPE_API_KEY", `{"description":"Stripe, read only"}`, nil)
	values, _ := o.st.SecretValues(context.Background(), []string{"STRIPE_API_KEY", "NOPE"})
	if len(values) != 1 || values[0].Value != "rk_live_0123456789abcdef" || values[0].Description != "Stripe, read only" {
		t.Fatalf("the secrets of runs: %+v", values)
	}
	if values, _ := o.st.SecretValues(context.Background(), nil); len(values) != 0 {
		t.Fatalf("the secrets of an agent with none: %+v", values)
	}
	if w := o.do(o.admin, "DELETE", "/api/secrets/STRIPE_API_KEY", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete a secret: status %d", w.Code)
	}
}

func TestRepositories(t *testing.T) {
	o := newOffice(t, testUI)
	body := `{"name":"website","url":"https://github.com/acme/website","token":"ghp_0123456789","force":true}`
	if w := o.do(o.member, "POST", "/api/repositories", body, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member adds a repository: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/repositories", `{"name":"Web Site","url":"https://github.com/acme/website","force":true}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("a repository named Web Site: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/repositories", `{"name":"website","url":"file:///etc","force":true}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("a file:// repository: status %d", w.Code)
	}
	if w := o.do(o.admin, "POST", "/api/repositories", body, nil); w.Code != http.StatusCreated || strings.Contains(w.Body.String(), "ghp_") {
		t.Fatalf("add a repository: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.admin, "POST", "/api/repositories", body, nil); w.Code != http.StatusConflict {
		t.Fatalf("the same name again: status %d", w.Code)
	}
	var repos []models.Repository
	if o.do(o.member, "GET", "/api/repositories", "", &repos); len(repos) != 1 || !repos[0].HasToken || repos[0].AddedBy != "Alex Morgan" {
		t.Fatalf("repositories %+v", repos)
	}
	// A folder that isn't there doesn't pass the check.
	if w := o.do(o.admin, "POST", "/api/repositories", `{"name":"local","url":"/nowhere/at/all"}`, nil); w.Code != http.StatusBadGateway {
		t.Fatalf("a folder that isn't there: status %d", w.Code)
	}
	// An agent works on it.
	var a models.Agent
	o.do(o.member, "POST", "/api/agents", `{"name":"Dev","repositories":["website","website"]}`, &a)
	if !slices.Equal(a.Repositories, []string{"website"}) {
		t.Fatalf("the agent's repositories %v", a.Repositories)
	}
}

func TestSkillRunsAndFeed(t *testing.T) {
	o := newOffice(t, testUI)
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)
	o.do(o.member, "POST", "/api/agents/writer/skills", `{"name":"joke","description":"Tells a joke.","instructions":"Tell one."}`, nil)
	o.do(o.member, "POST", "/api/agents/writer/skills", `{"name":"page-audit","description":"Audits a page.","input":"the page's address","instructions":"Read it."}`, nil)

	var run models.Run
	if w := o.do(o.member, "POST", "/api/agents/writer/runs", `{"skill":"joke"}`, &run); w.Code != http.StatusCreated || run.Skill != "joke" {
		t.Fatalf("run a skill with a click: status %d: %s", w.Code, w.Body)
	}
	var e struct{ Error string }
	if w := o.do(o.member, "POST", "/api/agents/writer/runs", `{"skill":"page-audit"}`, &e); w.Code != http.StatusBadRequest || !strings.Contains(e.Error, "the page's address") {
		t.Fatalf("a skill that needs something, without it: status %d: %s", w.Code, e.Error)
	}
	o.do(o.member, "POST", "/api/agents/writer/runs", `{"skill":"page-audit","prompt":"https://acme.com"}`, nil)
	if w := o.do(o.member, "POST", "/api/agents/writer/runs", `{"skill":"nothing"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("a skill the agent hasn't: status %d", w.Code)
	}
	o.do(o.member, "POST", replyPath(run.ID), `{"prompt":"another"}`, nil)

	// The feed: the conversation where something happened last first.
	var feed []models.Run
	o.do(o.member, "GET", "/api/feed", "", &feed)
	if len(feed) != 2 || feed[0].ID != run.ID || len(feed[0].Replies) != 1 || feed[0].LastID != feed[0].Replies[0].ID {
		t.Fatalf("feed %+v", feed)
	}
	if o.do(o.member, "GET", "/api/feed?before="+itoa(feed[0].LastID), "", &feed); len(feed) != 1 || feed[0].Skill != "page-audit" {
		t.Fatalf("the feed's next page %+v", feed)
	}
}

func TestAgentMemoryAndFiles(t *testing.T) {
	o := newOffice(t, testUI)
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)
	var m models.AgentMemory
	if o.do(o.member, "GET", "/api/agents/writer/memory", "", &m); m.Content != "" || m.UpdatedAt != 0 {
		t.Fatalf("a new agent's memory %+v", m)
	}
	if w := o.do(o.member, "PUT", "/api/agents/writer/memory", `{"content":"# People\n- Ada wants tables."}`, &m); w.Code != http.StatusOK || m.UpdatedAt == 0 {
		t.Fatalf("save a memory: status %d: %s", w.Code, w.Body)
	}
	// It stays in the agent's workspace: not one of the company's files.
	var files []models.File
	if o.do(o.member, "GET", "/api/files/recent", "", &files); len(files) != 0 {
		t.Fatalf("the company's files %+v", files)
	}
	if o.do(o.member, "PUT", "/api/agents/writer/memory", `{"content":"  "}`, &m); m.Content != "" {
		t.Fatalf("a cleared memory %+v", m)
	}
}

func TestDataAndBackup(t *testing.T) {
	o := newOffice(t, testUI)
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)
	o.st.SaveFile(context.Background(), "reports", "may.md", strings.NewReader("May"))
	if w := o.do(o.member, "GET", "/api/backup", "", nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member downloads a backup: status %d", w.Code)
	}
	var data struct {
		Folder string
		Parts  []struct {
			Name  string
			Bytes int64
		}
	}
	// The artifacts' folder isn't listed: artifacts are off unless SWARBLE_ARTIFACTS=1.
	if o.do(o.admin, "GET", "/api/data", "", &data); data.Folder == "" || len(data.Parts) != 7 || data.Parts[0].Bytes == 0 ||
		data.Parts[4].Name != "files" || data.Parts[4].Bytes != 3 || slices.ContainsFunc(data.Parts, func(p struct {
		Name  string
		Bytes int64
	}) bool {
		return p.Name == "artifacts"
	}) {
		t.Fatalf("data %+v", data)
	}
	w := o.do(o.admin, "GET", "/api/backup", "", nil)
	gz, err := gzip.NewReader(w.Body)
	if err != nil {
		t.Fatalf("backup: status %d: %v", w.Code, err)
	}
	var names []string
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, hdr.Name)
	}
	for _, want := range []string{"swarble-data/swarble.db", "swarble-data/secret.key", "swarble-data/agents/writer/AGENT.md", "swarble-data/files/reports/may.md"} {
		if !slices.Contains(names, want) {
			t.Errorf("the backup lacks %s: %v", want, names)
		}
	}
}

func replyPath(id int64) string { return "/api/runs/" + itoa(id) + "/replies" }

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
