package auth

import (
	"encoding/json"
	"fmt"
	"html"
	"net"
	"net/http"
	"strings"
	"time"
)

// loopback is the RFC 8252 callback on 127.0.0.1. apps/web fetches
// /callback?token=… (JSON Accept) after GitHub sign-in; a plain browser
// navigation to the same URL gets an HTML page instead.
//
// Started once at app startup and kept for the app's life (docs/auth.md
// gotcha 2): the sign-in URL always advertises the port actually bound.
type loopback struct {
	server *http.Server
	port   int
}

// startLoopback binds the preferred port, or any free port if it is taken.
func startLoopback(preferred int, handle func(token string) error) (*loopback, error) {
	listener, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", preferred))
	if err != nil {
		listener, err = net.Listen("tcp", "127.0.0.1:0")
	}
	if err != nil {
		return nil, fmt.Errorf("loopback listen: %w", err)
	}
	l := &loopback{port: listener.Addr().(*net.TCPAddr).Port}
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		cors(w)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	mux.HandleFunc("/callback", func(w http.ResponseWriter, r *http.Request) {
		cors(w)
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		wantsJSON := r.Header.Get("X-Tangerine-Handoff") == "1" ||
			strings.Contains(r.Header.Get("Accept"), "application/json")
		token := r.URL.Query().Get("token")
		if token == "" {
			reply(w, wantsJSON, http.StatusBadRequest, "missing_token", "Missing token. Paste the code into the app.")
			return
		}
		if err := handle(token); err != nil {
			reply(w, wantsJSON, http.StatusBadRequest, err.Error(), err.Error())
			return
		}
		reply(w, wantsJSON, http.StatusOK, "", "Signed in. You can close this tab and return to Tangerine.")
	})
	l.server = &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = l.server.Serve(listener) }()
	return l, nil
}

// URL is the callback URL sent to apps/web as `loopback`.
func (l *loopback) URL() string {
	return fmt.Sprintf("http://127.0.0.1:%d/callback", l.port)
}

func (l *loopback) Close() {
	_ = l.server.Close()
}

func cors(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Access-Control-Allow-Methods", "GET, OPTIONS")
	h.Set("Access-Control-Allow-Headers", "content-type, accept, x-tangerine-handoff")
	// Chrome Private Network Access: a public/LAN page calling 127.0.0.1.
	h.Set("Access-Control-Allow-Private-Network", "true")
	h.Set("Cache-Control", "no-store")
}

func reply(w http.ResponseWriter, wantsJSON bool, status int, errCode, message string) {
	if wantsJSON {
		body := map[string]any{"ok": status == http.StatusOK}
		if errCode != "" {
			body["error"] = errCode
		}
		writeJSON(w, status, body)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `<!doctype html><meta charset="utf-8"><title>Tangerine</title>`+
		`<body style="font-family:system-ui;display:grid;place-items:center;height:100vh;margin:0">`+
		`<p>%s</p></body>`, html.EscapeString(message))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
