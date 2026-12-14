package auth

import (
	"encoding/json"
	"errors"
	"sync"

	"github.com/zalando/go-keyring"
)

const (
	keyringService = "com.tigawanna.tangerine"
	keyringUser    = "session"
)

// storedSession is what survives restarts: the raw Better Auth session token
// (sent as Bearer) and the last known user.
type storedSession struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// tokenStore persists the session. The OS keychain when it works, memory
// otherwise (no Secret Service on some Linux setups): never a plain file.
type tokenStore interface {
	Load() (*storedSession, error)
	Save(storedSession) error
	Delete() error
	Persistent() bool
}

type keychainStore struct {
	mu       sync.Mutex
	memory   *storedSession
	disabled bool
}

func newKeychainStore() *keychainStore {
	return &keychainStore{}
}

func (k *keychainStore) Load() (*storedSession, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.disabled {
		return k.memory, nil
	}
	raw, err := keyring.Get(keyringService, keyringUser)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		k.disabled = true
		return k.memory, nil
	}
	var session storedSession
	if err := json.Unmarshal([]byte(raw), &session); err != nil || session.Token == "" {
		return nil, nil
	}
	return &session, nil
}

func (k *keychainStore) Save(session storedSession) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.memory = &session
	if k.disabled {
		return nil
	}
	raw, err := json.Marshal(session)
	if err != nil {
		return err
	}
	if err := keyring.Set(keyringService, keyringUser, string(raw)); err != nil {
		k.disabled = true
	}
	return nil
}

func (k *keychainStore) Delete() error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.memory = nil
	if k.disabled {
		return nil
	}
	err := keyring.Delete(keyringService, keyringUser)
	if errors.Is(err, keyring.ErrNotFound) {
		return nil
	}
	return err
}

func (k *keychainStore) Persistent() bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return !k.disabled
}
