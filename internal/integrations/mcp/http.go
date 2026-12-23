package mcp

import (
	"encoding/json"
	"io"
	"net/http"
)

// maxRequest is the largest message Handler reads.
const maxRequest = 4 << 20

// Handler serves srv over MCP's Streamable HTTP transport, as the runners
// connect to a remote MCP server: each POST carries one JSON-RPC message,
// and a request is answered in the response's body, as JSON. There is no
// stream for the server to send on by itself (GET), and no session to end
// (DELETE).
func Handler(srv Server) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPost:
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
			return
		default:
			w.Header().Set("Allow", "POST")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRequest))
		if err != nil {
			http.Error(w, "the message is too large", http.StatusRequestEntityTooLarge)
			return
		}
		var req rpcRequest
		if err := json.Unmarshal(body, &req); err != nil {
			writeJSON(w, rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error"}})
			return
		}
		if len(req.ID) == 0 || req.Method == "" {
			// A notification, or the client's answer: nothing to say.
			w.WriteHeader(http.StatusAccepted)
			return
		}
		writeJSON(w, srv.handle(r.Context(), req))
	})
}

func writeJSON(w http.ResponseWriter, res rpcResponse) {
	b, _ := json.Marshal(res)
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}
