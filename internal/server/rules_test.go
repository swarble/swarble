package server

import (
	"net/http"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/models"
)

func TestRules(t *testing.T) {
	o := newOffice(t, testUI)
	var r models.Rules
	if o.do(o.member, "GET", "/api/rules", "", &r); r.Content != "" || r.UpdatedAt != 0 {
		t.Fatalf("rules before anyone wrote any: %+v", r)
	}
	if w := o.do(o.member, "PUT", "/api/rules", `{"content":"- Be nice."}`, nil); w.Code != http.StatusForbidden {
		t.Fatalf("a member changes the rules: status %d", w.Code)
	}
	if w := o.do(o.admin, "PUT", "/api/rules", `{"content":"  - Never promise a date.  "}`, &r); w.Code != http.StatusOK {
		t.Fatalf("rules: status %d: %s", w.Code, w.Body)
	}
	if r.Content != "- Never promise a date.\n" || r.UpdatedBy != "Alex Morgan" || r.UpdatedAt == 0 {
		t.Fatalf("rules as saved: %+v", r)
	}
	if o.do(o.member, "GET", "/api/rules", "", &r); r.Content != "- Never promise a date.\n" {
		t.Fatalf("rules a member sees: %+v", r)
	}
	long := `{"content":"` + strings.Repeat("x", models.MaxRules+1) + `"}`
	if w := o.do(o.admin, "PUT", "/api/rules", long, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("rules too long: status %d, want 400", w.Code)
	}
}
