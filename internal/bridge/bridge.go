// Package bridge serves the loopback HTTP API used by Prisma's browser
// extensions. The server listens on 127.0.0.1 only, accepts requests from
// extension origins, and requires a pairing token that the user approves in
// the app for every endpoint that reads or writes notes.
package bridge

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"sort"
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
