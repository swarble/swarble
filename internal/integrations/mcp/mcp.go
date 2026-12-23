// Package mcp serves the Model Context Protocol: the MCP servers of the
// integrations, such as Jira's and GitHub's, each supply their tools and a
// function that runs them, and Swarble serves them to the runs of agents
// over the Streamable HTTP transport (Handler, http.go). Serve serves one
// over the stdio transport (newline-delimited JSON-RPC), for tests.
package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
)

// Server describes one MCP server: who it is, what it tells the client, and
// its tools.
type Server struct {
	Name    string // e.g. "swarble-jira"
	Title   string
	Version string
	// Instructions tell the model what the server is for.
	Instructions string
	Tools        []Tool
	// Call runs the tool name with its JSON arguments. Its result is sent
	// to the client as JSON text; an error is sent as a tool error, which
	// the model sees and can act on.
	Call func(ctx context.Context, name string, args json.RawMessage) (any, error)
	// Close, if set, lets go of what the server holds, such as a
	// connection, once its run has ended.
	Close func()
}

// Tool is a tool as tools/list describes it.
type Tool struct {
	Name        string         `json:"name"`
	Title       string         `json:"title,omitempty"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
}

// DecodeArgs decodes a tool's arguments into v. Missing arguments decode as
// an empty object.
func DecodeArgs(raw json.RawMessage, v any) error {
	return json.Unmarshal(orEmptyObject(raw), v)
}

func orEmptyObject(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 || string(raw) == "null" {
		return json.RawMessage("{}")
	}
	return raw
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return fmt.Sprintf("%s (error %d)", e.Message, e.Code) }

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type toolResult struct {
	Content []textContent `json:"content"`
	IsError bool          `json:"isError"`
}

type textContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// Serve runs srv over newline-delimited JSON-RPC (the stdio transport) until
// in is closed or ctx is done. Requests are answered concurrently, one
// message at a time on out.
func Serve(ctx context.Context, in io.Reader, out io.Writer, srv Server) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var mu sync.Mutex // one message at a time on out
	write := func(res rpcResponse) {
		b, _ := json.Marshal(res)
		mu.Lock()
		defer mu.Unlock()
		out.Write(append(b, '\n'))
	}
	var wg sync.WaitGroup
	defer wg.Wait()

	r := bufio.NewReaderSize(in, 64<<10)
	for {
		line, err := r.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			var req rpcRequest
			if jerr := json.Unmarshal(line, &req); jerr != nil {
				write(rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}})
			} else if len(req.ID) > 0 { // notifications (no ID) need no answer
				wg.Go(func() { write(srv.handle(ctx, req)) })
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if ctx.Err() != nil {
			return nil
		}
	}
}

// protocolVersion is the version answered to a client that names none.
const protocolVersion = "2025-06-18"

func (srv Server) handle(ctx context.Context, req rpcRequest) rpcResponse {
	res := rpcResponse{JSONRPC: "2.0", ID: req.ID}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		DecodeArgs(req.Params, &p)
		version := p.ProtocolVersion
		if version == "" {
			version = protocolVersion
		}
		info := map[string]any{"name": srv.Name, "version": srv.Version}
		if srv.Title != "" {
			info["title"] = srv.Title
		}
		result := map[string]any{
			"protocolVersion": version,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      info,
		}
		if srv.Instructions != "" {
			result["instructions"] = srv.Instructions
		}
		res.Result = result
	case "ping":
		res.Result = map[string]any{}
	case "tools/list":
		tools := srv.Tools
		if tools == nil {
			tools = []Tool{}
		}
		res.Result = map[string]any{"tools": tools}
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := DecodeArgs(req.Params, &p); err != nil {
			res.Error = &rpcError{Code: -32602, Message: "invalid params"}
			break
		}
		var out any
		err := fmt.Errorf("unknown tool %q", p.Name)
		if srv.Call != nil {
			out, err = srv.Call(ctx, p.Name, p.Arguments)
		}
		if err != nil {
			res.Result = toolResult{Content: []textContent{{Type: "text", Text: err.Error()}}, IsError: true}
			break
		}
		b, _ := json.Marshal(out)
		res.Result = toolResult{Content: []textContent{{Type: "text", Text: string(b)}}}
	default:
		res.Error = &rpcError{Code: -32601, Message: "method not found: " + req.Method}
	}
	return res
}
