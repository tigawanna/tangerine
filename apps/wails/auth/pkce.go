package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
)

// pkce is one sign-in attempt's secrets. The verifier never leaves Go.
type pkce struct {
	State     string
	Verifier  string
	Challenge string
}

func newPKCE() (pkce, error) {
	state, err := randomAlnum(16)
	if err != nil {
		return pkce{}, err
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return pkce{}, err
	}
	verifier := base64.RawURLEncoding.EncodeToString(raw)
	sum := sha256.Sum256([]byte(verifier))
	return pkce{
		State:     state,
		Verifier:  verifier,
		Challenge: base64.RawURLEncoding.EncodeToString(sum[:]),
	}, nil
}

func randomAlnum(n int) (string, error) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	for i, b := range buf {
		buf[i] = alphabet[int(b)%len(alphabet)]
	}
	return string(buf), nil
}

// redirectToken is what the web page hands to the loopback (or the user
// pastes): base64url JSON with the electron plugin's identifier and our state.
type redirectToken struct {
	Identifier string `json:"identifier"`
	State      string `json:"state"`
}

func decodeRedirectToken(token string) (redirectToken, error) {
	token = strings.TrimSpace(token)
	if unescaped, err := url.QueryUnescape(token); err == nil {
		token = unescaped
	}
	token = strings.TrimRight(token, "=")
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		// Some browsers hand back standard base64.
		raw, err = base64.RawStdEncoding.DecodeString(token)
	}
	if err != nil {
		return redirectToken{}, fmt.Errorf("token is not base64: %w", err)
	}
	var out redirectToken
	if err := json.Unmarshal(raw, &out); err != nil {
		return redirectToken{}, fmt.Errorf("token is not JSON: %w", err)
	}
	if out.Identifier == "" || out.State == "" {
		return redirectToken{}, errors.New("token is missing identifier or state")
	}
	return out, nil
}
