// spec: UC-PLUGINKIT-003
package mockhost

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"niceshoply-plugin-kit/internal/manifest"
	remote "niceshoply-plugin-kit/sdk/remote-go"
)

func TestMockHostLifecycleAndWebhook(t *testing.T) {
	now := time.Unix(1798761600, 0)
	dedup := remote.NewMemoryDeduplicator(24 * time.Hour)
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		duplicate, err := remote.VerifyEvent(remote.VerifyOptions{Secret: DefaultSecret, Timestamp: r.Header.Get("X-NiceShoply-Timestamp"), Signature: r.Header.Get("X-NiceShoply-Signature"), EventID: r.Header.Get("X-NiceShoply-Event-Id"), EventType: r.Header.Get("X-NiceShoply-Event-Type"), Body: body, Now: now, Deduplicator: dedup})
		if err != nil || duplicate {
			http.Error(w, fmt.Sprintf("verification failed: %v", err), http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer target.Close()
	m := manifest.Manifest{ID: "com.example.notify", Runtime: manifest.Runtime{Type: "remote", Entry: "https://app.example.com"}, OAuth: &manifest.OAuth{AuthorizeURL: "https://app.example.com/oauth/authorize", TokenURL: "https://app.example.com/oauth/token", Scopes: []string{"orders:read", "webhooks:subscribe"}}, Webhooks: []manifest.Webhook{{Topic: "order.paid", EventVersion: "1", Path: "/webhooks/order-paid"}}}
	mock := New(m)
	mock.Now = func() time.Time { return now }
	server := httptest.NewServer(mock.Handler())
	defer server.Close()
	response := postJSON(t, server.URL+"/__mock/install", InstallRequest{State: "state-123"})
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("install: %s", response.Status)
	}
	var install InstallResponse
	decodeBody(t, response, &install)
	if !install.Recorded || install.Code == "" || install.RedirectTo == "" {
		t.Fatalf("install was not recorded: %+v", install)
	}
	response = postJSON(t, server.URL+"/__mock/lifecycle", LifecycleRequest{Action: "enable"})
	if response.StatusCode != http.StatusOK {
		t.Fatalf("enable: %s", response.Status)
	}
	_ = response.Body.Close()
	response = postJSON(t, server.URL+"/__mock/webhook", WebhookRequest{Topic: "order.paid", Target: target.URL, Data: map[string]any{"order_id": "018f4f2a-6a70-7b1c-8f6d-7a2f0d5a9c11"}})
	if response.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("webhook: %s %s", response.Status, body)
	}
	_ = response.Body.Close()
	response = postJSON(t, server.URL+"/__mock/webhook", WebhookRequest{Topic: "refund.succeeded", Target: target.URL})
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("undeclared topic: %s", response.Status)
	}
	_ = response.Body.Close()
}

func postJSON(t *testing.T, target string, value any) *http.Response {
	t.Helper()
	body, _ := json.Marshal(value)
	response, err := http.Post(target, "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	return response
}

func decodeBody(t *testing.T, response *http.Response, value any) {
	t.Helper()
	defer response.Body.Close()
	if err := json.NewDecoder(response.Body).Decode(value); err != nil {
		t.Fatal(err)
	}
}
