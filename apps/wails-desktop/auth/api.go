package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// User is the Better Auth user as apps/api returns it (githubUsername is an
// additional field set from the GitHub profile on sign-in).
type User struct {
	ID             string  `json:"id"`
	Name           string  `json:"name"`
	Email          string  `json:"email"`
	Image          *string `json:"image"`
	GithubUsername *string `json:"githubUsername"`
	Role           *string `json:"role"`
}

// ErrSignedOut means the API no longer knows the session (revoked/expired).
var ErrSignedOut = errors.New("signed out")

// apiError keeps the path, status and a short body snippet. Never the token.
type apiError struct {
	Method string
	Path   string
	Status int
	Body   string
}

func (e *apiError) Error() string {
	text := fmt.Sprintf("%s %s: http %d", e.Method, e.Path, e.Status)
	if e.Body != "" {
		text += ": " + e.Body
	}
	return text
}

// apiClient talks to apps/api's Better Auth routes with Bearer + Origin,
// matching apiHeaders() in apps/deno-desktop/deno/auth/cookies.ts.
type apiClient struct {
	http *http.Client
	base string
}

func newAPIClient(cfg Config) *apiClient {
	return &apiClient{http: &http.Client{Timeout: 20 * time.Second}, base: cfg.AuthBase()}
}

type exchangeResult struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// Exchange redeems the electron plugin identifier for a session.
func (c *apiClient) Exchange(ctx context.Context, identifier, state, verifier string) (exchangeResult, error) {
	var out exchangeResult
	body := map[string]string{"token": identifier, "state": state, "code_verifier": verifier}
	if _, err := c.do(ctx, http.MethodPost, "/electron/token", "", body, &out); err != nil {
		return out, err
	}
	if out.Token == "" || out.User.ID == "" {
		return out, errors.New("token exchange returned no session")
	}
	return out, nil
}

// GetSession returns the current user, or ErrSignedOut when the API answers
// with no session. Network/5xx errors are returned as-is (keep the session).
func (c *apiClient) GetSession(ctx context.Context, token string) (User, string, error) {
	var out *struct {
		User    *User `json:"user"`
		Session *struct {
			Token string `json:"token"`
		} `json:"session"`
	}
	status, err := c.do(ctx, http.MethodGet, "/get-session", token, nil, &out)
	if status == http.StatusUnauthorized {
		return User{}, "", ErrSignedOut
	}
	if err != nil {
		return User{}, "", err
	}
	if out == nil || out.User == nil {
		return User{}, "", ErrSignedOut
	}
	next := token
	if out.Session != nil && out.Session.Token != "" {
		next = out.Session.Token
	}
	return *out.User, next, nil
}

// SignOut revokes the session server-side. Best effort.
func (c *apiClient) SignOut(ctx context.Context, token string) error {
	_, err := c.do(ctx, http.MethodPost, "/sign-out", token, map[string]string{}, nil)
	return err
}

// GithubAccessToken resolves the GitHub account row id, then asks Better Auth
// for that account's (refreshed if needed) GitHub OAuth token.
func (c *apiClient) GithubAccessToken(ctx context.Context, token string) (string, error) {
	var accounts []struct {
		ID         string `json:"id"`
		ProviderID string `json:"providerId"`
	}
	if _, err := c.do(ctx, http.MethodGet, "/list-accounts", token, nil, &accounts); err != nil {
		return "", err
	}
	accountID := ""
	for _, account := range accounts {
		if account.ProviderID == "github" {
			accountID = account.ID
			break
		}
	}
	if accountID == "" {
		return "", errors.New("GitHub account not linked: sign out and sign in again")
	}
	var out struct {
		AccessToken string `json:"accessToken"`
	}
	body := map[string]string{"accountId": accountID}
	if _, err := c.do(ctx, http.MethodPost, "/get-access-token", token, body, &out); err != nil {
		return "", err
	}
	if out.AccessToken == "" {
		return "", errors.New("GitHub access token unavailable")
	}
	return out.AccessToken, nil
}

func (c *apiClient) do(ctx context.Context, method, path, bearer string, body any, out any) (int, error) {
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			return 0, err
		}
		reader = bytes.NewReader(payload)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, reader)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Origin", TrustedOrigin)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return res.StatusCode, err
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return res.StatusCode, &apiError{Method: method, Path: path, Status: res.StatusCode, Body: snippet(string(data))}
	}
	if out == nil || len(bytes.TrimSpace(data)) == 0 {
		return res.StatusCode, nil
	}
	return res.StatusCode, json.Unmarshal(data, out)
}

func snippet(text string) string {
	text = strings.TrimSpace(text)
	if len(text) > 200 {
		return text[:200] + "…"
	}
	return text
}
