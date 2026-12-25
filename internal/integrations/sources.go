package integrations

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/swarble/swarble/internal/models"
)

// An artifact's page gets data from tools of the company's integrations
// (see models.Source): Swarble runs the tool itself, without a run, each
// time the page's data is refreshed. Only a tool that only reads may do
// that, so that opening a page changes nothing.

// ReadTool runs tool of integration in with its JSON arguments args, outside
// any run, for run's agent, and returns its answer. The tool must be one
// that only reads (its readOnlyHint). Files the tool saves go to run.Dir.
// Its errors are written for the agent that picked the tool.
func ReadTool(ctx context.Context, in models.Integration, run Run, tool string, args json.RawMessage) (any, error) {
	in = View("en", in) // for the agent: in English, as all it is told
	k := KindOf(in.Type)
	if k == nil {
		return nil, fmt.Errorf("this Swarble has no %q integrations", in.Type)
	}
	if !in.Configured {
		why := ""
		if in.Problem != "" {
			why = " (" + strings.TrimSuffix(in.Problem, ".") + ")"
		}
		return nil, fmt.Errorf("the integration %s isn't working%s: an admin fixes it in Settings → Integrations", in.Name, why)
	}
	srv, err := k.tools(in, run)
	if err != nil {
		return nil, fmt.Errorf("the integration %s isn't working: %w", in.Name, err)
	}
	if srv.Close != nil {
		defer srv.Close()
	}
	var reading []string
	found, readOnly := false, false
	for _, t := range srv.Tools {
		ro, _ := t.Annotations["readOnlyHint"].(bool)
		if ro {
			reading = append(reading, t.Name)
		}
		if t.Name == tool {
			found, readOnly = true, ro
		}
	}
	switch {
	case !found:
		return nil, fmt.Errorf("%s has no tool %q: those that can feed a page are %s", in.Name, tool, strings.Join(reading, ", "))
	case !readOnly:
		return nil, fmt.Errorf("%s changes things: only a tool that only reads can feed a page, and %s's are %s", tool, in.Name, strings.Join(reading, ", "))
	case srv.Call == nil:
		return nil, errors.New("the tool can't be run")
	}
	return srv.Call(ctx, tool, args)
}
