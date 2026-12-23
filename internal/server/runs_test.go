package server

import (
	"net/http"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestRuns(t *testing.T) {
	o := newOffice(t, testUI)
	o.do(o.member, "POST", "/api/agents", `{"name":"Writer"}`, nil)

	if w := o.do(o.member, "POST", "/api/agents/writer/runs", `{"prompt":"  "}`, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("run without a task: status %d, want 400", w.Code)
	}
	var run models.Run
	if w := o.do(o.member, "POST", "/api/agents/writer/runs", `{"prompt":"draft the launch post"}`, &run); w.Code != http.StatusCreated {
		t.Fatalf("start run: status %d: %s", w.Code, w.Body)
	}
	if run.Status != models.StatusQueued || run.UserName != "Sam Lee" {
		t.Fatalf("new run %+v, want queued, given by Sam Lee", run)
	}
	if w := o.do(o.member, "POST", "/api/agents/nobody/runs", `{"prompt":"hi"}`, nil); w.Code != http.StatusNotFound {
		t.Fatalf("run of a missing agent: status %d, want 404", w.Code)
	}

	// A reply to a reply joins the same conversation.
	var reply, again models.Run
	o.do(o.admin, "POST", "/api/runs/1/replies", `{"prompt":"shorter, please"}`, &reply)
	o.do(o.member, "POST", "/api/runs/2/replies", `{"prompt":"and a title"}`, &again)
	if reply.ParentID != run.ID || again.ParentID != run.ID || reply.UserName != "Alex Morgan" {
		t.Fatalf("replies %+v and %+v, want both in run %d's conversation", reply, again, run.ID)
	}

	var runs []models.Run
	o.do(o.member, "GET", "/api/agents/writer/runs", "", &runs)
	if len(runs) != 1 || runs[0].ID != run.ID || len(runs[0].Replies) != 2 {
		t.Fatalf("conversations %+v", runs)
	}
	var post models.Run
	if o.do(o.member, "GET", "/api/feed/2", "", &post); post.ID != run.ID || len(post.Replies) != 2 {
		t.Fatalf("the feed's post of a reply: %+v, want its conversation", post)
	}
	if w := o.do(o.member, "GET", "/api/feed/99", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("missing post: status %d, want 404", w.Code)
	}

	if w := o.do(o.member, "POST", "/api/runs/1/stop", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("stop: status %d: %s", w.Code, w.Body)
	}
	if w := o.do(o.member, "POST", "/api/runs/1/stop", "", nil); w.Code != http.StatusConflict {
		t.Fatalf("stop of a stopped run: status %d, want 409", w.Code)
	}
	var got runJSON
	o.do(o.member, "GET", "/api/runs/1", "", &got)
	if got.Status != models.StatusStopped || got.Events == nil {
		t.Fatalf("stopped run %+v", got)
	}
	if w := o.do(o.member, "GET", "/api/runs/99", "", nil); w.Code != http.StatusNotFound {
		t.Fatalf("missing run: status %d, want 404", w.Code)
	}

	// Stopping the post stops what still goes on in it: the replies.
	if w := o.do(o.member, "POST", "/api/feed/3/stop", "", nil); w.Code != http.StatusNoContent {
		t.Fatalf("stop the post: status %d: %s", w.Code, w.Body)
	}
	if o.do(o.member, "GET", "/api/feed/1", "", &post); post.Replies[0].Status != models.StatusStopped || post.Replies[1].Status != models.StatusStopped {
		t.Fatalf("the post after it was stopped: %+v", post)
	}
	if w := o.do(o.member, "POST", "/api/feed/1/stop", "", nil); w.Code != http.StatusConflict {
		t.Fatalf("stop a post with nothing going on: status %d, want 409", w.Code)
	}
}
