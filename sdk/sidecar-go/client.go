package sidecar

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
)

type Client struct {
	BaseURL    string
	Token      string
	HTTPClient *http.Client
}

func (c *Client) Health(ctx context.Context, req HealthRequest) (HealthResponse, error) {
	var out HealthResponse
	err := c.call(ctx, "Health", req, &out)
	return out, err
}

func (c *Client) InvokeHook(ctx context.Context, req InvokeHookRequest) (InvokeHookResponse, error) {
	var out InvokeHookResponse
	err := c.call(ctx, "InvokeHook", req, &out)
	return out, err
}

func (c *Client) DeliverEvent(ctx context.Context, req DeliverEventRequest) (DeliverEventResponse, error) {
	var out DeliverEventResponse
	err := c.call(ctx, "DeliverEvent", req, &out)
	return out, err
}

func (c *Client) Shutdown(ctx context.Context, req ShutdownRequest) (ShutdownResponse, error) {
	var out ShutdownResponse
	err := c.call(ctx, "Shutdown", req, &out)
	return out, err
}

func (c *Client) call(ctx context.Context, method string, input, output any) error {
	body, err := json.Marshal(input)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimSuffix(c.BaseURL, "/")+"/sidecar.v1.SidecarExtension/"+method, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	return decodeResponse(resp, output)
}
