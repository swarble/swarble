package calendar

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

func TestServe(t *testing.T) {
	f := newFakeDAV(t)
	cfg := ServerConfig{Backend: testCalDAV(t, f, f.URL, "Home, Family"), Calendars: "Home, Family"}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	go Serve(context.Background(), inR, outW, cfg)
	t.Cleanup(func() { inW.Close() })
	out := bufio.NewScanner(outR)
	out.Buffer(nil, 1<<20)
	recv := func() map[string]any {
		t.Helper()
		got := make(chan map[string]any, 1)
		go func() {
			var m map[string]any
			if out.Scan() {
				json.Unmarshal(out.Bytes(), &m)
			}
			got <- m
		}()
		select {
		case m := <-got:
			return m
		case <-time.After(5 * time.Second):
			t.Fatal("no response from the MCP server")
			return nil
		}
	}
	io.WriteString(inW, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{}}}`+"\n")
	result, _ := recv()["result"].(map[string]any)
	if info, _ := result["serverInfo"].(map[string]any); info["name"] != "swarble-calendar" || !strings.Contains(result["instructions"].(string), "as "+davUser) ||
		!strings.Contains(result["instructions"].(string), "the calendars Home, Family only") {
		t.Errorf("initialize = %v", result)
	}
	io.WriteString(inW, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`+"\n")
	tools, _ := recv()["result"].(map[string]any)["tools"].([]any)
	var names []string
	for i, tool := range tools {
		tm := tool.(map[string]any)
		names = append(names, tm["name"].(string))
		if readOnly := tm["annotations"].(map[string]any)["readOnlyHint"] == true; readOnly != (i < 3) {
			t.Errorf("%s: annotations = %v", tm["name"], tm["annotations"])
		}
	}
	if strings.Join(names, " ") != "list_calendars search_events get_event create_event update_event" {
		t.Errorf("tools = %v", names)
	}
	io.WriteString(inW, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_calendars","arguments":{}}}`+"\n")
	content := recv()["result"].(map[string]any)["content"].([]any)
	if text := content[0].(map[string]any)["text"].(string); !strings.Contains(text, `"name":"Home"`) || !strings.Contains(text, `"read_only":true`) {
		t.Errorf("list_calendars = %s", text)
	}
}

func TestTools(t *testing.T) {
	f := newFakeDAV(t)
	cfg := ServerConfig{Backend: testCalDAV(t, f, f.URL, "")}
	ctx := context.Background()
	call := func(tool, args string) (map[string]any, error) {
		t.Helper()
		out, err := cfg.call(ctx, tool, json.RawMessage(args))
		if err != nil {
			return nil, err
		}
		b, _ := json.Marshal(out)
		var m map[string]any
		json.Unmarshal(b, &m)
		return m, nil
	}
	mustFail := func(tool, args, want string) {
		t.Helper()
		if _, err := call(tool, args); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s %s = %v, want %q", tool, args, err, want)
		}
	}

	// Finding events: a date as to takes in that whole day.
	res, err := call("search_events", `{"from":"2026-10-19","to":"2026-10-23","max_results":2}`)
	if err != nil {
		t.Fatal(err)
	}
	events := res["events"].([]any)
	if len(events) != 2 || res["more"] != true || events[0].(map[string]any)["title"] != "Standup" {
		t.Errorf("search = %v", res)
	}
	if res, _ := call("search_events", `{"calendar":"home","from":"2026-10-19T00:00","to":"2026-10-26","query":"TRIP"}`); len(res["events"].([]any)) != 1 {
		t.Errorf("search for a trip = %v", res)
	}
	mustFail("search_events", `{"calendar":"Work"}`, `there is no calendar "Work" you may work on; there are Home (`+homePath+`), Family`)
	mustFail("search_events", `{"from":"2026-10-19","to":"2026-10-19T00:00"}`, "to must be after from")
	mustFail("search_events", `{"from":"2026-01-01","to":"2027-06-01"}`, "at most a year")
	mustFail("search_events", `{"from":"next monday"}`, `from: "next monday" is not a time`)

	// Adding events: times without an offset are in the calendar's zone, or time_zone's.
	e, err := call("create_event", `{"title":"Dentist","start":"2026-10-22T10:00"}`)
	if err != nil {
		t.Fatal(err)
	}
	if e["start"] != "2026-10-22T10:00:00+03:00" || e["end"] != "2026-10-22T11:00:00+03:00" || e["calendar"] != homePath {
		t.Errorf("created = %v", e)
	}
	if !strings.Contains(f.events[e["id"].(string)], "DTSTART:20261022T070000Z") {
		t.Errorf("stored = %q", f.events[e["id"].(string)])
	}
	e, _ = call("create_event", `{"title":"Call NY","start":"2026-10-22T10:00","end":"2026-10-22T10:30","time_zone":"America/New_York"}`)
	if e["start"] != "2026-10-22T17:00:00+03:00" || e["end"] != "2026-10-22T17:30:00+03:00" {
		t.Errorf("created in New York's time = %v", e)
	}
	e, _ = call("create_event", `{"title":"Holiday","start":"2026-10-29"}`)
	if e["start"] != "2026-10-29" || e["end"] != "2026-10-30" || e["all_day"] != true {
		t.Errorf("created all day = %v", e)
	}
	mustFail("create_event", `{"start":"2026-10-22T10:00"}`, "title is required")
	mustFail("create_event", `{"title":"x"}`, "start is required")
	mustFail("create_event", `{"title":"x","start":"2026-10-22T10:00","end":"2026-10-22T09:00"}`, "the end must be after the start")
	mustFail("create_event", `{"title":"x","start":"2026-10-22","end":"2026-10-22T09:00"}`, "both be dates")
	mustFail("create_event", `{"title":"x","start":"2026-10-22","end":"2026-10-22"}`, "the day after its last")
	mustFail("create_event", `{"title":"x","start":"2026-10-22T10:00","time_zone":"Mars/Olympus"}`, "is not a time zone")
	mustFail("create_event", `{"calendar":"Family","title":"x","start":"2026-10-22T10:00"}`, "you may only read the calendar Family: "+davUser)
	mustFail("create_event", `{"title":"`+strings.Repeat("x", 1100)+`","start":"2026-10-22T10:00"}`, "keep the title")

	// Changing them: a new start keeps the length.
	e, err = call("update_event", `{"id":"`+homePath+`lunch.ics","start":"2026-10-21T17:00"}`)
	if err != nil {
		t.Fatal(err)
	}
	if e["start"] != "2026-10-21T17:00:00+03:00" || e["end"] != "2026-10-21T18:00:00+03:00" || e["title"] != "Lunch with Ana, Bo" {
		t.Errorf("moved = %v", e)
	}
	e, _ = call("update_event", `{"id":"`+homePath+`trip.ics","start":"2026-10-30"}`)
	if e["start"] != "2026-10-30" || e["end"] != "2026-11-02" {
		t.Errorf("moved trip = %v", e)
	}
	e, _ = call("update_event", `{"id":"`+homePath+`trip.ics","start":"2026-10-30T09:00"}`)
	if e["start"] != "2026-10-30T09:00:00+03:00" || e["end"] != "2026-10-30T10:00:00+03:00" {
		t.Errorf("trip with times = %v", e)
	}
	if e, _ := call("update_event", `{"id":"`+homePath+`lunch.ics","location":""}`); e["location"] != nil {
		t.Errorf("cleared place = %v", e)
	}
	mustFail("update_event", `{"id":"`+homePath+`standup.ics","start":"2026-10-19T10:00"}`, "recurring series")
	mustFail("update_event", `{"id":"`+homePath+`lunch.ics"}`, "give what to change")
	mustFail("update_event", `{"id":"`+homePath+`lunch.ics","title":" "}`, "needs a title")
	mustFail("update_event", `{"title":"x"}`, "id is required")
	mustFail("get_event", `{}`, "id is required")
	if e, err := call("get_event", `{"id":"`+homePath+`standup.ics#20261102T060000Z"}`); err != nil || e["start"] != "2026-11-02T09:00:00+03:00" {
		t.Errorf("occurrence = %v, %v", e, err)
	}
	mustFail("delete_event", `{}`, "unknown tool")
}
