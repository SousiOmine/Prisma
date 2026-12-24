package bridge

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/SousiOmine/Prisma/internal/core"
)

func newBridgeTestCore(t *testing.T) *core.Core {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("PRISMA_CONFIG_DIR", filepath.Join(dir, "config"))
	t.Setenv("PRISMA_DATA_DIR", filepath.Join(dir, "data"))
	t.Setenv("PRISMA_LIBRARY_DIR", filepath.Join(dir, "Documents", "Prisma"))
	c, err := core.New()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(c.Close)
	lib, err := c.CreateLibrary("メモ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.RefreshLibrary(lib.ID); err != nil {
		t.Fatal(err)
	}
	return c
}

func doJSON(t *testing.T, h http.Handler, method, path, origin, token string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		reader = bytes.NewReader(raw)
	} else {
		reader = bytes.NewReader(nil)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decodeBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("response is not JSON: %v %q", err, rec.Body.String())
	}
	return m
}

func TestPingStatusAndClip(t *testing.T) {
	c := newBridgeTestCore(t)
	h := New(c, "0.1.3", nil).Handler()
	token := strings.Repeat("a1", 32)
	extOrigin := "chrome-extension://abcdefghijklmnop"

	rec := doJSON(t, h, "GET", "/v1/ping", "", "", nil)
	if rec.Code != 200 {
		t.Fatalf("ping = %d %s", rec.Code, rec.Body.String())
	}
	if m := decodeBody(t, rec); m["service"] != "prisma-webclip" || m["api"] != float64(1) || m["version"] != "0.1.3" {
		t.Fatalf("ping body = %v", m)
	}

	if rec := doJSON(t, h, "GET", "/v1/status", extOrigin, "", nil); rec.Code != 401 {
		t.Fatalf("status without token = %d", rec.Code)
	}
	if rec := doJSON(t, h, "GET", "/v1/status", extOrigin, strings.Repeat("ff", 32), nil); rec.Code != 401 {
		t.Fatalf("status with unknown token = %d", rec.Code)
	}
	if err := c.AddWebClipToken(token, "Chromeの拡張機能"); err != nil {
		t.Fatal(err)
	}
	rec = doJSON(t, h, "GET", "/v1/status", extOrigin, token, nil)
	if rec.Code != 200 {
		t.Fatalf("status = %d %s", rec.Code, rec.Body.String())
	}
	var status struct {
		Destination core.WebClipDestination `json:"destination"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if !status.Destination.IsDefault || status.Destination.NotebookName != core.DefaultWebClipNotebook || status.Destination.NotebookID != "" {
		t.Fatalf("destination = %+v", status.Destination)
	}

	clip := map[string]any{
		"version": 1,
		"url":     "https://example.com/article",
		"title":   "記事のタイトル",
		"html":    "<!doctype html><html><head><title>t</title></head><body><article><h1>見出し</h1><p>本文です</p></article></body></html>",
	}
	rec = doJSON(t, h, "POST", "/v1/clips", extOrigin, token, clip)
	if rec.Code != 200 {
		t.Fatalf("clip = %d %s", rec.Code, rec.Body.String())
	}
	var result core.WebClipResult
	if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.ID == "" || result.Title != "記事のタイトル" || result.NotebookName != core.DefaultWebClipNotebook {
		t.Fatalf("result = %+v", result)
	}
	d, err := c.GetMemo(result.LibraryID, result.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"https://example.com/article", "本文です", "<h2>見出し</h2>"} {
		if !strings.Contains(d.BodyHTML, want) {
			t.Errorf("body missing %q: %s", want, d.BodyHTML)
		}
	}

	// After the first clip the status names the created notebook.
	rec = doJSON(t, h, "GET", "/v1/status", extOrigin, token, nil)
	status.Destination = core.WebClipDestination{}
	if err := json.Unmarshal(rec.Body.Bytes(), &status); err != nil {
		t.Fatal(err)
	}
	if status.Destination.NotebookID != result.NotebookID {
		t.Fatalf("status after clip = %+v", status.Destination)
	}

	// A newer extension API is told to update the app.
	clip["version"] = 2
	if rec := doJSON(t, h, "POST", "/v1/clips", extOrigin, token, clip); rec.Code != 426 || !strings.Contains(rec.Body.String(), "更新") {
		t.Fatalf("newer version = %d %s", rec.Code, rec.Body.String())
	}
	clip["version"] = 1
	clip["url"] = "file:///etc/passwd"
	if rec := doJSON(t, h, "POST", "/v1/clips", extOrigin, token, clip); rec.Code != 400 {
		t.Fatalf("bad url = %d %s", rec.Code, rec.Body.String())
	}

	req := httptest.NewRequest("POST", "/v1/clips", strings.NewReader("{not json"))
	req.Header.Set("Origin", extOrigin)
	req.Header.Set("Authorization", "Bearer "+token)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 400 {
		t.Fatalf("bad json = %d", rr.Code)
	}
}

func TestClipCallsOnClip(t *testing.T) {
	c := newBridgeTestCore(t)
	s := New(c, "0.1.3", nil)
	got := make(chan core.WebClipResult, 1)
	s.SetOnClip(func(res core.WebClipResult) { got <- res })
	h := s.Handler()
	token := strings.Repeat("b2", 32)
	if err := c.AddWebClipToken(token, "Firefoxのアドオン"); err != nil {
		t.Fatal(err)
	}
	clip := map[string]any{
		"version": 1,
		"url":     "https://example.com/a",
		"title":   "通知のテスト",
		"html":    "<html><body><p>本文</p></body></html>",
	}
	rec := doJSON(t, h, "POST", "/v1/clips", "moz-extension://abcdef", token, clip)
	if rec.Code != 200 {
		t.Fatalf("clip = %d %s", rec.Code, rec.Body.String())
	}
	select {
	case res := <-got:
		if res.ID == "" || res.LibraryID == "" || res.NotebookID == "" || res.Title != "通知のテスト" {
			t.Fatalf("onClip result = %+v", res)
		}
	case <-time.After(time.Second):
		t.Fatal("onClip was not called after a saved clip")
	}

	// Rejected requests must not announce a new memo.
	clip["url"] = "file:///etc/passwd"
	if rec := doJSON(t, h, "POST", "/v1/clips", "moz-extension://abcdef", token, clip); rec.Code != 400 {
		t.Fatalf("bad url = %d %s", rec.Code, rec.Body.String())
	}
	select {
	case res := <-got:
		t.Fatalf("onClip called for a rejected clip: %+v", res)
	case <-time.After(50 * time.Millisecond):
	}
}

func TestOriginGate(t *testing.T) {
	c := newBridgeTestCore(t)
	h := New(c, "0.1.3", nil).Handler()
	token := strings.Repeat("b2", 32)

	rec := doJSON(t, h, "POST", "/v1/pair", "https://evil.example", "", map[string]string{"token": token})
	if rec.Code != 403 {
		t.Fatalf("web origin pair = %d", rec.Code)
	}
	if rec := doJSON(t, h, "GET", "/v1/ping", "null", "", nil); rec.Code != 403 {
		t.Fatalf("null origin ping = %d", rec.Code)
	}

	req := httptest.NewRequest("OPTIONS", "/v1/status", nil)
	req.Header.Set("Origin", "moz-extension://1234-5678")
	req.Header.Set("Access-Control-Request-Method", "GET")
	req.Header.Set("Access-Control-Request-Headers", "authorization")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != 204 || rr.Header().Get("Access-Control-Allow-Origin") != "moz-extension://1234-5678" {
		t.Fatalf("preflight = %d %v", rr.Code, rr.Header())
	}
	if !strings.Contains(rr.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Errorf("preflight headers = %v", rr.Header())
	}
}

func TestPairFlow(t *testing.T) {
	c := newBridgeTestCore(t)
	requests := make(chan PairRequest, 4)
	srv := httptest.NewServer(New(c, "0.1.3", func(req PairRequest) { requests <- req }).Handler())
	defer srv.Close()

	do := func(method, path, origin, token string, body any) *http.Response {
		t.Helper()
		var rd *bytes.Reader
		if body != nil {
			raw, _ := json.Marshal(body)
			rd = bytes.NewReader(raw)
		} else {
			rd = bytes.NewReader(nil)
		}
		req, err := http.NewRequest(method, srv.URL+path, rd)
		if err != nil {
			t.Fatal(err)
		}
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	chromeToken := strings.Repeat("c3", 32)
	resp := do("POST", "/v1/pair", "chrome-extension://abc", "", map[string]string{"token": chromeToken})
	if resp.StatusCode != 200 {
		t.Fatalf("pair = %d", resp.StatusCode)
	}
	var pair struct {
		Status string `json:"status"`
		ID     string `json:"id"`
	}
	json.NewDecoder(resp.Body).Decode(&pair)
	resp.Body.Close()
	if pair.Status != "pending" || pair.ID == "" {
		t.Fatalf("pair response = %+v", pair)
	}
	select {
	case got := <-requests:
		if got.ID != pair.ID || got.Client != "Chromeの拡張機能" {
			t.Fatalf("callback = %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("onPair was not called")
	}

	// Asking again with the same token reuses the pending request.
	resp = do("POST", "/v1/pair", "chrome-extension://abc", "", map[string]string{"token": chromeToken})
	json.NewDecoder(resp.Body).Decode(&pair)
	resp.Body.Close()
	select {
	case extra := <-requests:
		t.Fatalf("second callback for the same token: %+v", extra)
	default:
	}
	// Not paired until the user allows it.
	if resp := do("GET", "/v1/status", "chrome-extension://abc", chromeToken, nil); resp.StatusCode != 401 {
		t.Fatalf("status before approval = %d", resp.StatusCode)
	}

	// Expired requests cannot be approved.
	server := New(c, "0.1.3", nil)
	if server.Decide("missing", true) {
		t.Error("Decide accepted an unknown request")
	}
	server.mu.Lock()
	server.pairs["old"] = &pairAttempt{id: "old", token: strings.Repeat("d4", 32), client: "x", expiresAt: time.Now().Add(-time.Second)}
	server.mu.Unlock()
	if server.Decide("old", true) {
		t.Error("Decide accepted an expired request")
	}
}

func TestPairDenyAndApprove(t *testing.T) {
	c := newBridgeTestCore(t)
	requests := make(chan PairRequest, 4)
	s := New(c, "0.1.3", func(req PairRequest) { requests <- req })
	h := s.Handler()

	firefox := "moz-extension://uuid-1"
	denyToken := strings.Repeat("e5", 32)
	rec := doJSON(t, h, "POST", "/v1/pair", firefox, "", map[string]string{"token": denyToken})
	if rec.Code != 200 {
		t.Fatalf("pair = %d", rec.Code)
	}
	req := <-requests
	if req.Client != "Firefoxのアドオン" {
		t.Fatalf("client = %q", req.Client)
	}
	if !s.Decide(req.ID, false) {
		t.Fatal("deny failed")
	}
	if c.HasWebClipToken(denyToken) {
		t.Fatal("denied token was stored")
	}
	if s.Decide(req.ID, true) {
		t.Fatal("request survived the decision")
	}

	allowToken := strings.Repeat("f6", 32)
	rec = doJSON(t, h, "POST", "/v1/pair", firefox, "", map[string]string{"token": allowToken})
	if rec.Code != 200 {
		t.Fatalf("pair = %d", rec.Code)
	}
	req = <-requests
	if !s.Decide(req.ID, true) {
		t.Fatal("approve failed")
	}
	if !c.HasWebClipToken(allowToken) {
		t.Fatal("approved token was not stored")
	}
	rec = doJSON(t, h, "POST", "/v1/pair", firefox, "", map[string]string{"token": allowToken})
	if m := decodeBody(t, rec); m["status"] != "connected" {
		t.Fatalf("already paired response = %v", m)
	}
	select {
	case extra := <-requests:
		t.Fatalf("callback after pairing: %+v", extra)
	default:
	}

	// Tokens and the chosen destination survive a restart of the app.
	libs := c.State().Libraries
	nb, err := c.CreateNotebook(libs[0].ID, "", "クリップ先")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.SetWebClipDestination(libs[0].ID, nb.ID); err != nil {
		t.Fatal(err)
	}
	c.Close()
	again, err := core.New()
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	if !again.HasWebClipToken(allowToken) {
		t.Fatal("token did not survive a restart")
	}
	dest, err := again.WebClipDestination()
	if err != nil || dest.NotebookID != nb.ID {
		t.Fatalf("destination after restart = %+v, %v", dest, err)
	}
}

func TestPendingListsOldestRequestFirst(t *testing.T) {
	c := newBridgeTestCore(t)
	s := New(c, "0.1.3", nil)
	now := time.Now()
	s.mu.Lock()
	s.pairs["id-b"] = &pairAttempt{id: "id-b", token: "t1", client: "B", createdAt: now.Add(-time.Minute), expiresAt: now.Add(time.Minute)}
	s.pairs["id-a"] = &pairAttempt{id: "id-a", token: "t2", client: "A", createdAt: now.Add(-2 * time.Minute), expiresAt: now.Add(time.Minute)}
	s.pairs["id-c"] = &pairAttempt{id: "id-c", token: "t3", client: "C", createdAt: now, expiresAt: now.Add(time.Minute)}
	s.mu.Unlock()
	got := s.Pending()
	if len(got) != 3 || got[0].ID != "id-a" || got[1].ID != "id-b" || got[2].ID != "id-c" {
		t.Fatalf("Pending order = %+v", got)
	}
}
