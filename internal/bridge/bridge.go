// Package bridge serves the loopback HTTP API used by Prisma's browser
// extensions. The server listens on 127.0.0.1 only, accepts requests from
// extension origins, and requires a pairing token that the user approves in
// the app for every endpoint that reads or writes notes.
package bridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/SousiOmine/Prisma/internal/core"
)

const (
	// APIVersion is the version of this HTTP API. The extension sends its
	// own version with every clip and is told to update when it is newer.
	APIVersion = 1
	// FirstPort is the first loopback port the app tries. The extension
	// probes the same range, so both sides must agree on it.
	FirstPort = 47823
	// PortCount is how many ports above FirstPort are tried.
	PortCount = 10

	serviceName  = "prisma-webclip"
	maxBodyBytes = 16 << 20
	pairTTL      = 3 * time.Minute
	maxPending   = 5
)

// PairRequest tells the app that a browser extension wants to connect. The
// app shows a dialog and the answer is sent back through Decide.
type PairRequest struct {
	ID     string `json:"id"`
	Client string `json:"client"`
}

type pairAttempt struct {
	id        string
	token     string
	client    string
	createdAt time.Time
	expiresAt time.Time
}

// Server is the loopback API. Create it with New or Start and pass Handler
// to an HTTP server of your own in tests.
type Server struct {
	core    *core.Core
	version string
	onPair  func(PairRequest)
	// onClip runs after a clip was saved, so the app can refresh its windows
	// without waiting for the window to regain focus.
	onClip func(core.WebClipResult)

	mu    sync.Mutex
	pairs map[string]*pairAttempt

	handler http.Handler

	httpSrv *http.Server
	port    int
}

// New returns a server that has not been started yet.
func New(c *core.Core, version string, onPair func(PairRequest)) *Server {
	s := &Server{
		core:    c,
		version: version,
		onPair:  onPair,
		pairs:   make(map[string]*pairAttempt),
	}
	s.handler = s.buildHandler()
	return s
}

// Handler is the HTTP handler, exposed for tests.
func (s *Server) Handler() http.Handler { return s.handler }

// Start tries the loopback ports in order and serves the API on the first
// one that can be opened. onClip, when not nil, runs after a clip was saved;
// it is set before the listener opens so no early clip can miss it.
func Start(c *core.Core, version string, onPair func(PairRequest), onClip func(core.WebClipResult)) (*Server, error) {
	s := New(c, version, onPair)
	s.onClip = onClip
	for port := FirstPort; port < FirstPort+PortCount; port++ {
		ln, err := net.Listen("tcp4", fmt.Sprintf("127.0.0.1:%d", port))
		if err != nil {
			continue
		}
		s.port = port
		s.httpSrv = &http.Server{
			Handler:           s.handler,
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       30 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		go func() {
			if err := s.httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
				log.Printf("prisma: ブラウザ拡張ブリッジが停止しました: %v", err)
			}
		}()
		return s, nil
	}
	return nil, fmt.Errorf("127.0.0.1 の %d〜%d 番ポートを開けませんでした", FirstPort, FirstPort+PortCount-1)
}

// Port returns the loopback port the server listens on, or 0 before Start.
func (s *Server) Port() int { return s.port }

// Close stops the HTTP server.
func (s *Server) Close() error {
	if s.httpSrv == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.httpSrv.Shutdown(ctx)
}

// SetOnClip registers a callback that runs after POST /v1/clips saved a
// page. The response is written before the callback runs, so the extension
// is not kept waiting for the app's windows to update.
func (s *Server) SetOnClip(fn func(core.WebClipResult)) {
	s.mu.Lock()
	s.onClip = fn
	s.mu.Unlock()
}

// Pending lists connection requests that still wait for the user's answer,
// oldest first. The frontend calls it on start so a request that arrived
// before the page was ready is not lost.
func (s *Server) Pending() []PairRequest {
	now := time.Now()
	s.mu.Lock()
	defer s.mu.Unlock()
	waiting := make([]*pairAttempt, 0, len(s.pairs))
	for id, p := range s.pairs {
		if now.After(p.expiresAt) {
			delete(s.pairs, id)
			continue
		}
		waiting = append(waiting, p)
	}
	sort.Slice(waiting, func(i, j int) bool {
		if !waiting[i].createdAt.Equal(waiting[j].createdAt) {
			return waiting[i].createdAt.Before(waiting[j].createdAt)
		}
		return waiting[i].id < waiting[j].id
	})
	out := make([]PairRequest, len(waiting))
	for i, p := range waiting {
		out[i] = PairRequest{ID: p.id, Client: p.client}
	}
	return out
}

// Decide answers a pending connection request. It reports false when the
// request is unknown or has expired.
func (s *Server) Decide(id string, allow bool) bool {
	now := time.Now()
	s.mu.Lock()
	p, ok := s.pairs[id]
	if ok {
		delete(s.pairs, id)
	}
	s.mu.Unlock()
	if !ok || now.After(p.expiresAt) {
		return false
	}
	if !allow {
		return true
	}
	return s.core.AddWebClipToken(p.token, p.client) == nil
}

func (s *Server) buildHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/ping", s.handlePing)
	mux.HandleFunc("POST /v1/pair", s.handlePair)
	mux.HandleFunc("GET /v1/status", s.requireToken(s.handleStatus))
	mux.HandleFunc("POST /v1/clips", s.requireToken(s.handleClip))
	return s.originGate(mux)
}

// originGate rejects requests made by web pages. Extensions identify
// themselves with chrome-extension:// or moz-extension:// origins; tools
// such as curl send no Origin and only get through with a valid token.
func (s *Server) originGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" && !extensionOrigin(origin) {
			writeError(w, http.StatusForbidden, "このページからは接続できません")
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodOptions {
			if origin != "" {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST")
				w.Header().Set("Access-Control-Allow-Private-Network", "true")
				w.Header().Set("Vary", "Origin")
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func extensionOrigin(origin string) bool {
	return strings.HasPrefix(origin, "chrome-extension://") || strings.HasPrefix(origin, "moz-extension://")
}

func clientLabel(origin string) string {
	switch {
	case strings.HasPrefix(origin, "chrome-extension://"):
		return "Chromeの拡張機能"
	case strings.HasPrefix(origin, "moz-extension://"):
		return "Firefoxのアドオン"
	default:
		return "ブラウザ拡張"
	}
}

func (s *Server) requireToken(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
			token = strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		}
		if token == "" || !s.core.HasWebClipToken(token) {
			writeError(w, http.StatusUnauthorized, "接続が許可されていません。ブラウザの拡張アイコンから接続してください")
			return
		}
		next(w, r)
	}
}

func (s *Server) handlePing(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"service": serviceName,
		"api":     APIVersion,
		"version": s.version,
	})
}

type pairBody struct {
	Token  string `json:"token"`
	Client string `json:"client"`
}

func (s *Server) handlePair(w http.ResponseWriter, r *http.Request) {
	var body pairBody
	if !decodeJSON(w, r, &body, 4096) {
		return
	}
	token := strings.TrimSpace(body.Token)
	if !validToken(token) {
		writeError(w, http.StatusBadRequest, "接続トークンが不正です")
		return
	}
	client := clientLabel(r.Header.Get("Origin"))
	if s.core.HasWebClipToken(token) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "connected"})
		return
	}

	now := time.Now()
	s.mu.Lock()
	for id, p := range s.pairs {
		if now.After(p.expiresAt) {
			delete(s.pairs, id)
		}
	}
	for _, p := range s.pairs {
		if p.token == token {
			id := p.id
			s.mu.Unlock()
			writeJSON(w, http.StatusOK, map[string]string{"status": "pending", "id": id})
			return
		}
	}
	if len(s.pairs) >= maxPending {
		s.mu.Unlock()
		writeError(w, http.StatusTooManyRequests, "接続要求が多すぎます。Prismaの画面を確認してください")
		return
	}
	id := randomHex(16)
	s.pairs[id] = &pairAttempt{id: id, token: token, client: client, createdAt: now, expiresAt: now.Add(pairTTL)}
	s.mu.Unlock()

	if s.onPair != nil {
		s.onPair(PairRequest{ID: id, Client: client})
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "pending", "id": id})
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	dest, err := s.core.WebClipDestination()
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"service":     serviceName,
		"api":         APIVersion,
		"version":     s.version,
		"destination": dest,
	})
}

type clipBody struct {
	Version int    `json:"version"`
	URL     string `json:"url"`
	Title   string `json:"title"`
	HTML    string `json:"html"`
}

func (s *Server) handleClip(w http.ResponseWriter, r *http.Request) {
	var body clipBody
	if !decodeJSON(w, r, &body, maxBodyBytes) {
		return
	}
	if body.Version > APIVersion {
		writeError(w, http.StatusUpgradeRequired, "Prismaアプリを更新してください")
		return
	}
	res, err := s.core.ClipWeb(core.WebClipInput{URL: body.URL, Title: body.Title, HTML: body.HTML})
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
	// Flush so the extension gets its answer before the app's windows are
	// told about the new memo.
	_ = http.NewResponseController(w).Flush()
	s.mu.Lock()
	onClip := s.onClip
	s.mu.Unlock()
	if onClip != nil {
		notifyClip(onClip, *res)
	}
}

// notifyClip runs onClip without letting a panic there break the HTTP
// response: the memo is already saved at this point.
func notifyClip(onClip func(core.WebClipResult), res core.WebClipResult) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("prisma: クリップ保存後の通知に失敗しました: %v", r)
		}
	}()
	onClip(res)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			writeError(w, http.StatusRequestEntityTooLarge, "送信されたデータが大きすぎます")
			return false
		}
		writeError(w, http.StatusBadRequest, "リクエストの形式が不正です")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func validToken(token string) bool {
	return core.ValidWebClipToken(token)
}
