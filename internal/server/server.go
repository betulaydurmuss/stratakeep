// Package server hosts the panel: a JSON API around a store, a stream of what
// happens in it, and the embedded page.
package server

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/betulaydurmuss/stratakeep"
	"github.com/betulaydurmuss/stratakeep/internal/vfs"
)

// Options configure New.
type Options struct {
	Log *slog.Logger
	// DB is the store to show, which is in the directory Dir of FS.
	DB  *stratakeep.DB
	FS  vfs.FS
	Dir string
	// Title names the store.
	Title string
	// Write permits changes to the store.
	Write   bool
	Version string
	// Token, when set, must accompany every API request as a bearer token
	// or a token query parameter.
	Token string
}

// Server is an http.Handler.
type Server struct {
	opt  Options
	mux  *http.ServeMux
	site *http.CrossOriginProtection
	// busy is held while a load or a crash test runs.
	busy sync.Mutex
	stop chan struct{}
	once sync.Once
}

// Stop ends the streams, so that the HTTP server can shut down.
func (s *Server) Stop() { s.once.Do(func() { close(s.stop) }) }

// New wires the routes.
func New(opt Options) *Server {
	if opt.Log == nil {
		opt.Log = slog.New(slog.DiscardHandler)
	}
	s := &Server{opt: opt, mux: http.NewServeMux(), site: http.NewCrossOriginProtection(), stop: make(chan struct{})}
	s.mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	s.mux.Handle("GET /api/meta", s.guard(s.meta))
	s.mux.Handle("GET /api/live", s.guard(s.live))
	s.mux.Handle("GET /api/events", s.guard(s.events))
	s.mux.Handle("GET /api/explain", s.guard(s.explain))
	s.mux.Handle("GET /api/keys", s.guard(s.keys))
	s.mux.Handle("POST /api/write", s.guard(s.write))
	s.mux.Handle("POST /api/compact", s.guard(s.compact))
	s.mux.Handle("GET /api/table", s.guard(s.table))
	s.mux.Handle("GET /api/log", s.guard(s.log))
	s.mux.Handle("POST /api/load", s.guard(s.load))
	s.mux.Handle("POST /api/crash", s.guard(s.crash))
	s.mux.Handle("GET /", uiHandler())
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
	start := time.Now()
	s.mux.ServeHTTP(w, r)
	s.opt.Log.Debug("http", "method", r.Method, "path", r.URL.Path, "took", time.Since(start))
}

func (s *Server) guard(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.opt.Token != "" {
			got := r.URL.Query().Get("token")
			if v, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok {
				got = v
			}
			if subtle.ConstantTimeCompare([]byte(got), []byte(s.opt.Token)) != 1 {
				w.Header().Set("WWW-Authenticate", `Bearer realm="stratakeep"`)
				writeError(w, http.StatusUnauthorized, "missing or wrong token")
				return
			}
		} else if !local(r.Host) {
			// Without a token only pages of this machine may ask: a name
			// that somebody else pointed at 127.0.0.1 is not one of them.
			writeError(w, http.StatusForbidden, "open the panel by its loopback address")
			return
		}
		if err := s.site.Check(r); err != nil {
			writeError(w, http.StatusForbidden, "requests of other sites are refused")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		h(w, r)
	})
}

func local(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return ip != nil && ip.IsLoopback()
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}
