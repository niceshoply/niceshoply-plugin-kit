// spec: UC-PLUGINKIT-006, UC-PKIT-010
package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"niceshoply-plugin-kit/internal/artifact"
)

func TestArtifactRoundTripAndTamperRejection(t *testing.T) {
	root := t.TempDir()
	extension := filepath.Join(root, "extension")
	out := filepath.Join(root, "dist")
	assertCLI(t, 0, "create", "remote-notify", extension, "--id", "com.example.roundtrip")
	assertCLI(t, 0, "validate", extension, "--json")
	assertCLI(t, 0, "test", extension)
	assertCLI(t, 0, "package", extension, "--out", out)
	zipPath := filepath.Join(out, "com.example.roundtrip-1.0.0.zip")
	keyPrefix := filepath.Join(root, "release")
	assertCLI(t, 0, "keygen", "--out", keyPrefix)
	assertCLI(t, 0, "sign", zipPath, "--key", keyPrefix+".key")
	assertCLI(t, 0, "verify", zipPath, "--pub", keyPrefix+".pub")
	file, err := os.OpenFile(zipPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write([]byte("tampered"))
	_ = file.Close()
	assertCLI(t, 1, "verify", zipPath, "--pub", keyPrefix+".pub")
}

func TestPublishLocalRegistry(t *testing.T) {
	root := t.TempDir()
	extension := filepath.Join(root, "extension")
	out := filepath.Join(root, "dist")
	registry := filepath.Join(root, "registry")
	assertCLI(t, 0, "create", "sidecar-payment", extension)
	assertCLI(t, 0, "package", extension, "--out", out)
	zipPath := filepath.Join(out, "com.example.sidecar-payment-1.0.0.zip")
	assertCLI(t, 0, "keygen", "--out", filepath.Join(root, "release"))
	assertCLI(t, 0, "sign", zipPath, "--key", filepath.Join(root, "release.key"))
	assertCLI(t, 0, "publish", zipPath, "--registry", registry)
	data, err := os.ReadFile(filepath.Join(registry, "index.json"))
	if err != nil {
		t.Fatal(err)
	}
	var index artifact.RegistryIndex
	if err := json.Unmarshal(data, &index); err != nil {
		t.Fatal(err)
	}
	if len(index.Plugins) != 1 || index.Plugins[0].ID != "com.example.sidecar-payment" {
		t.Fatalf("registry index: %+v", index)
	}
}

func TestTunnelLimitAndVersion(t *testing.T) {
	code, _, stderr := runCLI("dev", ".", "--tunnel")
	if code == 0 || !strings.Contains(stderr, "REQ-PKIT-009") {
		t.Fatalf("tunnel limitation was not explicit: code=%d stderr=%s", code, stderr)
	}
	code, stdout, _ := runCLI("--version")
	if code != 0 || strings.TrimSpace(stdout) != "0.1.0" {
		t.Fatalf("version: code=%d stdout=%s", code, stdout)
	}
}

func TestMCPSubcommand(t *testing.T) {
	// --help 必须列出 mcp 子命令，--version 行为保持不变。
	code, stdout, _ := runCLI("--help")
	if code != 0 || !strings.Contains(stdout, "\n  mcp\n") {
		t.Fatalf("help 未列出 mcp: code=%d stdout=%s", code, stdout)
	}
	code, stdout, _ = runCLI("mcp", "--help")
	if code != 0 || !strings.Contains(stdout, "usage: mcp") {
		t.Fatalf("mcp --help: code=%d stdout=%s", code, stdout)
	}
	code, _, _ = runCLI("mcp", "--unknown")
	if code != 1 {
		t.Fatalf("mcp 未知参数应返回退出码 1，实际 %d", code)
	}

	// mcp 子命令通过 stdin/stdout 逐行 JSON-RPC 交互。
	original := stdin
	stdin = strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"ping\"}\n{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n")
	defer func() { stdin = original }()
	code, stdout, stderr := runCLI("mcp")
	if code != 0 {
		t.Fatalf("mcp 退出码 = %d，stderr=%s", code, stderr)
	}
	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 1 {
		t.Fatalf("mcp 响应行数 = %d，期望 1: %q", len(lines), stdout)
	}
	var resp map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &resp); err != nil {
		t.Fatalf("mcp 响应不是合法 JSON: %v (%q)", err, lines[0])
	}
	if resp["jsonrpc"] != "2.0" || resp["id"] != float64(1) {
		t.Fatalf("mcp ping 响应非法: %v", resp)
	}
	if result, ok := resp["result"].(map[string]any); !ok || len(result) != 0 {
		t.Fatalf("mcp ping result 应为 {}: %v", resp["result"])
	}
}

func assertCLI(t *testing.T, expected int, args ...string) {
	t.Helper()
	code, stdout, stderr := runCLI(args...)
	if code != expected {
		t.Fatalf("CLI %v: code=%d expected=%d\nstdout=%s\nstderr=%s", args, code, expected, stdout, stderr)
	}
}

func runCLI(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(args, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}
