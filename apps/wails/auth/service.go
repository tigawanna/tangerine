package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/url"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// ChangedEvent fires with a SessionInfo whenever the session changes.
const ChangedEvent = "auth:changed"

// pendingTTL bounds how long a browser sign-in may stay open.
const pendingTTL = 10 * time.Minute

// Status is the frontend's coarse auth state.
type Status string

const (
	StatusLoading         Status = "loading"
	StatusAuthenticated   Status = "authenticated"
	StatusUnauthenticated Status = "unauthenticated"
)

// SessionInfo is everything the WebView gets. Tokens are never in it.
type SessionInfo struct {
	Status Status `json:"status"`
	User   *User  `json:"user"`
	// Pending is true while a browser sign-in is in flight.
	Pending bool `json:"pending"`
	// Persistent is false when the keychain is unavailable (session-only).
	Persistent bool   `json:"persistent"`
	Error      string `json:"error"`
}

type attempt struct {
	verifier string
	created  time.Time
}

// Service is bound to the frontend via Wails.
type Service struct {
	cfg     Config
	api     *apiClient
	store   tokenStore
	log     *slog.Logger
	openURL func(string) error
	emit    func(SessionInfo)
	// onSignedIn runs after a browser sign-in completes (focus the window).
	onSignedIn func()

	mu        sync.Mutex
	status    Status
	session   *storedSession
	pending   map[string]attempt
	lastError string
	loopback  *loopback
}

// NewService wires real clients; Wails hooks are attached in ServiceStartup.
// Logs never include tokens, codes or verifiers.
func NewService(cfg Config, log *slog.Logger) *Service {
	s := &Service{
		cfg:        cfg,
		api:        newAPIClient(cfg),
		store:      newKeychainStore(),
		log:        log.With("component", "auth"),
		openURL:    func(string) error { return nil },
		emit:       func(SessionInfo) {},
		onSignedIn: func() {},
		status:     StatusLoading,
		pending:    map[string]attempt{},
	}
	s.log.Info("auth configured", "api", cfg.APIBaseURL, "signIn", cfg.SignInURL)
	return s
}

// OnSignedIn sets a callback for completed sign-ins. A function, not a
// method, so Wails does not bind it.
func OnSignedIn(s *Service, callback func()) {
	s.onSignedIn = callback
}

// ServiceStartup starts the loopback (at boot, not on click: docs/auth.md
// gotcha 2) and restores a saved session.
func (s *Service) ServiceStartup(ctx context.Context, _ application.ServiceOptions) error {
	app := application.Get()
	s.openURL = app.Browser.OpenURL
	s.emit = func(info SessionInfo) { app.Event.Emit(ChangedEvent, info) }

	lb, err := startLoopback(s.cfg.LoopbackPort, s.completeWithToken)
	if err != nil {
		// Paste-the-token still works without it.
		s.log.Error("loopback failed to start", "error", err)
	} else {
		s.loopback = lb
		s.log.Info("loopback listening", "url", lb.URL(), "preferredPort", s.cfg.LoopbackPort)
	}
	go s.restore(ctx)
	return nil
}

// ServiceShutdown closes the loopback.
func (s *Service) ServiceShutdown() error {
	if s.loopback != nil {
		s.loopback.Close()
	}
	return nil
}

// Session returns the current state without network calls.
func (s *Service) Session() SessionInfo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.infoLocked()
}

// Refresh re-validates the stored session against apps/api.
func (s *Service) Refresh() SessionInfo {
	s.restore(context.Background())
	return s.Session()
}

// StartSignIn opens apps/web /auth in the system browser with PKCE params and
// the loopback URL, like requestAuth() in the Deno preload.
func (s *Service) StartSignIn() error {
	p, err := newPKCE()
	if err != nil {
		return err
	}
	target, err := url.Parse(s.cfg.SignInURL)
	if err != nil {
		return err
	}
	query := target.Query()
	query.Set("client_id", ClientID)
	query.Set("state", p.State)
	query.Set("code_challenge", p.Challenge)
	if s.loopback != nil {
		query.Set("loopback", s.loopback.URL())
	}
	target.RawQuery = query.Encode()

	s.mu.Lock()
	s.prunePendingLocked()
	s.pending[p.State] = attempt{verifier: p.Verifier, created: time.Now()}
	s.lastError = ""
	info := s.infoLocked()
	s.mu.Unlock()
	s.emit(info)

	s.log.Info("sign-in started", "loopback", s.loopback != nil)
	if err := s.openURL(target.String()); err != nil {
		s.failed(err)
		return err
	}
	return nil
}

// CancelSignIn abandons in-flight browser sign-ins.
func (s *Service) CancelSignIn() {
	s.mu.Lock()
	s.pending = map[string]attempt{}
	info := s.infoLocked()
	s.mu.Unlock()
	s.emit(info)
}

// SignInWithToken is the paste fallback: the token the web page shows when
// the loopback could not be reached.
func (s *Service) SignInWithToken(token string) error {
	return s.completeWithToken(token)
}

// GithubAccessToken returns the signed-in user's GitHub OAuth token for
// GitHub API calls from the WebView (same contract as the Deno binding).
func (s *Service) GithubAccessToken() (string, error) {
	s.mu.Lock()
	session := s.session
	s.mu.Unlock()
	if session == nil {
		return "", ErrSignedOut
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	token, err := s.api.GithubAccessToken(ctx, session.Token)
	if err != nil {
		s.log.Warn("github access token failed", "error", err)
	}
	return token, err
}

// SignOut revokes the session on apps/api and forgets it locally.
func (s *Service) SignOut() error {
	s.mu.Lock()
	session := s.session
	s.mu.Unlock()
	if session != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := s.api.SignOut(ctx, session.Token); err != nil {
			s.log.Warn("remote sign-out failed; clearing locally", "error", err)
		}
		cancel()
	}
	err := s.store.Delete()
	s.mu.Lock()
	s.session = nil
	s.status = StatusUnauthenticated
	s.lastError = ""
	s.pending = map[string]attempt{}
	info := s.infoLocked()
	s.mu.Unlock()
	s.emit(info)
	return err
}

func (s *Service) completeWithToken(token string) error {
	decoded, err := decodeRedirectToken(token)
	if err != nil {
		s.failed(err)
		return errors.New("invalid sign-in token")
	}

	s.mu.Lock()
	current, ok := s.pending[decoded.State]
	alreadySignedIn := s.session != nil
	s.mu.Unlock()
	if !ok {
		// Idempotent: a repeat of a callback that already succeeded.
		if alreadySignedIn {
			return nil
		}
		err := errors.New("sign-in expired: start Sign in again from the app")
		s.failed(err)
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	result, err := s.api.Exchange(ctx, decoded.Identifier, decoded.State, current.verifier)
	if err != nil {
		s.failed(err)
		return errors.New("token exchange failed (details in the app log)")
	}

	session := storedSession{Token: result.Token, User: result.User}
	_ = s.store.Save(session)
	s.mu.Lock()
	delete(s.pending, decoded.State)
	s.session = &session
	s.status = StatusAuthenticated
	s.lastError = ""
	info := s.infoLocked()
	s.mu.Unlock()

	s.log.Info("signed in", "userId", result.User.ID, "persistent", s.store.Persistent())
	s.emit(info)
	s.onSignedIn()
	return nil
}

// restore loads the stored session and validates it. Transient API failures
// keep the stored session (docs/auth.md gotcha 5); only a definite "no
// session" from the API clears it.
func (s *Service) restore(ctx context.Context) {
	stored, _ := s.store.Load()
	if stored == nil {
		s.setStatus(StatusUnauthenticated, nil)
		return
	}
	s.setStatus(StatusAuthenticated, stored)

	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	user, token, err := s.api.GetSession(reqCtx, stored.Token)
	if errors.Is(err, ErrSignedOut) {
		s.log.Info("stored session no longer valid")
		_ = s.store.Delete()
		s.setStatus(StatusUnauthenticated, nil)
		return
	}
	if err != nil {
		s.log.Warn("get-session failed; keeping stored session", "error", err)
		return
	}
	next := storedSession{Token: token, User: user}
	_ = s.store.Save(next)
	s.setStatus(StatusAuthenticated, &next)
}

func (s *Service) setStatus(status Status, session *storedSession) {
	s.mu.Lock()
	s.status = status
	s.session = session
	info := s.infoLocked()
	s.mu.Unlock()
	s.emit(info)
}

func (s *Service) failed(err error) {
	s.log.Error("sign-in failed", "error", err)
	s.mu.Lock()
	s.lastError = "Sign-in failed (details in the app log)."
	info := s.infoLocked()
	s.mu.Unlock()
	s.emit(info)
}

func (s *Service) prunePendingLocked() {
	for state, a := range s.pending {
		if time.Since(a.created) > pendingTTL {
			delete(s.pending, state)
		}
	}
}

func (s *Service) infoLocked() SessionInfo {
	s.prunePendingLocked()
	info := SessionInfo{
		Status:     s.status,
		Pending:    len(s.pending) > 0,
		Persistent: s.store.Persistent(),
		Error:      s.lastError,
	}
	if s.session != nil {
		user := s.session.User
		info.User = &user
	}
	return info
}
