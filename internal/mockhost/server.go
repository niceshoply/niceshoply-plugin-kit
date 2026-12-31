// Package mockhost provides the local NiceShoply lifecycle and webhook mock host.
package mockhost

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"niceshoply-plugin-kit/internal/manifest"
	remote "niceshoply-plugin-kit/sdk/remote-go"
)

const DefaultSecret = "whsec_local_mock_do_not_use"

type Server struct {
	Manifest manifest.Manifest
	Secret   string
	Now      func() time.Time
	Client   *http.Client

	mu            sync.Mutex
	status        string
	installations []InstallResponse
}

type InstallRequest struct {
	State string `json:"state"`
}

type InstallResponse struct {
	PluginID   string   `json:"pluginId"`
	Code       string   `json:"code"`
	State      string   `json:"state"`
	Scopes     []string `json:"scopes"`
	RedirectTo string   `json:"redirect_to"`
	ExpiresIn  int      `json:"expires_in"`
	Recorded   bool     `json:"recorded"`
	Lifecycle  string   `json:"lifecycle"`
}

type WebhookRequest struct {
	Topic     string         `json:"topic"`
	Target    string         `json:"target"`
	Secret    string         `json:"secret"`
	EventID   string         `json:"eventId"`
	Timestamp int64          `json:"timestamp"`
	Data      map[string]any `json:"data"`
}

type WebhookResponse struct {
	EventID      string `json:"eventId"`
	DeliveryID   string `json:"deliveryId"`
	Signature    string `json:"signature"`
	Target       string `json:"target"`
	StatusCode   int    `json:"statusCode"`
	ResponseBody string `json:"responseBody"`
}

type LifecycleRequest struct {
	Action string `json:"action"`
}

type LifecycleResponse struct {
	Status string `json:"status"`
}

func New(m manifest.Manifest) *Server {
	return &Server{Manifest: m, Secret: DefaultSecret, Now: time.Now, Client: &http.Client{Timeout: 5 * time.Second}, status: "discovered"}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /__mock/health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{"status": "ok", "pluginId": s.Manifest.ID, "lifecycle": s.Lifecycle()})
	})
	mux.HandleFunc("POST /__mock/install", func(w http.ResponseWriter, r *http.Request) {
		var req InstallRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		if s.Manifest.Runtime.Type != "remote" || s.Manifest.OAuth == nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "OAuth install is available for remote extensions only"})
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.status != "discovered" && s.status != "disabled" {
			writeJSON(w, http.StatusConflict, map[string]string{"error": "extension cannot be installed from " + s.status})
			return
		}
		if req.State == "" {
			req.State = "mock-state"
		}
		code := uuid7(s.Now())
		callback, _ := url.Parse(s.Manifest.OAuth.AuthorizeURL)
		query := callback.Query()
		query.Set("code", code)
		query.Set("state", req.State)
		callback.RawQuery = query.Encode()
		response := InstallResponse{PluginID: s.Manifest.ID, Code: code, State: req.State, Scopes: s.Manifest.OAuth.Scopes, RedirectTo: callback.String(), ExpiresIn: 300, Recorded: true, Lifecycle: "installed"}
		s.status = "installed"
		s.installations = append(s.installations, response)
		writeJSON(w, http.StatusCreated, response)
	})
	mux.HandleFunc("POST /__mock/webhook", s.handleWebhook)
	mux.HandleFunc("POST /__mock/lifecycle", func(w http.ResponseWriter, r *http.Request) {
		var req LifecycleRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
			return
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		next, err := nextLifecycle(s.status, req.Action)
		if err != nil {
			writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
			return
		}
		s.status = next
		writeJSON(w, http.StatusOK, LifecycleResponse{Status: next})
	})
	return mux
}

func (s *Server) Lifecycle() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.status
}

func (s *Server) handleWebhook(w http.ResponseWriter, r *http.Request) {
	var req WebhookRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON"})
		return
	}
	if s.Manifest.Runtime.Type != "remote" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "webhook delivery is available for remote extensions only"})
		return
	}
	matched := false
	for _, subscription := range s.Manifest.Webhooks {
		if subscription.Topic == req.Topic {
			matched = true
			if req.Target == "" {
				req.Target = strings.TrimSuffix(s.Manifest.Runtime.Entry, "/") + subscription.Path
			}
		}
	}
	if !matched {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "topic is not declared by this extension"})
		return
	}
	if !loopbackURL(req.Target) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "mock delivery target must be an HTTP(S) loopback URL"})
		return
	}
	now := s.Now()
	if req.Timestamp == 0 {
		req.Timestamp = now.Unix()
	}
	if req.EventID == "" {
		req.EventID = uuid7(now)
	}
	if req.Data == nil {
		req.Data = map[string]any{"mock": true}
	}
	deliveryID := uuid7(now)
	envelope := map[string]any{
		"id": req.EventID, "type": req.Topic, "source": "niceshoply", "time": now.UTC().Format(time.RFC3339Nano),
		"subject": "order/" + uuid7(now), "data_version": 1, "tenant_id": "018f4f2a-6a70-4b1c-8f6d-7a2f0d5a9c11", "data": req.Data,
	}
	body, _ := json.Marshal(envelope)
	secret := req.Secret
	if secret == "" {
		secret = s.Secret
	}
	signature := remote.Sign(secret, req.Timestamp, body)
	delivery, err := http.NewRequestWithContext(r.Context(), http.MethodPost, req.Target, bytes.NewReader(body))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	delivery.Header.Set("Content-Type", "application/json; charset=utf-8")
	delivery.Header.Set("X-NiceShoply-Event-Id", req.EventID)
	delivery.Header.Set("X-NiceShoply-Delivery-Id", deliveryID)
	delivery.Header.Set("X-NiceShoply-Timestamp", fmt.Sprintf("%d", req.Timestamp))
	delivery.Header.Set("X-NiceShoply-Signature", signature)
	delivery.Header.Set("X-NiceShoply-Event-Type", req.Topic)
	resp, err := s.Client.Do(delivery)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	defer resp.Body.Close()
	var responseBody bytes.Buffer
	_, _ = responseBody.ReadFrom(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": "extension returned non-2xx", "statusCode": resp.StatusCode, "responseBody": responseBody.String()})
		return
	}
	writeJSON(w, http.StatusOK, WebhookResponse{EventID: req.EventID, DeliveryID: deliveryID, Signature: signature, Target: req.Target, StatusCode: resp.StatusCode, ResponseBody: responseBody.String()})
}

func loopbackURL(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return false
	}
	hostname := parsed.Hostname()
	if strings.EqualFold(hostname, "localhost") {
		return true
	}
	ip := net.ParseIP(hostname)
	return ip != nil && ip.IsLoopback()
}

func nextLifecycle(current, action string) (string, error) {
	switch action {
	case "enable":
		if current == "installed" || current == "disabled" {
			return "enabled", nil
		}
	case "disable":
		if current == "enabled" {
			return "disabled", nil
		}
	case "upgrade":
		if current == "installed" || current == "enabled" || current == "disabled" {
			return current, nil
		}
	case "uninstall":
		if current != "discovered" && current != "uninstalled" {
			return "uninstalled", nil
		}
	}
	return "", errors.New("invalid lifecycle transition " + current + " --" + action + "-->")
}

func uuid7(now time.Time) string {
	var value [16]byte
	_, _ = rand.Read(value[:])
	ms := uint64(now.UnixMilli())
	value[0] = byte(ms >> 40)
	value[1] = byte(ms >> 32)
	value[2] = byte(ms >> 24)
	value[3] = byte(ms >> 16)
	value[4] = byte(ms >> 8)
	value[5] = byte(ms)
	value[6] = (value[6] & 0x0f) | 0x70
	value[8] = (value[8] & 0x3f) | 0x80
	encoded := hex.EncodeToString(value[:])
	return encoded[0:8] + "-" + encoded[8:12] + "-" + encoded[12:16] + "-" + encoded[16:20] + "-" + encoded[20:32]
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
