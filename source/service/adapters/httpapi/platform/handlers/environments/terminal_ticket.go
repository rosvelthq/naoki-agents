package environments

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"
)

const (
	terminalTicketTTL     = 60 * time.Second
	terminalTicketPurpose = "naoki-terminal-ticket-v1\n"
	terminalReplayLimit   = 4096
)

var errInvalidTerminalTicket = errors.New("invalid terminal ticket")

type terminalTicket struct {
	AccountID     string
	EnvironmentID string
	Service       string
	ContainerRef  string
	ExpiresAt     time.Time
	Nonce         string
}

type terminalTicketWire struct {
	AccountID     string `json:"account_id"`
	EnvironmentID string `json:"environment_id"`
	Service       string `json:"service"`
	ContainerRef  string `json:"container_ref"`
	ExpiresAt     int64  `json:"expires_at"`
	Nonce         string `json:"nonce"`
}

// terminalTicketStore signs stateless tickets and keeps only a bounded,
// replica-local set of consumed nonces. Another replica can verify a ticket;
// replay rejection is deliberately best-effort within each replica.
type terminalTicketStore struct {
	secret   []byte
	now      func() time.Time
	mu       sync.Mutex
	consumed map[string]time.Time
}

func newTerminalTicketStore(secret string, now func() time.Time) (*terminalTicketStore, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return nil, errors.New("terminal ticket secret is empty")
	}
	return &terminalTicketStore{secret: []byte(secret), now: now, consumed: make(map[string]time.Time)}, nil
}

func (s *terminalTicketStore) issue(ticket terminalTicket) (string, error) {
	if ticket.AccountID == "" || ticket.EnvironmentID == "" || ticket.Service == "" || ticket.ContainerRef == "" {
		return "", errors.New("terminal ticket: missing claims")
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", err
	}
	ticket.Nonce = base64.RawURLEncoding.EncodeToString(random[:])
	ticket.ExpiresAt = s.now().Add(terminalTicketTTL)
	body, err := json.Marshal(terminalTicketWire{
		AccountID: ticket.AccountID, EnvironmentID: ticket.EnvironmentID,
		Service: ticket.Service, ContainerRef: ticket.ContainerRef,
		ExpiresAt: ticket.ExpiresAt.Unix(), Nonce: ticket.Nonce,
	})
	if err != nil {
		return "", err
	}
	encoded := base64.RawURLEncoding.EncodeToString(body)
	return encoded + "." + base64.RawURLEncoding.EncodeToString(s.tag(encoded)), nil
}

func (s *terminalTicketStore) consume(value, environmentID, service, containerRef string) (terminalTicket, error) {
	encoded, encodedMAC, ok := strings.Cut(strings.TrimSpace(value), ".")
	if !ok {
		return terminalTicket{}, errInvalidTerminalTicket
	}
	gotMAC, err := base64.RawURLEncoding.DecodeString(encodedMAC)
	if err != nil || !hmac.Equal(gotMAC, s.tag(encoded)) {
		return terminalTicket{}, errInvalidTerminalTicket
	}
	body, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return terminalTicket{}, errInvalidTerminalTicket
	}
	var wire terminalTicketWire
	if json.Unmarshal(body, &wire) != nil || wire.AccountID == "" || wire.EnvironmentID == "" || wire.Service == "" || wire.ContainerRef == "" || wire.Nonce == "" {
		return terminalTicket{}, errInvalidTerminalTicket
	}
	expiresAt := time.Unix(wire.ExpiresAt, 0)
	now := s.now()
	if wire.EnvironmentID != environmentID || wire.Service != service || wire.ContainerRef != containerRef || !now.Before(expiresAt) {
		return terminalTicket{}, errInvalidTerminalTicket
	}
	if !s.consumeNonce(wire.Nonce, expiresAt, now) {
		return terminalTicket{}, errInvalidTerminalTicket
	}
	return terminalTicket{
		AccountID: wire.AccountID, EnvironmentID: wire.EnvironmentID,
		Service: wire.Service, ContainerRef: wire.ContainerRef,
		ExpiresAt: expiresAt, Nonce: wire.Nonce,
	}, nil
}

func (s *terminalTicketStore) consumeNonce(nonce string, expiresAt, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for existing, expiry := range s.consumed {
		if !now.Before(expiry) {
			delete(s.consumed, existing)
		}
	}
	if _, replay := s.consumed[nonce]; replay {
		return false
	}
	if len(s.consumed) >= terminalReplayLimit {
		var oldestNonce string
		var oldestExpiry time.Time
		for existing, expiry := range s.consumed {
			if oldestNonce == "" || expiry.Before(oldestExpiry) {
				oldestNonce, oldestExpiry = existing, expiry
			}
		}
		delete(s.consumed, oldestNonce)
	}
	s.consumed[nonce] = expiresAt
	return true
}

func (s *terminalTicketStore) tag(encoded string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(terminalTicketPurpose))
	_, _ = mac.Write([]byte(encoded))
	return mac.Sum(nil)
}
