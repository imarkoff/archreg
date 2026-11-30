package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type stubAsker struct {
	ans    string
	chunks []string
	err    error
	got    askRequest
}

func (s *stubAsker) Ask(_ context.Context, req askRequest) (string, error) {
	s.got = req
	return s.ans, s.err
}

func (s *stubAsker) AskStream(_ context.Context, req askRequest, onDelta func(string) error) error {
	s.got = req
	for _, c := range s.chunks {
		if err := onDelta(c); err != nil {
			return err
		}
	}
	return s.err
}

func TestAIStatus(t *testing.T) {
	hDisabled := &aiHandler{}
	req := httptest.NewRequest(http.MethodGet, "/api/ai/status", nil)
	rec := httptest.NewRecorder()
	hDisabled.handleStatus(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":false`) {
		t.Fatalf("disabled status: %d %s", rec.Code, rec.Body.String())
	}

	hEnabled := &aiHandler{asker: &stubAsker{ans: "ok"}}
	rec = httptest.NewRecorder()
	hEnabled.handleStatus(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"enabled":true`) {
		t.Fatalf("enabled status: %d %s", rec.Code, rec.Body.String())
	}
}

func TestAIAskSecurityAndValidation(t *testing.T) {
	stub := &stubAsker{ans: "The escape window needs width + height >= 1.50 m."}
	h := &aiHandler{
		asker:   stub,
		secret:  "super-secret-gemini-key",
		limiter: newRateLimiter(60, 2),
	}

	// Cross-site blocked.
	req := httptest.NewRequest(http.MethodPost, "/api/ask", strings.NewReader(`{"question":"hi"}`))
	req.Host = "localhost:8080"
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	h.handleAsk(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-origin status: got %d, want 403", rec.Code)
	}

	// Sec-Fetch-Site cross-site blocked.
	req = httptest.NewRequest(http.MethodPost, "/api/ask", strings.NewReader(`{"question":"hi"}`))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	rec = httptest.NewRecorder()
	h.handleAsk(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("cross-site status: got %d, want 403", rec.Code)
	}

	// Oversized request rejected.
	big := `{"question":"` + strings.Repeat("a", maxAskBodyBytes+10) + `"}`
	req = httptest.NewRequest(http.MethodPost, "/api/ask", strings.NewReader(big))
	req.RemoteAddr = "127.0.0.1:1234"
	rec = httptest.NewRecorder()
	h.handleAsk(rec, req)
	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized status: got %d, want 413", rec.Code)
	}

	// Valid request succeeds.
	body, _ := json.Marshal(askRequest{Question: "Why does the window fail?", Lang: "en"})
	req = httptest.NewRequest(http.MethodPost, "/api/ask", bytes.NewReader(body))
	req.Host = "localhost:8080"
	req.Header.Set("Origin", "http://localhost:8080")
	req.RemoteAddr = "127.0.0.2:1234"
	rec = httptest.NewRecorder()
	h.handleAsk(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid status: got %d (%s)", rec.Code, rec.Body.String())
	}
	var resp askResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Answer != stub.ans {
		t.Fatalf("unexpected response: %s (%v)", rec.Body.String(), err)
	}

	// Upstream error is sanitized (secret never returned).
	stub.err = errors.New("upstream error with key=super-secret-gemini-key")
	req = httptest.NewRequest(http.MethodPost, "/api/ask", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.2:1234"
	rec = httptest.NewRecorder()
	h.handleAsk(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("upstream error status: got %d, want 502", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "super-secret-gemini-key") {
		t.Fatal("secret leaked in HTTP response")
	}

	// 3rd request in burst (burst=2) triggers rate limit.
	req = httptest.NewRequest(http.MethodPost, "/api/ask", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.2:1234"
	rec = httptest.NewRecorder()
	h.handleAsk(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("rate limit status: got %d, want 429", rec.Code)
	}
}

func TestSecretFromFileAndRedaction(t *testing.T) {
	dir := t.TempDir()
	secretPath := filepath.Join(dir, "gemini_key")
	if err := os.WriteFile(secretPath, []byte("  test-secret-value\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GEMINI_API_KEY", "")
	t.Setenv("GEMINI_API_KEY_FILE", secretPath)

	h, err := newAIHandlerFromEnv(context.Background())
	if err != nil {
		t.Fatalf("newAIHandlerFromEnv: %v", err)
	}
	if h.asker == nil || h.secret != "test-secret-value" {
		t.Fatalf("expected secret loaded from file, got asker=%v secret=%q", h.asker != nil, h.secret)
	}
	if got := redactSecret("failed with test-secret-value!", h.secret); strings.Contains(got, "test-secret-value") {
		t.Fatalf("redaction failed: %q", got)
	}
}

func TestBuildSteps(t *testing.T) {
	steps := buildSteps(askRequest{
		Question: "Vad betyder e1?",
		Lang:     "sv",
		History: []askTurn{
			{From: "user", Text: "Hej"},
			{From: "app", Text: "Hej! Vad vill du veta?"},
		},
		Context: json.RawMessage(`{"plan":{"id":"EXEMPEL-2023/01"}}`),
	})
	if len(steps) != 3 {
		t.Fatalf("expected 3 steps, got %d", len(steps))
	}
	if !strings.Contains(buildSystemInstruction("sv"), "Swedish") {
		t.Fatal("expected Swedish language instruction")
	}
}

func TestAIAskStream(t *testing.T) {
	stub := &stubAsker{chunks: []string{"Hello ", "**world**"}}
	h := &aiHandler{
		asker:   stub,
		secret:  "super-secret-key",
		limiter: newRateLimiter(60, 5),
	}

	req := httptest.NewRequest(http.MethodPost, "/api/ask/stream", strings.NewReader(`{"question":"Hi","lang":"en"}`))
	req.RemoteAddr = "127.0.0.9:1234"
	rec := httptest.NewRecorder()
	h.handleAskStream(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("stream status: got %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("unexpected content-type: %q", ct)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "event: delta\ndata: {\"text\":\"Hello \"}") ||
		!strings.Contains(body, "event: delta\ndata: {\"text\":\"**world**\"}") ||
		!strings.Contains(body, "event: done\n") {
		t.Fatalf("unexpected SSE stream body:\n%s", body)
	}

	// Secret in stream error must be redacted and sanitized.
	stub.chunks = nil
	stub.err = errors.New("bad key super-secret-key")
	req = httptest.NewRequest(http.MethodPost, "/api/ask/stream", strings.NewReader(`{"question":"Hi","lang":"en"}`))
	req.RemoteAddr = "127.0.0.9:1234"
	rec = httptest.NewRecorder()
	h.handleAskStream(rec, req)
	if !strings.Contains(rec.Body.String(), "event: error\n") || strings.Contains(rec.Body.String(), "super-secret-key") {
		t.Fatalf("unexpected error SSE body:\n%s", rec.Body.String())
	}
}
