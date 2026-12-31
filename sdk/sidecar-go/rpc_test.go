// spec: UC-PLUGINKIT-004
package sidecar

import (
	"context"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"testing"
)

type exampleExtension struct{ accepted bool }

func (e *exampleExtension) Health(context.Context, HealthRequest) (HealthResponse, error) {
	return HealthResponse{Status: "ok", Version: "1.0.0"}, nil
}
func (e *exampleExtension) InvokeHook(_ context.Context, req InvokeHookRequest) (InvokeHookResponse, error) {
	if req.Hook != "payment.filter" {
		return InvokeHookResponse{}, &RPCError{Code: "INVALID_ARGUMENT", Message: "unsupported hook"}
	}
	return InvokeHookResponse{Output: json.RawMessage(`{"providers":["sandbox"]}`), Explanation: []Explanation{{Code: "SANDBOX", Message: "sandbox provider"}}}, nil
}
func (e *exampleExtension) DeliverEvent(_ context.Context, req DeliverEventRequest) (DeliverEventResponse, error) {
	e.accepted = req.Event.ID != ""
	return DeliverEventResponse{Accepted: e.accepted}, nil
}
func (e *exampleExtension) Shutdown(context.Context, ShutdownRequest) (ShutdownResponse, error) {
	return ShutdownResponse{Accepted: true}, nil
}

func TestSidecarRPCRoundTrip(t *testing.T) {
	extension := &exampleExtension{}
	server := httptest.NewServer(NewHandler(extension, func(token string) error {
		if token != "short-lived-token" {
			return &RPCError{Code: "PERMISSION_DENIED", Message: "invalid token"}
		}
		return nil
	}))
	defer server.Close()
	client := &Client{BaseURL: server.URL, Token: "short-lived-token"}
	health, err := client.Health(context.Background(), HealthRequest{})
	if err != nil || health.Status != "ok" {
		t.Fatalf("health: %+v %v", health, err)
	}
	hook, err := client.InvokeHook(context.Background(), InvokeHookRequest{Hook: "payment.filter", InvocationID: "018f4f2a-6a70-7b1c-8f6d-7a2f0d5a9c11", DeadlineMS: 300, Input: json.RawMessage(`{}`)})
	if err != nil || string(hook.Output) != `{"providers":["sandbox"]}` {
		t.Fatalf("hook: %s %v", hook.Output, err)
	}
	event, err := client.DeliverEvent(context.Background(), DeliverEventRequest{Event: EventEnvelope{ID: "event-1"}, DeliveryID: "delivery-1"})
	if err != nil || !event.Accepted {
		t.Fatalf("event: %+v %v", event, err)
	}
	shutdown, err := client.Shutdown(context.Background(), ShutdownRequest{})
	if err != nil || !shutdown.Accepted {
		t.Fatalf("shutdown: %+v %v", shutdown, err)
	}
	client.Token = "wrong"
	_, err = client.Health(context.Background(), HealthRequest{})
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != "PERMISSION_DENIED" {
		t.Fatalf("permission error: %v", err)
	}
}
