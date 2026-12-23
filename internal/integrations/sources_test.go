package integrations

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/swarble/swarble/internal/integrations/mcp"
	"github.com/swarble/swarble/internal/models"
)

// readerKind is a kind for the tests, with a tool that only reads and one
// that changes things.
var readerKind = Kind{
	Type:   "reader",
	Name:   "Reader",
	Fields: []Field{{Key: "token", Label: "Token", Secret: true, Required: true}},
	tools: func(in models.Integration, run Run) (mcp.Server, error) {
		return mcp.Server{
			Name: "reader",
			Tools: []mcp.Tool{
				{Name: "count", Annotations: map[string]any{"readOnlyHint": true}},
				{Name: "post", Annotations: map[string]any{"readOnlyHint": false}},
				{Name: "unsure"},
			},
			Call: func(ctx context.Context, name string, args json.RawMessage) (any, error) {
				var a struct{ N int }
				mcp.DecodeArgs(args, &a)
				return map[string]any{"tool": name, "n": a.N, "for": run.Agent.Name}, nil
			},
		}, nil
	},
}

func TestReadTool(t *testing.T) {
	Kinds = append(Kinds, &readerKind)
	defer func() { Kinds = Kinds[:len(Kinds)-1] }()
	ctx := context.Background()
	run := Run{Agent: models.Agent{Name: "Analyst"}, Dir: t.TempDir()}
	in := models.Integration{ID: "reader", Type: "reader", Name: "Stats", Secrets: map[string]string{"token": "t"}}

	got, err := ReadTool(ctx, in, run, "count", json.RawMessage(`{"n":3}`))
	if m, _ := got.(map[string]any); err != nil || m["n"] != 3 || m["for"] != "Analyst" {
		t.Fatalf("count: %v, %v", got, err)
	}
	for tool, want := range map[string]string{
		"post":   "only a tool that only reads",
		"unsure": "only a tool that only reads",
		"delete": "has no tool",
	} {
		if _, err := ReadTool(ctx, in, run, tool, nil); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "count") {
			t.Errorf("%s: %v, want %q, naming count", tool, err, want)
		}
	}
	in.Secrets = nil
	if _, err := ReadTool(ctx, in, run, "count", nil); err == nil || !strings.Contains(err.Error(), "isn't working") {
		t.Errorf("not set up: %v", err)
	}
	if _, err := ReadTool(ctx, models.Integration{Type: "fax", Name: "Fax"}, run, "count", nil); err == nil {
		t.Error("a kind Swarble doesn't have")
	}
}
