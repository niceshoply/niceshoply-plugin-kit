// spec: UC-PLUGINKIT-002
package manifest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateInvalidManifests(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(map[string]any)
		runtime  string
		wantPath string
	}{
		{name: "unknown capability", mutate: func(m map[string]any) { m["capabilities"] = []any{"database:admin"} }, wantPath: "capabilities"},
		{name: "missing required field", mutate: func(m map[string]any) { delete(m, "license") }, wantPath: "plugin.json"},
		{name: "invalid runtime", mutate: func(m map[string]any) {
			m["runtime"] = map[string]any{"type": "process", "entry": "https://app.example.com"}
		}, wantPath: "runtime"},
		{name: "remote missing oauth", mutate: func(m map[string]any) { delete(m, "oauth") }, wantPath: "plugin.json"},
		{name: "remote scope escalation", mutate: func(m map[string]any) { m["oauth"].(map[string]any)["scopes"] = []any{"orders:read", "storage:kv"} }, wantPath: "oauth.scopes.1"},
		{name: "invalid semver", mutate: func(m map[string]any) { m["version"] = "01.2.3" }, wantPath: "version"},
		{name: "unknown webhook topic", mutate: func(m map[string]any) { m["webhooks"].([]any)[0].(map[string]any)["topic"] = "order.unknown" }, wantPath: "webhooks.0.topic"},
		{name: "admin capability mismatch", mutate: func(m map[string]any) {
			m["adminUi"] = []any{map[string]any{"slot": "order.details.card", "entry": "https://app.example.com/admin"}}
		}, wantPath: "adminUi"},
		{name: "invalid theme block", mutate: withTheme(func(theme map[string]any) { theme["blockId"] = "Bad_Block" }), wantPath: "themeExtensions.0.blockId"},
		{name: "invalid theme slot", mutate: withTheme(func(theme map[string]any) { theme["slots"] = []any{"checkout.payment"} }), wantPath: "themeExtensions.0.slots"},
		{name: "sidecar missing resources", runtime: "sidecar", mutate: func(m map[string]any) { delete(m["runtime"].(map[string]any), "resources") }, wantPath: "runtime.resources"},
		{name: "sidecar missing network", runtime: "sidecar", mutate: func(m map[string]any) { delete(m["runtime"].(map[string]any), "network") }, wantPath: "runtime.network"},
		{name: "wasm network forbidden", runtime: "wasm", mutate: func(m map[string]any) { m["runtime"].(map[string]any)["network"] = []any{"example.com"} }, wantPath: "runtime"},
		{name: "wasm missing limits", runtime: "wasm", mutate: func(m map[string]any) { delete(m["runtime"].(map[string]any), "limits") }, wantPath: "runtime.limits"},
		{name: "hook capability mismatch", runtime: "wasm", mutate: func(m map[string]any) { m["capabilities"] = []any{"shipping:provider"} }, wantPath: "hooks.0.name"},
		{name: "html display text", mutate: func(m map[string]any) { m["name"] = "<script>alert(1)</script>" }, wantPath: "name"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			m := validManifest(test.runtime)
			test.mutate(m)
			data, _ := json.Marshal(m)
			if err := os.WriteFile(filepath.Join(dir, "plugin.json"), data, 0o644); err != nil {
				t.Fatal(err)
			}
			writeRuntimeFiles(t, dir, test.runtime)
			report := NewValidator().ValidateDir(dir)
			if report.Valid {
				t.Fatalf("invalid manifest passed: %s", test.name)
			}
			found := false
			for _, issue := range report.Errors {
				if strings.HasPrefix(issue.Path, test.wantPath) {
					found = true
				}
			}
			if !found {
				t.Fatalf("expected path %q, got %+v", test.wantPath, report.Errors)
			}
		})
	}
}

func withTheme(mutate func(map[string]any)) func(map[string]any) {
	return func(m map[string]any) {
		m["capabilities"] = []any{"orders:read", "webhooks:subscribe", "theme:extension"}
		theme := map[string]any{"blockId": "promo", "name": "Promo", "slots": []any{"product.detail.bottom"}, "entry": "https://app.example.com/theme/promo"}
		mutate(theme)
		m["themeExtensions"] = []any{theme}
	}
}

func validManifest(runtimeType string) map[string]any {
	m := map[string]any{
		"schemaVersion": "1", "id": "com.example.extension", "name": "Extension", "description": "Example extension",
		"vendor": "Example", "version": "1.0.0", "license": "MIT",
		"compatibility": map[string]any{"niceshoply": ">=1.0.0 <2.0.0", "pluginApi": "1"},
	}
	switch runtimeType {
	case "sidecar":
		m["capabilities"] = []any{"payment:provider"}
		m["runtime"] = map[string]any{"type": "sidecar", "entry": "registry.example/payment:1.0.0", "healthcheck": "/healthz", "timeoutMs": 3000, "resources": map[string]any{"cpu": 0.5, "memoryMb": 128, "maxConcurrency": 4}, "network": []any{}}
		m["hooks"] = []any{map[string]any{"name": "payment.filter", "mode": "sync", "timeoutMs": 300, "onFailure": "use_default"}}
	case "wasm":
		m["capabilities"] = []any{"checkout:fee"}
		m["runtime"] = map[string]any{"type": "wasm", "entry": "module.wasm", "timeoutMs": 50, "limits": map[string]any{"memoryMb": 16, "fuel": 100000}}
		m["hooks"] = []any{map[string]any{"name": "checkout.fee", "mode": "sync", "timeoutMs": 50, "onFailure": "use_default"}}
	default:
		m["capabilities"] = []any{"orders:read", "webhooks:subscribe"}
		m["runtime"] = map[string]any{"type": "remote", "entry": "https://app.example.com", "timeoutMs": 5000}
		m["oauth"] = map[string]any{"authorizeUrl": "https://app.example.com/oauth/authorize", "tokenUrl": "https://app.example.com/oauth/token", "scopes": []any{"orders:read", "webhooks:subscribe"}}
		m["webhooks"] = []any{map[string]any{"topic": "order.paid", "eventVersion": "1", "path": "/webhooks/order-paid"}}
	}
	return m
}

func writeRuntimeFiles(t *testing.T, dir, runtimeType string) {
	t.Helper()
	name := "main.go"
	if runtimeType == "sidecar" {
		name = "Dockerfile"
	} else if runtimeType == "wasm" {
		name = "src/lib.rs"
	}
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("test fixture"), 0o644); err != nil {
		t.Fatal(err)
	}
}
