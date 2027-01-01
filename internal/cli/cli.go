// Package cli implements the niceshoply-plugin-kit command-line interface.
package cli

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"niceshoply-plugin-kit/internal/artifact"
	"niceshoply-plugin-kit/internal/buildinfo"
	"niceshoply-plugin-kit/internal/manifest"
	"niceshoply-plugin-kit/internal/mcp"
	"niceshoply-plugin-kit/internal/mockhost"
	"niceshoply-plugin-kit/internal/scaffold"
	"niceshoply-plugin-kit/internal/testrunner"
)

// Version 是 CLI 版本号；与 MCP serverInfo.version 共用 buildinfo.Version。
const Version = buildinfo.Version

// stdin 是 mcp 子命令的输入流；测试可替换，生产环境为 os.Stdin。
var stdin io.Reader = os.Stdin

func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stdout)
		return 2
	}
	if args[0] == "--help" || args[0] == "-h" || args[0] == "help" {
		usage(stdout)
		return 0
	}
	if args[0] == "--version" || args[0] == "version" {
		fmt.Fprintln(stdout, Version)
		return 0
	}
	var err error
	switch args[0] {
	case "create":
		err = runCreate(args[1:], stdout, stderr)
	case "validate":
		err = runValidate(args[1:], stdout, stderr)
	case "test":
		err = runTest(args[1:], stdout, stderr)
	case "package":
		err = runPackage(args[1:], stdout, stderr)
	case "keygen":
		err = runKeygen(args[1:], stdout, stderr)
	case "sign":
		err = runSign(args[1:], stdout, stderr)
	case "verify":
		err = runVerify(args[1:], stdout, stderr)
	case "publish":
		err = runPublish(args[1:], stdout, stderr)
	case "dev":
		err = runDev(args[1:], stdout, stderr)
	case "mcp":
		err = runMCP(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
	if err != nil {
		fmt.Fprintln(stderr, "error:", err)
		return 1
	}
	return 0
}

func runCreate(args []string, stdout, stderr io.Writer) error {
	if len(args) < 2 {
		return fmt.Errorf("usage: create <template> <targetDir> [--id ID] [--name NAME] [--vendor VENDOR]")
	}
	flags := newFlags("create", stderr)
	id := flags.String("id", "", "reverse-domain plugin ID")
	name := flags.String("name", "", "display name")
	vendor := flags.String("vendor", "", "vendor")
	if err := flags.Parse(args[2:]); err != nil {
		return err
	}
	if err := scaffold.Create(args[0], args[1], scaffold.Options{ID: *id, Name: *name, Vendor: *vendor}); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "created %s extension at %s\n", args[0], args[1])
	return nil
}

func runValidate(args []string, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: validate <dir> [--json]")
	}
	flags := newFlags("validate", stderr)
	jsonOutput := flags.Bool("json", false, "structured JSON report")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	report := manifest.NewValidator().ValidateDir(args[0])
	if *jsonOutput {
		return writeReport(stdout, report)
	}
	if report.Valid {
		fmt.Fprintln(stdout, "plugin.json is valid")
		return nil
	}
	for _, issue := range report.Errors {
		fmt.Fprintf(stdout, "%s: %s\n", issue.Path, issue.Message)
	}
	return fmt.Errorf("validation failed with %d error(s)", len(report.Errors))
}

func runTest(args []string, stdout, stderr io.Writer) error {
	if len(args) != 1 {
		return fmt.Errorf("usage: test <dir>")
	}
	_ = stderr
	report := testrunner.Run(args[0])
	for _, result := range report.Results {
		status := "PASS"
		if !result.Passed {
			status = "FAIL"
		}
		fmt.Fprintf(stdout, "%s %s %s\n", status, result.Name, result.Message)
	}
	if !report.Valid {
		return fmt.Errorf("extension self-test failed")
	}
	return nil
}

func runPackage(args []string, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: package <dir> [--out DIR]")
	}
	flags := newFlags("package", stderr)
	out := flags.String("out", "", "output directory (default <dir>/dist)")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	result, err := artifact.Package(args[0], *out)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "artifact: %s\nmanifest: %s\nchecksum: %s\n", result.ArtifactPath, result.ManifestPath, result.Metadata.Checksum)
	return nil
}

func runKeygen(args []string, stdout, stderr io.Writer) error {
	flags := newFlags("keygen", stderr)
	out := flags.String("out", "niceshoply-plugin", "key output prefix")
	if err := flags.Parse(args); err != nil {
		return err
	}
	private, public, err := artifact.Keygen(*out)
	if err != nil {
		return err
	}
	fmt.Fprintf(stdout, "private key: %s\npublic key: %s\n", private, public)
	return nil
}

func runSign(args []string, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: sign <artifact> --key <keyFile>")
	}
	flags := newFlags("sign", stderr)
	key := flags.String("key", "", "Ed25519 PKCS#8 private key")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	path, err := artifact.Sign(args[0], *key)
	if err != nil {
		return err
	}
	fmt.Fprintln(stdout, path)
	return nil
}

func runVerify(args []string, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: verify <artifact> --pub <pubKeyFile>")
	}
	flags := newFlags("verify", stderr)
	key := flags.String("pub", "", "Ed25519 PKIX public key")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if err := artifact.Verify(args[0], *key); err != nil {
		return err
	}
	fmt.Fprintln(stdout, "checksum and Ed25519 signature are valid")
	return nil
}

func runPublish(args []string, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: publish <artifact> --registry <dir>")
	}
	flags := newFlags("publish", stderr)
	registry := flags.String("registry", "", "local registry directory")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *registry == "" {
		return fmt.Errorf("--registry is required")
	}
	if err := artifact.Publish(args[0], *registry); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "published to local registry %s\n", *registry)
	return nil
}

func runDev(args []string, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: dev <dir> [--port PORT] [--tunnel]")
	}
	flags := newFlags("dev", stderr)
	port := flags.Int("port", 8787, "loopback HTTP port")
	tunnel := flags.Bool("tunnel", false, "public tunnel (not implemented)")
	if err := flags.Parse(args[1:]); err != nil {
		return err
	}
	if *tunnel {
		return fmt.Errorf("未配置隧道（REQ-PKIT-009 未实现）")
	}
	report := manifest.NewValidator().ValidateDir(args[0])
	if !report.Valid {
		return fmt.Errorf("manifest validation failed: %+v", report.Errors)
	}
	m, _, err := manifest.ReadFile(args[0])
	if err != nil {
		return err
	}
	address := "127.0.0.1:" + strconv.Itoa(*port)
	fmt.Fprintf(stdout, "Mock host for %s listening at http://%s\n", m.ID, address)
	server := &http.Server{Addr: address, Handler: mockhost.New(m).Handler(), ReadHeaderTimeout: 5 * time.Second}
	return server.ListenAndServe()
}

func runMCP(args []string, stdout, stderr io.Writer) error {
	_ = stderr
	if len(args) > 0 {
		if args[0] == "--help" || args[0] == "-h" {
			fmt.Fprintln(stdout, "usage: mcp\n\n启动 stdio MCP 服务：stdin 每行一条 JSON-RPC 2.0 消息，stdout 每行一条响应，日志写 stderr。")
			return nil
		}
		return fmt.Errorf("usage: mcp（不接受参数）")
	}
	return mcp.Serve(stdin, stdout, stderr)
}

func writeReport(writer io.Writer, value any) error {
	encoder := json.NewEncoder(writer)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(value); err != nil {
		return err
	}
	if report, ok := value.(manifest.Report); ok && !report.Valid {
		return fmt.Errorf("validation failed with %d error(s)", len(report.Errors))
	}
	return nil
}

func newFlags(name string, output io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(output)
	return flags
}

func usage(writer io.Writer) {
	fmt.Fprintln(writer, `niceshoply-plugin-kit 0.1.0

Usage:
  create <template> <targetDir> [--id ID] [--name NAME] [--vendor VENDOR]
  validate <dir> [--json]
  test <dir>
  package <dir> [--out DIR]
  keygen [--out PREFIX]
  sign <artifact> --key <keyFile>
  verify <artifact> --pub <pubKeyFile>
  publish <artifact> --registry <dir>
  dev <dir> [--port PORT] [--tunnel]
  mcp

Templates: `+strings.Join(scaffold.Names, ", ")+`

dev --tunnel: 未配置隧道（REQ-PKIT-009 未实现）
mcp: 启动 stdio MCP 服务（逐行 JSON-RPC 2.0；9 个工具、2 个资源；日志只写 stderr）`)
}
