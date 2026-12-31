// Package remote provides Remote App webhook and scoped-token helpers.
package remote

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"
)

const DefaultReplayWindow = 300 * time.Second

var (
	ErrInvalidSignature = errors.New("invalid webhook signature")
	ErrReplayWindow     = errors.New("webhook timestamp outside replay window")
	ErrDuplicateEvent   = errors.New("duplicate webhook event")
	ErrEventType        = errors.New("webhook event type does not match envelope")
)

func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10)))
	mac.Write([]byte("."))
	mac.Write(body)
	return "v1=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifyWebhookSignature validates v1 signatures (including comma-separated key rotation) and the ±300s window.
func VerifyWebhookSignature(secret, timestamp, signature string, body []byte, now time.Time) error {
	return VerifyWebhookSignatureWithWindow(secret, timestamp, signature, body, now, DefaultReplayWindow)
}

func VerifyWebhookSignatureWithWindow(secret, timestamp, signature string, body []byte, now time.Time, window time.Duration) error {
	ts, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return fmt.Errorf("%w: invalid timestamp", ErrReplayWindow)
	}
	valid := false
	for _, candidate := range strings.Split(signature, ",") {
		candidate = strings.TrimSpace(candidate)
		if !strings.HasPrefix(candidate, "v1=") {
			continue
		}
		provided, err := hex.DecodeString(strings.TrimPrefix(candidate, "v1="))
		expected, expectedErr := hex.DecodeString(strings.TrimPrefix(Sign(secret, ts, body), "v1="))
		if err == nil && expectedErr == nil && hmac.Equal(provided, expected) {
			valid = true
		}
	}
	if !valid {
		return ErrInvalidSignature
	}
	delta := now.Unix() - ts
	if delta < 0 {
		delta = -delta
	}
	if delta > int64(window/time.Second) {
		return ErrReplayWindow
	}
	return nil
}

// Deduplicator atomically records an event ID. Implementations must retain IDs for at least 24 hours.
type Deduplicator interface {
	CheckAndMark(eventID string, now time.Time) (duplicate bool, err error)
}

type MemoryDeduplicator struct {
	mu   sync.Mutex
	ttl  time.Duration
	seen map[string]time.Time
}

func NewMemoryDeduplicator(ttl time.Duration) *MemoryDeduplicator {
	if ttl < 24*time.Hour {
		ttl = 24 * time.Hour
	}
	return &MemoryDeduplicator{ttl: ttl, seen: map[string]time.Time{}}
}

func (d *MemoryDeduplicator) CheckAndMark(eventID string, now time.Time) (bool, error) {
	if strings.TrimSpace(eventID) == "" {
		return false, errors.New("event ID is required")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	for id, expires := range d.seen {
		if !now.Before(expires) {
			delete(d.seen, id)
		}
	}
	if _, ok := d.seen[eventID]; ok {
		return true, nil
	}
	d.seen[eventID] = now.Add(d.ttl)
	return false, nil
}

type VerifyOptions struct {
	Secret       string
	Timestamp    string
	Signature    string
	EventID      string
	EventType    string
	Body         []byte
	Now          time.Time
	Deduplicator Deduplicator
}

// VerifyEvent performs signature, replay-window, event-type and idempotency checks in contract order.
func VerifyEvent(options VerifyOptions) (duplicate bool, err error) {
	if err := VerifyWebhookSignature(options.Secret, options.Timestamp, options.Signature, options.Body, options.Now); err != nil {
		return false, err
	}
	var envelope struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	}
	if err := json.Unmarshal(options.Body, &envelope); err != nil {
		return false, fmt.Errorf("decode event envelope: %w", err)
	}
	if options.EventID == "" || envelope.ID != options.EventID {
		return false, errors.New("webhook event ID header does not match envelope")
	}
	if options.EventType == "" || envelope.Type != options.EventType {
		return false, ErrEventType
	}
	if options.Deduplicator != nil {
		duplicate, err := options.Deduplicator.CheckAndMark(options.EventID, options.Now)
		if err != nil {
			return false, err
		}
		if duplicate {
			return true, ErrDuplicateEvent
		}
	}
	return false, nil
}
