package remote

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

var ErrInsufficientScope = errors.New("AUTH_INSUFFICIENT_SCOPE")

type TokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// ExchangeAuthorizationCode exchanges an OAuth authorization code and PKCE verifier at the contract token endpoint.
func ExchangeAuthorizationCode(ctx context.Context, httpClient *http.Client, tokenURL, clientID, code, redirectURI, verifier string) (TokenResponse, error) {
	var result TokenResponse
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	form := url.Values{
		"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code},
		"redirect_uri": {redirectURI}, "code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := httpClient.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return result, fmt.Errorf("token endpoint returned %s: %s", resp.Status, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return result, err
	}
	if result.AccessToken == "" || result.TokenType != "Bearer" {
		return result, errors.New("token endpoint returned an invalid scoped token")
	}
	return result, nil
}

type ScopedClient struct {
	BaseURL    string
	Token      string
	Scopes     []string
	HTTPClient *http.Client
}

// Do performs an Extension API request only when the granted scopes include requiredScope.
func (c *ScopedClient) Do(ctx context.Context, method, path, requiredScope string, body io.Reader) (*http.Response, error) {
	if !HasScope(c.Scopes, requiredScope) {
		return nil, fmt.Errorf("%w: %s", ErrInsufficientScope, requiredScope)
	}
	base, err := url.Parse(c.BaseURL)
	if err != nil || base.Scheme == "" || base.Host == "" {
		return nil, errors.New("invalid Extension API base URL")
	}
	relative, err := url.Parse(path)
	if err != nil || relative.IsAbs() || strings.Contains(path, "..") {
		return nil, errors.New("Extension API path must be relative and traversal-free")
	}
	base.Path = strings.TrimSuffix(base.Path, "/") + "/" + strings.TrimPrefix(relative.Path, "/")
	base.RawQuery = relative.RawQuery
	req, err := http.NewRequestWithContext(ctx, method, base.String(), body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	client := c.HTTPClient
	if client == nil {
		client = http.DefaultClient
	}
	return client.Do(req)
}

func HasScope(granted []string, required string) bool {
	for _, scope := range granted {
		if scope == required {
			return true
		}
	}
	return false
}
