// Package sidecar implements the NiceShoply Sidecar JSON RPC v1 contract over HTTP.
package sidecar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

type HealthRequest struct{}
type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

type Explanation struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type InvokeHookRequest struct {
	Hook         string          `json:"hook"`
	InvocationID string          `json:"invocationId"`
	DeadlineMS   int             `json:"deadlineMs"`
	Token        string          `json:"token"`
	Input        json.RawMessage `json:"input"`
}

type InvokeHookResponse struct {
	Output      json.RawMessage `json:"output"`
	Explanation []Explanation   `json:"explanation"`
}

type EventEnvelope struct {
	ID          string          `json:"id"`
	Type        string          `json:"type"`
	Source      string          `json:"source"`
	Time        string          `json:"time"`
	Subject     string          `json:"subject"`
	DataVersion int             `json:"data_version"`
	TenantID    string          `json:"tenant_id"`
	Data        json.RawMessage `json:"data"`
}

type DeliverEventRequest struct {
	Event      EventEnvelope `json:"event"`
	DeliveryID string        `json:"deliveryId"`
	Token      string        `json:"token"`
}

type DeliverEventResponse struct {
	Accepted bool `json:"accepted"`
}

type ShutdownRequest struct{}
type ShutdownResponse struct {
	Accepted bool `json:"accepted"`
}

type ErrorResponse struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type RPCError struct {
	Code    string
	Message string
}

func (e *RPCError) Error() string { return e.Code + ": " + e.Message }

type Extension interface {
	Health(context.Context, HealthRequest) (HealthResponse, error)
	InvokeHook(context.Context, InvokeHookRequest) (InvokeHookResponse, error)
	DeliverEvent(context.Context, DeliverEventRequest) (DeliverEventResponse, error)
	Shutdown(context.Context, ShutdownRequest) (ShutdownResponse, error)
}

type TokenValidator func(token string) error

func RequireScope(tokenScopes []string, required string) error {
	for _, scope := range tokenScopes {
		if scope == required {
			return nil
		}
	}
	return &RPCError{Code: "PERMISSION_DENIED", Message: "missing scope " + required}
}

func NewHandler(extension Extension, validate TokenValidator) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /sidecar.v1.SidecarExtension/Health", func(w http.ResponseWriter, r *http.Request) {
		var req HealthRequest
		respond(w, r, &req, validate, func(ctx context.Context) (any, error) {
			return extension.Health(ctx, req)
		})
	})
	mux.HandleFunc("POST /sidecar.v1.SidecarExtension/InvokeHook", func(w http.ResponseWriter, r *http.Request) {
		var req InvokeHookRequest
		respond(w, r, &req, validate, func(ctx context.Context) (any, error) {
			if req.Hook == "" || req.InvocationID == "" || req.DeadlineMS < 1 || req.DeadlineMS > 2000 {
				return nil, &RPCError{Code: "INVALID_ARGUMENT", Message: "hook, invocationId and deadlineMs (1..2000) are required"}
			}
			return extension.InvokeHook(ctx, req)
		})
	})
	mux.HandleFunc("POST /sidecar.v1.SidecarExtension/DeliverEvent", func(w http.ResponseWriter, r *http.Request) {
		var req DeliverEventRequest
		respond(w, r, &req, validate, func(ctx context.Context) (any, error) {
			if req.Event.ID == "" || req.DeliveryID == "" {
				return nil, &RPCError{Code: "INVALID_ARGUMENT", Message: "event.id and deliveryId are required"}
			}
			return extension.DeliverEvent(ctx, req)
		})
	})
	mux.HandleFunc("POST /sidecar.v1.SidecarExtension/Shutdown", func(w http.ResponseWriter, r *http.Request) {
		var req ShutdownRequest
		respond(w, r, &req, validate, func(ctx context.Context) (any, error) {
			return extension.Shutdown(ctx, req)
		})
	})
	return mux
}

func respond(w http.ResponseWriter, r *http.Request, req any, validate TokenValidator, call func(context.Context) (any, error)) {
	w.Header().Set("Content-Type", "application/json")
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(req); err != nil {
		writeError(w, &RPCError{Code: "INVALID_ARGUMENT", Message: "invalid JSON request"})
		return
	}
	if validate != nil {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if err := validate(token); err != nil {
			writeError(w, err)
			return
		}
	}
	result, err := call(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	_ = json.NewEncoder(w).Encode(result)
}

func writeError(w http.ResponseWriter, err error) {
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) {
		rpcErr = &RPCError{Code: "INTERNAL", Message: err.Error()}
	}
	status := http.StatusBadRequest
	switch rpcErr.Code {
	case "PERMISSION_DENIED":
		status = http.StatusForbidden
	case "DEADLINE_EXCEEDED":
		status = http.StatusGatewayTimeout
	case "UNAVAILABLE":
		status = http.StatusServiceUnavailable
	case "RESOURCE_EXHAUSTED":
		status = http.StatusTooManyRequests
	case "INTERNAL":
		status = http.StatusInternalServerError
	}
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(ErrorResponse{Code: rpcErr.Code, Message: rpcErr.Message})
}

func decodeResponse(resp *http.Response, target any) error {
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		var rpcErr ErrorResponse
		if err := json.NewDecoder(resp.Body).Decode(&rpcErr); err != nil {
			return fmt.Errorf("sidecar RPC returned %s", resp.Status)
		}
		return &RPCError{Code: rpcErr.Code, Message: rpcErr.Message}
	}
	return json.NewDecoder(resp.Body).Decode(target)
}
