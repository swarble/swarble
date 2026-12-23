package server

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestNotes(t *testing.T) {
	o := newOffice(t, testUI)
	if w := o.do(o.member, "PUT", "/api/memory/About%20Us", `{"content":"x"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("note with a bad name: status %d", w.Code)
	}
	var note models.MemoryFile
	if w := o.do(o.member, "PUT", "/api/memory/about-us.md", `{"content":"We make invoices simple."}`, &note); w.Code != http.StatusOK || note.Name != "about-us.md" {
		t.Fatalf("save note: status %d: %s", w.Code, w.Body)
	}
	var files []models.MemoryFile
	if o.do(o.member, "GET", "/api/memory", "", &files); len(files) != 1 || files[0].Content != "" || !files[0].Note {
		t.Fatalf("memory %+v", files)
	}
	if o.do(o.member, "GET", "/api/memory/about-us.md", "", &note); note.Content != "We make invoices simple.\n" {
		t.Fatalf("note %+v", note)
	}
	if w := o.do(o.member, "DELETE", "/api/memory/about-us.md", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete: status %d", w.Code)
	}
	if w := o.do(o.member, "GET", "/api/memory/about-us.md", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("deleted note: status %d", w.Code)
	}
}

// upload sends files, by name, to path as a multipart body, from the browser
// of whoever has token.
func (o *office) upload(token, path string, files map[string]string) *httptest.ResponseRecorder {
	o.t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for name, content := range files {
		w, _ := mw.CreateFormFile("files", name)
		w.Write([]byte(content))
	}
	mw.Close()
	req := httptest.NewRequest("POST", "http://localhost:7700"+path, &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("Origin", "http://localhost:7700")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	w := httptest.NewRecorder()
	o.h.ServeHTTP(w, req)
	return w
}

func TestMemoryUploads(t *testing.T) {
	o := newOffice(t, testUI)
	w := o.upload(o.member, "/api/memory", map[string]string{"Price list.csv": "basic,9"})
	if w.Code != http.StatusCreated || !strings.Contains(w.Body.String(), `"name":"Price list.csv"`) {
		t.Fatalf("upload: status %d: %s", w.Code, w.Body)
	}
	raw := o.do(o.member, "GET", "/api/memory/Price%20list.csv/raw", "", nil)
	if raw.Code != http.StatusOK || raw.Body.String() != "basic,9" || !strings.HasPrefix(raw.Header().Get("Content-Type"), "text/plain") ||
		!strings.Contains(raw.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("raw: status %d, %s: %s", raw.Code, raw.Header(), raw.Body)
	}
	if w := o.do(o.member, "POST", "/api/memory", `{}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("upload without files: status %d", w.Code)
	}
	if w := o.do(o.member, "DELETE", "/api/memory/Price%20list.csv", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete: status %d", w.Code)
	}
}

func TestNoteFields(t *testing.T) {
	o := newOffice(t, testUI)
	var note models.MemoryFile
	o.do(o.member, "PUT", "/api/memory/pricing.md", `{"content":"Pro is 29 USD.","description":"Our prices","always":true}`, &note)
	if note.Description != "Our prices" || note.Always == nil || !*note.Always || note.Content != "Pro is 29 USD.\n" {
		t.Fatalf("note %+v", note)
	}
	// What the body leaves out stays; null "always" is "as it fits".
	o.do(o.member, "PUT", "/api/memory/pricing.md", `{"content":"Pro is 35 USD."}`, &note)
	if note.Description != "Our prices" || note.Always == nil {
		t.Fatalf("a field left out changed: %+v", note)
	}
	note = models.MemoryFile{}
	o.do(o.member, "PUT", "/api/memory/pricing.md", `{"always":null}`, &note)
	if note.Always != nil || note.Content != "Pro is 35 USD.\n" {
		t.Fatalf("always null: %+v", note)
	}
	for body, want := range map[string]int{
		`{"always":"yes"}`: http.StatusBadRequest,
		`{"description":"` + strings.Repeat("x", 400) + `"}`: http.StatusBadRequest,
	} {
		if w := o.do(o.member, "PUT", "/api/memory/pricing.md", body, nil); w.Code != want {
			t.Errorf("PUT %s: status %d", body[:min(len(body), 30)], w.Code)
		}
	}
	// A new note needs its text.
	if w := o.do(o.member, "PUT", "/api/memory/new.md", `{"description":"x"}`, nil); w.Code != http.StatusNotFound {
		t.Fatalf("a new note without text: status %d", w.Code)
	}

	// An uploaded file: its description only.
	o.upload(o.member, "/api/memory", map[string]string{"Price list.csv": "basic,9"})
	var f models.MemoryFile
	if w := o.do(o.member, "PUT", "/api/memory/Price%20list.csv", `{"description":"Prices, by plan"}`, &f); w.Code != http.StatusOK || f.Description != "Prices, by plan" {
		t.Fatalf("describe a file: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "PUT", "/api/memory/Price%20list.csv", `{"content":"x"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("a file's text: status %d", w.Code)
	}

	// Versions, saved by whom, and one brought back.
	var versions []models.NoteVersion
	o.do(o.member, "GET", "/api/memory/pricing.md/versions", "", &versions)
	if len(versions) != 3 || versions[0].SavedBy != "Sam Lee" || versions[0].Content != "" {
		t.Fatalf("versions %+v", versions)
	}
	var v models.NoteVersion
	o.do(o.member, "GET", "/api/memory/pricing.md/versions/"+itoa(versions[2].ID), "", &v)
	if !strings.Contains(v.Content, "Pro is 29 USD.") {
		t.Fatalf("first version %+v", v)
	}
	o.do(o.member, "POST", "/api/memory/pricing.md/versions/"+itoa(v.ID)+"/restore", "", &note)
	if note.Content != "Pro is 29 USD.\n" || note.Always == nil {
		t.Fatalf("restored %+v", note)
	}

	// What agents are told of it.
	var plan models.MemoryPlan
	o.do(o.member, "GET", "/api/memory-budget", "", &plan)
	if plan.Budget.Window != 200_000 || len(plan.Full) != 1 || plan.Full[0] != "pricing.md" || len(plan.Index) != 1 || plan.Used == 0 {
		t.Fatalf("plan %+v", plan)
	}
	if w := o.do(o.member, "GET", "/api/memory-budget?window=8000", "", &plan); w.Code != http.StatusOK || plan.Budget.Total != 1200 {
		t.Fatalf("plan of a small window: %+v", plan)
	}
}

func TestAgentTopics(t *testing.T) {
	o := newOffice(t, testUI)
	var a models.Agent
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, &a)
	var topic models.MemoryFile
	if w := o.do(o.member, "PUT", "/api/agents/writer/memory/topics/customers.md", `{"content":"- Ada runs a shop."}`, &topic); w.Code != http.StatusOK || topic.Name != "customers.md" {
		t.Fatalf("save topic: status %d: %s", w.Code, w.Body)
	}
	var m models.AgentMemory
	o.do(o.member, "GET", "/api/agents/writer/memory", "", &m)
	if len(m.Topics) != 1 || m.Topics[0].Name != "customers.md" || m.Told != models.BudgetFor(200_000).Agent {
		t.Fatalf("memory %+v", m)
	}
	if o.do(o.member, "GET", "/api/agents/writer/memory/topics/customers.md", "", &topic); topic.Content != "- Ada runs a shop.\n" {
		t.Fatalf("topic %+v", topic)
	}
	if w := o.do(o.member, "PUT", "/api/agents/writer/memory/topics/Bad%20Name", `{"content":"x"}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("a bad name: status %d", w.Code)
	}
	if w := o.do(o.member, "DELETE", "/api/agents/writer/memory/topics/customers.md", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("delete: status %d", w.Code)
	}
	if w := o.do(o.member, "DELETE", "/api/agents/writer/memory/topics/customers.md", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("delete again: status %d", w.Code)
	}
}

func TestLibrarianAPI(t *testing.T) {
	o := newOffice(t, testUI)
	ctx := context.Background()
	o.do(o.member, "POST", "/api/agents", `{"name":"Librarian"}`, nil)
	if w := o.do(o.member, "PUT", "/api/librarian", `{"on":true,"agent_id":"librarian"}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member turns it on: status %d", w.Code)
	}
	for body, want := range map[string]int{`{"on":true}`: http.StatusBadRequest, `{"on":true,"agent_id":"nobody"}`: http.StatusBadRequest} {
		if w := o.do(o.admin, "PUT", "/api/librarian", body, nil); w.Code != want {
			t.Errorf("PUT %s: status %d", body, w.Code)
		}
	}
	var l models.Librarian
	o.do(o.admin, "PUT", "/api/librarian", `{"on":true,"agent_id":"librarian"}`, &l)
	if !l.On || l.NextAt == 0 || l.UpdatedBy != "Alex Morgan" || l.UserID != o.alex.ID {
		t.Fatalf("librarian %+v", l)
	}
	var run models.Run
	if w := o.do(o.admin, "POST", "/api/librarian/review", "", &run); w.Code != http.StatusCreated || run.Purpose != models.PurposeLibrarian {
		t.Fatalf("review now: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.admin, "POST", "/api/librarian/review", "", nil); w.Code != http.StatusConflict {
		t.Fatalf("a second review while the first goes: status %d", w.Code)
	}

	o.st.SaveNote(ctx, "pricing.md", "Pro is 29 USD.")
	g, _ := o.st.AddSuggestion(ctx, models.Suggestion{RunID: run.ID, Name: "pricing.md", Kind: models.SuggestNote, Content: "Pro is 35 USD.", Reason: "The price list says so."})
	var list []models.Suggestion
	o.do(o.member, "GET", "/api/suggestions?status=open", "", &list)
	if len(list) != 1 || list[0].Current != "Pro is 29 USD.\n" {
		t.Fatalf("suggestions %+v", list)
	}
	var decided models.Suggestion
	if w := o.do(o.member, "POST", "/api/suggestions/"+itoa(g.ID)+"/accept", "", &decided); w.Code != http.StatusOK || decided.DecidedBy != "Sam Lee" {
		t.Fatalf("accept: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "POST", "/api/suggestions/"+itoa(g.ID)+"/decline", "", nil); w.Code != http.StatusConflict {
		t.Fatalf("decline after accepting: status %d", w.Code)
	}
	if note, _ := o.st.MemoryNote(ctx, "pricing.md"); note.Content != "Pro is 35 USD.\n" {
		t.Fatalf("note after accepting %+v", note)
	}
}
