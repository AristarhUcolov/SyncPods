// Package server serves the SyncPods web UI and its JSON/SSE API on the
// loopback interface. Every request must carry the per-session random token,
// the Host header must be the loopback address (DNS rebinding protection) and
// POST requests must come from the same origin (CSRF protection).
package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/AristarhUcolov/SyncPods/internal/core"
	"github.com/AristarhUcolov/SyncPods/internal/i18n"
	"github.com/AristarhUcolov/SyncPods/internal/models"
	"github.com/AristarhUcolov/SyncPods/internal/update"
)

// TokenHeader carries the session token on API requests.
const TokenHeader = "X-SyncPods-Token"

// Server is the local UI server.
type Server struct {
	eng    *core.Engine
	assets fs.FS
	log    *slog.Logger
	token  string
	ln     net.Listener
	srv    *http.Server
	port   int

	mu    sync.Mutex
	codes map[string]time.Time // single-use launch codes
}

// New listens on 127.0.0.1:port (0 picks a free port).
func New(eng *core.Engine, assets fs.FS, port int, log *slog.Logger) (*Server, error) {
	if log == nil {
		log = slog.Default()
	}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(port))
	if err != nil {
		return nil, err
	}
	tok := make([]byte, 24)
	if _, err := rand.Read(tok); err != nil {
		ln.Close()
		return nil, err
	}
	s := &Server{
		eng:    eng,
		assets: assets,
		log:    log,
		token:  hex.EncodeToString(tok),
		ln:     ln,
		port:   ln.Addr().(*net.TCPAddr).Port,
		codes:  map[string]time.Time{},
	}
	s.srv = &http.Server{
		Handler:           s.routes(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	return s, nil
}

// Port returns the listening port.
func (s *Server) Port() int { return s.port }

// Token returns the session token.
func (s *Server) Token() string { return s.token }

// URL returns the authenticated URL of the main window.
func (s *Server) URL() string { return s.PageURL("/") }

// PageURL returns the authenticated URL of a page ("/" or "/popup").
func (s *Server) PageURL(p string) string {
	return fmt.Sprintf("http://127.0.0.1:%d%s?t=%s", s.port, p, s.token)
}

// LaunchURL returns a page URL carrying a single-use code instead of the
// session token. Use it when the URL is handed to another program, whose
// command line other local users may be able to read.
func (s *Server) LaunchURL(p string) string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	code := hex.EncodeToString(b)
	now := time.Now()
	s.mu.Lock()
	for c, exp := range s.codes {
		if now.After(exp) {
			delete(s.codes, c)
		}
	}
	s.codes[code] = now.Add(2 * time.Minute)
	s.mu.Unlock()
	return fmt.Sprintf("http://127.0.0.1:%d%s?c=%s", s.port, p, code)
}

// useCode consumes a launch code.
func (s *Server) useCode(code string) bool {
	if code == "" {
		return false
	}
	s.mu.Lock()
	exp, ok := s.codes[code]
	delete(s.codes, code)
	s.mu.Unlock()
	return ok && time.Now().Before(exp)
}

// Serve serves until Shutdown.
func (s *Server) Serve() error {
	err := s.srv.Serve(s.ln)
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// Shutdown stops the server.
func (s *Server) Shutdown(ctx context.Context) error { return s.srv.Shutdown(ctx) }

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", s.page("index.html"))
	mux.HandleFunc("GET /popup", s.page("popup.html"))
	mux.HandleFunc("GET /assets/", s.static)
	mux.HandleFunc("GET /api/ping", s.auth(s.ping))
	mux.HandleFunc("GET /api/state", s.auth(s.state))
	mux.HandleFunc("GET /api/meta", s.auth(s.meta))
	mux.HandleFunc("GET /api/popup", s.auth(s.popup))
	mux.HandleFunc("GET /api/update", s.auth(s.checkUpdate))
	mux.HandleFunc("GET /api/history", s.auth(s.history))
	mux.HandleFunc("GET /api/events", s.auth(s.events))
	mux.HandleFunc("POST /api/command", s.auth(s.command))
	mux.HandleFunc("POST /api/settings", s.auth(s.settings))
	mux.HandleFunc("POST /api/show", s.auth(s.show))
	return s.guard(mux)
}

// guard rejects requests whose Host is not our loopback address and
// cross-origin POSTs, and sets security headers.
func (s *Server) guard(next http.Handler) http.Handler {
	allowed := map[string]bool{
		"127.0.0.1:" + strconv.Itoa(s.port): true,
		"localhost:" + strconv.Itoa(s.port): true,
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !allowed[r.Host] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if o := r.Header.Get("Origin"); o != "" && o != "null" && !allowed[strings.TrimPrefix(o, "http://")] {
				http.Error(w, "forbidden origin", http.StatusForbidden)
				return
			}
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) validToken(r *http.Request) bool {
	t := r.Header.Get(TokenHeader)
	if t == "" {
		t = r.URL.Query().Get("t")
	}
	return len(t) == len(s.token) && subtleEqual(t, s.token)
}

func subtleEqual(a, b string) bool {
	return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1
}

func (s *Server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.validToken(r) {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"ok": false, "code": "unauthorized"})
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h(w, r)
	}
}

const csp = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data:; connect-src 'self'; media-src 'self' blob: data:; object-src 'none'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'none'"

const forbiddenPage = `<!DOCTYPE html><html><head><meta charset="utf-8"><title>SyncPods</title>
<style>body{font:15px system-ui,sans-serif;display:grid;place-items:center;height:100vh;margin:0;color:#555}</style>
</head><body><p>Open SyncPods from its tray icon or application menu.<br>Откройте SyncPods через значок в трее или меню приложений.</p></body></html>`

// page serves an HTML page with the token and initial theme injected.
func (s *Server) page(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !s.validToken(r) && !s.useCode(r.URL.Query().Get("c")) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusForbidden)
			io.WriteString(w, forbiddenPage)
			return
		}
		b, err := fs.ReadFile(s.assets, name)
		if err != nil {
			http.Error(w, "missing page", http.StatusInternalServerError)
			return
		}
		st := s.eng.Settings()
		b = bytes.ReplaceAll(b, []byte("{{TOKEN}}"), []byte(s.token))
		b = bytes.ReplaceAll(b, []byte("{{THEME}}"), []byte(st.Theme))
		b = bytes.ReplaceAll(b, []byte("{{LANG}}"), []byte(s.eng.Lang()))
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	}
}

var contentTypes = map[string]string{
	".js":    "text/javascript; charset=utf-8",
	".mjs":   "text/javascript; charset=utf-8",
	".css":   "text/css; charset=utf-8",
	".html":  "text/html; charset=utf-8",
	".json":  "application/json; charset=utf-8",
	".svg":   "image/svg+xml",
	".png":   "image/png",
	".ico":   "image/x-icon",
	".webp":  "image/webp",
	".woff2": "font/woff2",
}

func (s *Server) static(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
	if !strings.HasPrefix(name, "assets/") || strings.Contains(name, "..") {
		http.NotFound(w, r)
		return
	}
	b, err := fs.ReadFile(s.assets, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := contentTypes[path.Ext(name)]
	if ct == "" {
		// The Windows registry can map extensions to wrong types (for
		// example .js to text/plain, which breaks ES modules), so the
		// table above is consulted first.
		ct = mime.TypeByExtension(path.Ext(name))
	}
	if ct == "" {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(b)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

func (s *Server) ping(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"app": "SyncPods", "version": s.eng.State().Version})
}

func (s *Server) state(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(s.eng.Snapshot())
}

func (s *Server) meta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"models":    models.All(),
		"languages": i18n.Languages,
		"i18n":      json.RawMessage(i18n.JSON()),
		"links": map[string]string{
			"repo":           core.RepoURL,
			"kofi":           core.KofiURL,
			"buymeacoffee":   core.BuyMeCoffeeURL,
			"donationalerts": core.DonationAlerts,
		},
	})
}

func (s *Server) popup(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.eng.Popup())
}

// history returns the battery history of the active device.
func (s *Server) history(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.eng.History())
}

// updateClient fetches release information from GitHub.
var updateClient = &http.Client{Timeout: 20 * time.Second}

// checkUpdate asks GitHub for the newest release. The UI calls it only when
// the user presses "Check" in Settings; SyncPods never checks by itself.
func (s *Server) checkUpdate(w http.ResponseWriter, r *http.Request) {
	current := s.eng.State().Version
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	// The User-Agent names the app, as GitHub's API asks, and nothing else.
	rel, err := update.Latest(ctx, updateClient, update.LatestURL, strings.TrimSuffix("SyncPods/"+current, "/"))
	if err != nil {
		s.log.Info("update check failed", "err", err)
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "code": "offline", "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"current": current,
		"latest":  rel.Version,
		"url":     rel.URL,
		"newer":   update.Newer(rel.Version, current),
	})
}

func (s *Server) show(w http.ResponseWriter, r *http.Request) {
	err := s.eng.Command(r.Context(), "showMain", nil)
	writeResult(w, err)
}

func writeResult(w http.ResponseWriter, err error) {
	if err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "code": core.ErrorCode(err), "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) command(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Cmd  string          `json:"cmd"`
		Args json.RawMessage `json:"args"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "code": "invalid", "error": err.Error()})
		return
	}
	err := s.eng.Command(r.Context(), req.Cmd, req.Args)
	if err != nil {
		s.log.Info("command failed", "cmd", req.Cmd, "err", err)
	}
	writeResult(w, err)
}

func (s *Server) settings(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	if err != nil {
		writeResult(w, err)
		return
	}
	st, err := s.eng.PatchSettings(b)
	if err != nil {
		writeResult(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": st})
}

// events streams state snapshots and UI messages as Server-Sent Events.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	fl.Flush()

	// A status bar (syncpods -status -follow) listens passively: it isn't an
	// open window, so it mustn't keep audio polling or head tracking running.
	sub := s.eng.Subscribe()
	if r.URL.Query().Get("passive") == "1" {
		sub = s.eng.SubscribePassive()
	}
	defer s.eng.Unsubscribe(sub)
	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	var last time.Time
	for {
		select {
		case <-r.Context().Done():
			return
		case <-sub.State:
			// Coalesce bursts of changes.
			if d := 60*time.Millisecond - time.Since(last); d > 0 {
				time.Sleep(d)
			}
			last = time.Now()
			if _, err := fmt.Fprintf(w, "event: state\ndata: %s\n\n", s.eng.Snapshot()); err != nil {
				return
			}
			fl.Flush()
		case m := <-sub.Messages:
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.Event, m.Data); err != nil {
				return
			}
			fl.Flush()
		case <-heartbeat.C:
			if _, err := io.WriteString(w, ": ping\n\n"); err != nil {
				return
			}
			fl.Flush()
		}
	}
}
