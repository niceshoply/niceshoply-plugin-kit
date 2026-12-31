// spec: UC-PLUGINKIT-004
package remote

import (
	"strings"
	"testing"
	"time"
)

func TestWebhookVerificationAndReplay(t *testing.T) {
	body := []byte(`{"id":"018f4f2a-6a70-7b1c-8f6d-7a2f0d5a9c11","type":"order.paid"}`)
	now := time.Unix(1798761600, 0)
	signature := Sign("whsec_local_test_key_do_not_use", now.Unix(), body)
	dedup := NewMemoryDeduplicator(24 * time.Hour)
	options := VerifyOptions{Secret: "whsec_local_test_key_do_not_use", Timestamp: "1798761600", Signature: signature, EventID: "018f4f2a-6a70-7b1c-8f6d-7a2f0d5a9c11", EventType: "order.paid", Body: body, Now: now, Deduplicator: dedup}
	duplicate, err := VerifyEvent(options)
	if err != nil || duplicate {
		t.Fatalf("first delivery failed: duplicate=%v err=%v", duplicate, err)
	}
	duplicate, err = VerifyEvent(options)
	if !duplicate || err != ErrDuplicateEvent {
		t.Fatalf("replayed delivery was not deduplicated: duplicate=%v err=%v", duplicate, err)
	}
	if err := VerifyWebhookSignature("wrong", options.Timestamp, signature, body, now); err != ErrInvalidSignature {
		t.Fatalf("wrong secret: %v", err)
	}
	if err := VerifyWebhookSignature(options.Secret, options.Timestamp, signature, body, now.Add(301*time.Second)); err != ErrReplayWindow {
		t.Fatalf("expired timestamp: %v", err)
	}
	rotated := "v1=00," + signature
	if err := VerifyWebhookSignature(options.Secret, options.Timestamp, rotated, body, now); err != nil {
		t.Fatalf("rotated signature list: %v", err)
	}
}

func TestScopedClientPermissionAndToken(t *testing.T) {
	if HasScope([]string{"orders:read"}, "storage:kv") {
		t.Fatal("unexpected scope grant")
	}
	if !strings.Contains(ErrInsufficientScope.Error(), "AUTH_INSUFFICIENT_SCOPE") {
		t.Fatal("permission error must preserve contract code")
	}
}
