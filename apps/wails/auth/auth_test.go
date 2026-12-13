package auth

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
)

type memoryStore struct {
	mu      sync.Mutex
	session *storedSession
}

func (m *memoryStore) Load() (*storedSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.session, nil
}
func (m *memoryStore) Save(s storedSession) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.session = &s
	return nil
}
func (m *memoryStore) Delete() error    { m.mu.Lock(); defer m.mu.Unlock(); m.session = nil; return nil }
func (m *memoryStore) Persistent() bool { return false }

func TestPKCEChallengeIsS256OfVerifier(t *testing.T) {
	p, err := newPKCE()
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(p.Verifier))
	if got := base64.RawURLEncoding.EncodeToString(sum[:]); got != p.Challenge {
		t.Fatalf("challenge %q, want %q", p.Challenge, got)
	}
	if len(p.State) != 16 {
		t.Fatalf("state length %d", len(p.State))
	}
}

func TestDecodeRedirectToken(t *testing.T) {
	raw, _ := json.Marshal(redirectToken{Identifier: "abc", State: "xyz"})
	for _, token := range []string{
		base64.RawURLEncoding.EncodeToString(raw),
		url.QueryEscape(base64.URLEncoding.EncodeToString(raw)),
	} {
		got, err := decodeRedirectToken(token)
		if err != nil || got.Identifier != "abc" || got.State != "xyz" {
			t.Fatalf("decode(%q) = %+v, %v", token, got, err)
		}
	}
	if _, err := decodeRedirectToken("not-a-token"); err == nil {
		t.Fatal("want error for garbage")
	}
}

// TestLoopbackSignIn runs the browser half against a fake apps/api: the web
// page fetches the loopback with the token, Go exchanges it with the right
// verifier, Origin and body, and the session becomes authenticated.
func TestLoopbackSignIn(t *testing.T) {
	var verifier, origin string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin = r.Header.Get("Origin")
		switch r.URL.Path {
		case "/api/auth/electron/token":
			var body map[string]string
			data, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(data, &body)
			verifier = body["code_verifier"]
			if body["token"] != "ident-1" {
				http.Error(w, "bad identifier", http.StatusBadRequest)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"token": "session-token",
				"user":  map[string]any{"id": "u1", "name": "Ada", "email": "ada@example.com"},
			})
		case "/api/auth/get-session":
			if r.Header.Get("Authorization") != "Bearer session-token" {
				_, _ = w.Write([]byte("null"))
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"user":    map[string]any{"id": "u1", "name": "Ada Lovelace", "email": "ada@example.com"},
				"session": map[string]any{"token": "session-token"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer api.Close()

	cfg := Config{APIBaseURL: api.URL, SignInURL: "http://web.test/auth", LoopbackPort: 0}
	s := NewService(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.store = &memoryStore{}
	lb, err := startLoopback(0, s.completeWithToken)
	if err != nil {
		t.Fatal(err)
	}
	defer lb.Close()
	s.loopback = lb

	var opened string
	s.openURL = func(u string) error { opened = u; return nil }
	if err := s.StartSignIn(); err != nil {
		t.Fatal(err)
	}
	signIn, _ := url.Parse(opened)
	q := signIn.Query()
	if q.Get("client_id") != ClientID || q.Get("loopback") != lb.URL() || q.Get("code_challenge") == "" {
		t.Fatalf("sign-in URL missing params: %s", opened)
	}

	raw, _ := json.Marshal(redirectToken{Identifier: "ident-1", State: q.Get("state")})
	target, _ := url.Parse(lb.URL())
	target.RawQuery = url.Values{"token": {base64.RawURLEncoding.EncodeToString(raw)}}.Encode()
	req, _ := http.NewRequest(http.MethodGet, target.String(), nil)
	req.Header.Set("Accept", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK || res.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("loopback status %d", res.StatusCode)
	}
	if origin != TrustedOrigin {
		t.Fatalf("Origin %q", origin)
	}
	sum := sha256.Sum256([]byte(verifier))
	if base64.RawURLEncoding.EncodeToString(sum[:]) != q.Get("code_challenge") {
		t.Fatal("exchange used a verifier that does not match the challenge")
	}
	info := s.Session()
	if info.Status != StatusAuthenticated || info.User == nil || info.User.ID != "u1" || info.Pending {
		t.Fatalf("session after sign-in: %+v", info)
	}

	// Restart: restore validates with Bearer and refreshes the profile.
	s.restore(t.Context())
	if got := s.Session(); got.User == nil || got.User.Name != "Ada Lovelace" {
		t.Fatalf("restored session: %+v", got)
	}

	// A replayed callback after success is a no-op, not an error.
	if err := s.completeWithToken(base64.RawURLEncoding.EncodeToString(raw)); err != nil {
		t.Fatalf("replay: %v", err)
	}
}

func TestRestoreClearsRevokedSession(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("null"))
	}))
	defer api.Close()
	s := NewService(Config{APIBaseURL: api.URL}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	store := &memoryStore{session: &storedSession{Token: "old", User: User{ID: "u1"}}}
	s.store = store
	s.restore(t.Context())
	if s.Session().Status != StatusUnauthenticated || store.session != nil {
		t.Fatalf("revoked session kept: %+v", s.Session())
	}
}

func TestRestoreKeepsSessionWhenAPIDown(t *testing.T) {
	s := NewService(Config{APIBaseURL: "http://127.0.0.1:1"}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.store = &memoryStore{session: &storedSession{Token: "t", User: User{ID: "u1"}}}
	s.restore(t.Context())
	if got := s.Session(); got.Status != StatusAuthenticated || got.User == nil {
		t.Fatalf("offline restore dropped the session: %+v", got)
	}
}
