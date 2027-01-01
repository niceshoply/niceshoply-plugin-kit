// spec: UC-PKIT-010
package mcp

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"niceshoply-plugin-kit/internal/manifest"
	"niceshoply-plugin-kit/internal/scaffold"
)

func newTestServer() (*Server, *bytes.Buffer, *bytes.Buffer) {
	var out, errOut bytes.Buffer
	return NewServer(strings.NewReader(""), &out, &errOut), &out, &errOut
}

// call 直接处理一行请求并解析响应；通知或空行返回 nil。
func call(t *testing.T, server *Server, request string) map[string]any {
	t.Helper()
	raw := server.handleMessage([]byte(request))
	if len(raw) == 0 {
		return nil
	}
	if !strings.HasSuffix(string(raw), "\n") {
		t.Fatalf("响应必须以换行结尾: %q", raw)
	}
	var resp map[string]any
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatalf("响应不是合法 JSON: %v (%s)", err, raw)
	}
	return resp
}

func requestJSON(id any, method string, params any) string {
	payload := map[string]any{"jsonrpc": "2.0", "id": id, "method": method}
	if params != nil {
		payload["params"] = params
	}
	data, _ := json.Marshal(payload)
	return string(data)
}

func toolCall(t *testing.T, server *Server, name string, args any) map[string]any {
	t.Helper()
	return call(t, server, requestJSON(1, "tools/call", map[string]any{"name": name, "arguments": args}))
}

// toolResultOf 提取 tools/call 结果信封，返回 isError 标记与 text 内的 JSON。
func toolResultOf(t *testing.T, resp map[string]any) (bool, map[string]any) {
	t.Helper()
	if errObj, has := resp["error"]; has {
		t.Fatalf("期望工具结果，得到 JSON-RPC 错误: %v", errObj)
	}
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("响应缺少 result 对象: %v", resp)
	}
	content, ok := result["content"].([]any)
	if !ok || len(content) != 1 {
		t.Fatalf("result.content 必须恰有一项: %v", result["content"])
	}
	item, ok := content[0].(map[string]any)
	if !ok || item["type"] != "text" {
		t.Fatalf("content[0] 必须是 text 类型: %v", content[0])
	}
	text, ok := item["text"].(string)
	if !ok {
		t.Fatalf("content[0].text 必须是字符串: %v", item["text"])
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(text), &payload); err != nil {
		t.Fatalf("text 不是合法 JSON: %v (%s)", err, text)
	}
	isError := false
	if rawIsError, has := result["isError"]; has {
		flag, ok := rawIsError.(bool)
		if !ok || !flag {
			t.Fatalf("isError 只允许为 true 或省略: %v", rawIsError)
		}
		isError = true
	}
	return isError, payload
}

func rpcErrorCode(t *testing.T, resp map[string]any) int {
	t.Helper()
	errObj, ok := resp["error"].(map[string]any)
	if !ok {
		t.Fatalf("期望 JSON-RPC error，得到: %v", resp)
	}
	code, ok := errObj["code"].(float64)
	if !ok {
		t.Fatalf("error.code 不是数字: %v", errObj)
	}
	if message, _ := errObj["message"].(string); message == "" {
		t.Fatalf("error.message 不能为空: %v", errObj)
	}
	return int(code)
}

func errorCodeOf(t *testing.T, payload map[string]any) (string, string) {
	t.Helper()
	errObj, ok := payload["error"].(map[string]any)
	if !ok {
		t.Fatalf("期望工具错误信封 {error:{code,message}}，得到: %v", payload)
	}
	code, _ := errObj["code"].(string)
	message, _ := errObj["message"].(string)
	if code == "" || message == "" {
		t.Fatalf("工具错误必须包含 code 与 message: %v", errObj)
	}
	return code, message
}

func assertToolError(t *testing.T, resp map[string]any, wantCode string) {
	t.Helper()
	isError, payload := toolResultOf(t, resp)
	if !isError {
		t.Fatalf("期望 isError: true，得到: %v", payload)
	}
	code, _ := errorCodeOf(t, payload)
	if code != wantCode {
		t.Fatalf("错误码 = %q，期望 %q（%v）", code, wantCode, payload)
	}
}

func TestInitializeProtocolNegotiation(t *testing.T) {
	server, _, _ := newTestServer()
	cases := []struct {
		name   string
		params string
		want   string
	}{
		{"回显 2025-03-26", `{"protocolVersion":"2025-03-26","clientInfo":{"name":"agent","version":"1.0"}}`, "2025-03-26"},
		{"回显 2025-06-18", `{"protocolVersion":"2025-06-18"}`, "2025-06-18"},
		{"回显 2025-11-25", `{"protocolVersion":"2025-11-25"}`, "2025-11-25"},
		{"缺失 protocolVersion 回退默认", `{"clientInfo":{"name":"agent","version":"1.0"}}`, DefaultProtocolVersion},
		{"不受支持版本回退默认", `{"protocolVersion":"2024-01-01"}`, DefaultProtocolVersion},
		{"空 protocolVersion 回退默认", `{"protocolVersion":""}`, DefaultProtocolVersion},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := call(t, server, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":`+tc.params+`}`)
			if resp["jsonrpc"] != "2.0" || resp["id"] != float64(1) {
				t.Fatalf("响应信封非法: %v", resp)
			}
			result, ok := resp["result"].(map[string]any)
			if !ok {
				t.Fatalf("initialize 缺少 result: %v", resp)
			}
			if result["protocolVersion"] != tc.want {
				t.Fatalf("protocolVersion = %v，期望 %s", result["protocolVersion"], tc.want)
			}
			capabilities := result["capabilities"].(map[string]any)
			tools := capabilities["tools"].(map[string]any)
			if tools["listChanged"] != false {
				t.Fatalf("capabilities.tools.listChanged 必须为 false: %v", tools)
			}
			resources := capabilities["resources"].(map[string]any)
			if resources["subscribe"] != false || resources["listChanged"] != false {
				t.Fatalf("capabilities.resources 非法: %v", resources)
			}
			serverInfo := result["serverInfo"].(map[string]any)
			if serverInfo["name"] != "niceshoply-plugin-kit" || serverInfo["version"] != "0.1.0" {
				t.Fatalf("serverInfo 非法: %v", serverInfo)
			}
			instructions, _ := result["instructions"].(string)
			if !strings.Contains(instructions, "plugin-kit") || !strings.Contains(instructions, "create_plugin") {
				t.Fatalf("instructions 未包含中文使用说明: %q", instructions)
			}
		})
	}
	// 缺失 params 时同样回退默认版本。
	resp := call(t, server, `{"jsonrpc":"2.0","id":2,"method":"initialize"}`)
	result := resp["result"].(map[string]any)
	if result["protocolVersion"] != DefaultProtocolVersion {
		t.Fatalf("缺失 params 时 protocolVersion = %v，期望 %s", result["protocolVersion"], DefaultProtocolVersion)
	}
}

const expectedToolsJSON = `[
  {
    "name": "list_templates",
    "title": "列出扩展模板",
    "description": "返回 create 可用的扩展模板名列表（remote / sidecar / wasm 三层）。",
    "annotations": {"title": "列出扩展模板", "readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
    "inputSchema": {"type": "object", "additionalProperties": false, "properties": {}}
  },
  {
    "name": "create_plugin",
    "title": "创建扩展脚手架",
    "description": "按模板在 target_dir 生成扩展目录（plugin.json、配置 Schema、示例代码、测试夹具）。",
    "annotations": {"title": "创建扩展脚手架", "readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": false},
    "inputSchema": {
      "type": "object",
      "additionalProperties": false,
      "properties": {
        "template": {"type": "string", "enum": ["admin-slot", "remote-notify", "remote-payment", "sidecar-payment", "wasm-fee"]},
        "target_dir": {"type": "string", "minLength": 1},
        "id": {"type": "string"},
        "name": {"type": "string"},
        "vendor": {"type": "string"}
      },
      "required": ["template", "target_dir"]
    }
  },
  {
    "name": "validate_plugin",
    "title": "校验扩展 Manifest",
    "description": "校验目录内 plugin.json 与 Manifest 规则，返回结构化报告 {valid, errors[], warnings[]}。",
    "annotations": {"title": "校验扩展 Manifest", "readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
    "inputSchema": {"type": "object", "additionalProperties": false, "properties": {"dir": {"type": "string", "minLength": 1}}, "required": ["dir"]}
  },
  {
    "name": "test_plugin",
    "title": "运行扩展自测",
    "description": "运行扩展目录内的测试场景（Mock 宿主/夹具），返回逐项 PASS/FAIL 报告。",
    "annotations": {"title": "运行扩展自测", "readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
    "inputSchema": {"type": "object", "additionalProperties": false, "properties": {"dir": {"type": "string", "minLength": 1}}, "required": ["dir"]}
  },
  {
    "name": "package_plugin",
    "title": "打包扩展制品",
    "description": "生成标准制品（.zip + manifest.json + checksum），默认输出到 <dir>/dist。",
    "annotations": {"title": "打包扩展制品", "readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": false},
    "inputSchema": {"type": "object", "additionalProperties": false, "properties": {"dir": {"type": "string", "minLength": 1}, "out": {"type": "string"}}, "required": ["dir"]}
  },
  {
    "name": "sign_artifact",
    "title": "签名扩展制品",
    "description": "用 Ed25519 PKCS#8 私钥为制品生成分离式签名（.sig）。",
    "annotations": {"title": "签名扩展制品", "readOnlyHint": false, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
    "inputSchema": {"type": "object", "additionalProperties": false, "properties": {"artifact": {"type": "string", "minLength": 1}, "key": {"type": "string", "minLength": 1}}, "required": ["artifact", "key"]}
  },
  {
    "name": "verify_artifact",
    "title": "验证扩展制品",
    "description": "校验制品 checksum 与 Ed25519 签名（Ed25519 PKIX 公钥）。",
    "annotations": {"title": "验证扩展制品", "readOnlyHint": true, "destructiveHint": false, "idempotentHint": true, "openWorldHint": false},
    "inputSchema": {"type": "object", "additionalProperties": false, "properties": {"artifact": {"type": "string", "minLength": 1}, "pub": {"type": "string", "minLength": 1}}, "required": ["artifact", "pub"]}
  },
  {
    "name": "publish_artifact",
    "title": "发布到本地 Registry",
    "description": "将制品发布到本地目录型 Registry（不联网）。",
    "annotations": {"title": "发布到本地 Registry", "readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": false},
    "inputSchema": {"type": "object", "additionalProperties": false, "properties": {"artifact": {"type": "string", "minLength": 1}, "registry": {"type": "string", "minLength": 1}}, "required": ["artifact", "registry"]}
  },
  {
    "name": "keygen",
    "title": "生成 Ed25519 密钥对",
    "description": "生成扩展签名用 Ed25519 密钥对文件（默认前缀 niceshoply-plugin）。",
    "annotations": {"title": "生成 Ed25519 密钥对", "readOnlyHint": false, "destructiveHint": false, "idempotentHint": false, "openWorldHint": false},
    "inputSchema": {"type": "object", "additionalProperties": false, "properties": {"out_prefix": {"type": "string", "minLength": 1}}}
  }
]`

func TestToolsListMatchesContract(t *testing.T) {
	server, _, _ := newTestServer()
	resp := call(t, server, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("tools/list 缺少 result: %v", resp)
	}
	var expected any
	if err := json.Unmarshal([]byte(expectedToolsJSON), &expected); err != nil {
		t.Fatalf("期望工具定义 JSON 非法: %v", err)
	}
	if !reflect.DeepEqual(result["tools"], expected) {
		t.Fatalf("tools/list 与契约不一致\nactual=%#v\nexpected=%#v", result["tools"], expected)
	}

	tools, ok := result["tools"].([]any)
	if !ok || len(tools) != 9 {
		t.Fatalf("tools/list 必须返回 9 个工具，实际 %d", len(tools))
	}
	wantNames := []string{
		"list_templates", "create_plugin", "validate_plugin", "test_plugin", "package_plugin",
		"sign_artifact", "verify_artifact", "publish_artifact", "keygen",
	}
	readOnlyTools := map[string]bool{
		"list_templates": true, "validate_plugin": true, "test_plugin": true, "verify_artifact": true,
	}
	for i, raw := range tools {
		tool := raw.(map[string]any)
		name := tool["name"].(string)
		if name != wantNames[i] {
			t.Fatalf("第 %d 个工具 = %s，期望 %s", i, name, wantNames[i])
		}
		schema := tool["inputSchema"].(map[string]any)
		if schema["type"] != "object" {
			t.Fatalf("%s inputSchema.type 必须为 object: %v", name, schema["type"])
		}
		if schema["additionalProperties"] != false {
			t.Fatalf("%s inputSchema.additionalProperties 必须为 false", name)
		}
		properties, ok := schema["properties"].(map[string]any)
		if !ok {
			t.Fatalf("%s inputSchema.properties 必须是对象", name)
		}
		if _, hasConfirm := properties["confirm"]; hasConfirm {
			t.Fatalf("本地 stdio 工具 %s 不应包含 confirm 参数", name)
		}
		if required, ok := schema["required"].([]any); ok {
			for _, field := range required {
				if field == "confirm" {
					t.Fatalf("本地 stdio 工具 %s 不应要求 confirm", name)
				}
			}
		}
		annotations := tool["annotations"].(map[string]any)
		for _, key := range []string{"title", "readOnlyHint", "destructiveHint", "idempotentHint", "openWorldHint"} {
			if _, ok := annotations[key]; !ok {
				t.Fatalf("%s annotations 缺少 %s", name, key)
			}
		}
		if annotations["title"] != tool["title"] {
			t.Fatalf("%s annotations.title 与 title 不一致", name)
		}
		if annotations["destructiveHint"] != false || annotations["openWorldHint"] != false {
			t.Fatalf("%s 不得为破坏性或开放世界工具: %v", name, annotations)
		}
		readOnly := annotations["readOnlyHint"].(bool)
		if readOnly != readOnlyTools[name] {
			t.Fatalf("%s readOnlyHint = %v，期望 %v", name, readOnly, readOnlyTools[name])
		}
		if readOnly && annotations["idempotentHint"] != true {
			t.Fatalf("只读工具 %s 必须 idempotentHint=true", name)
		}
	}
}

func TestToolsCallListTemplates(t *testing.T) {
	server, _, _ := newTestServer()
	resp := toolCall(t, server, "list_templates", map[string]any{})
	isError, payload := toolResultOf(t, resp)
	if isError {
		t.Fatalf("list_templates 不应失败: %v", payload)
	}
	rawTemplates, ok := payload["templates"].([]any)
	if !ok {
		t.Fatalf("list_templates 结果缺少 templates 数组: %v", payload)
	}
	got := make([]string, 0, len(rawTemplates))
	for _, item := range rawTemplates {
		got = append(got, item.(string))
	}
	if !reflect.DeepEqual(got, scaffold.Names) {
		t.Fatalf("templates = %v，期望 %v", got, scaffold.Names)
	}

	// 省略 arguments 也视为空对象。
	resp = call(t, server, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"list_templates"}}`)
	isError, payload = toolResultOf(t, resp)
	if isError {
		t.Fatalf("省略 arguments 时 list_templates 不应失败: %v", payload)
	}
}

func TestToolsCallWorkflowCreateValidateTestPackage(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "my-notify")
	out := filepath.Join(root, "dist")
	server, _, _ := newTestServer()

	resp := toolCall(t, server, "create_plugin", map[string]any{
		"template": "remote-notify", "target_dir": target, "id": "com.example.mcp-notify",
	})
	isError, payload := toolResultOf(t, resp)
	if isError {
		t.Fatalf("create_plugin 失败: %v", payload)
	}
	if payload["template"] != "remote-notify" || payload["dir"] != target || payload["id"] != "com.example.mcp-notify" {
		t.Fatalf("create_plugin 结果非法: %v", payload)
	}
	if _, err := os.Stat(filepath.Join(target, "plugin.json")); err != nil {
		t.Fatalf("create_plugin 未生成 plugin.json: %v", err)
	}

	resp = toolCall(t, server, "validate_plugin", map[string]any{"dir": target})
	isError, payload = toolResultOf(t, resp)
	if isError {
		t.Fatalf("validate_plugin 失败: %v", payload)
	}
	if payload["valid"] != true {
		t.Fatalf("validate_plugin valid 应为 true: %v", payload)
	}
	if errs, ok := payload["errors"].([]any); !ok || len(errs) != 0 {
		t.Fatalf("validate_plugin errors 应为空数组: %v", payload["errors"])
	}
	if warnings, ok := payload["warnings"].([]any); !ok || len(warnings) != 0 {
		t.Fatalf("validate_plugin warnings 应为空数组: %v", payload["warnings"])
	}

	resp = toolCall(t, server, "test_plugin", map[string]any{"dir": target})
	isError, payload = toolResultOf(t, resp)
	if isError {
		t.Fatalf("test_plugin 失败: %v", payload)
	}
	if payload["valid"] != true {
		t.Fatalf("test_plugin valid 应为 true: %v", payload)
	}
	if results, ok := payload["results"].([]any); !ok || len(results) == 0 {
		t.Fatalf("test_plugin results 应为非空数组: %v", payload["results"])
	}

	resp = toolCall(t, server, "package_plugin", map[string]any{"dir": target, "out": out})
	isError, payload = toolResultOf(t, resp)
	if isError {
		t.Fatalf("package_plugin 失败: %v", payload)
	}
	wantArtifact := filepath.Join(out, "com.example.mcp-notify-1.0.0.zip")
	if payload["artifact"] != wantArtifact {
		t.Fatalf("artifact = %v，期望 %s", payload["artifact"], wantArtifact)
	}
	if payload["manifest"] != filepath.Join(out, "com.example.mcp-notify-1.0.0.manifest.json") {
		t.Fatalf("manifest 路径非法: %v", payload["manifest"])
	}
	checksum, _ := payload["checksum"].(string)
	if !strings.HasPrefix(checksum, "sha256:") {
		t.Fatalf("checksum 格式非法: %q", checksum)
	}
	if payload["id"] != "com.example.mcp-notify" || payload["version"] != "1.0.0" || payload["runtime"] != "remote" {
		t.Fatalf("package_plugin 元数据非法: %v", payload)
	}
	if _, err := os.Stat(wantArtifact); err != nil {
		t.Fatalf("制品文件不存在: %v", err)
	}
}

func TestToolsCallSignVerifyPublishKeygen(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "my-notify")
	out := filepath.Join(root, "dist")
	keyPrefix := filepath.Join(root, "release")
	registry := filepath.Join(root, "registry")
	server, _, _ := newTestServer()

	resp := toolCall(t, server, "create_plugin", map[string]any{"template": "remote-notify", "target_dir": target})
	if isError, payload := toolResultOf(t, resp); isError {
		t.Fatalf("create_plugin 失败: %v", payload)
	}
	resp = toolCall(t, server, "package_plugin", map[string]any{"dir": target, "out": out})
	isError, payload := toolResultOf(t, resp)
	if isError {
		t.Fatalf("package_plugin 失败: %v", payload)
	}
	artifactPath := payload["artifact"].(string)

	resp = toolCall(t, server, "keygen", map[string]any{"out_prefix": keyPrefix})
	isError, payload = toolResultOf(t, resp)
	if isError {
		t.Fatalf("keygen 失败: %v", payload)
	}
	if payload["private"] != keyPrefix+".key" || payload["public"] != keyPrefix+".pub" {
		t.Fatalf("keygen 路径非法: %v", payload)
	}
	if _, err := os.Stat(keyPrefix + ".key"); err != nil {
		t.Fatalf("私钥文件不存在: %v", err)
	}

	// 同一前缀再次生成应因文件已存在而失败（VALIDATION_FAILED）。
	resp = toolCall(t, server, "keygen", map[string]any{"out_prefix": keyPrefix})
	assertToolError(t, resp, ErrCodeValidationFailed)

	resp = toolCall(t, server, "sign_artifact", map[string]any{"artifact": artifactPath, "key": keyPrefix + ".key"})
	isError, payload = toolResultOf(t, resp)
	if isError {
		t.Fatalf("sign_artifact 失败: %v", payload)
	}
	if payload["signature"] != artifactPath+".sig" {
		t.Fatalf("sign_artifact 签名路径非法: %v", payload)
	}
	if _, err := os.Stat(artifactPath + ".sig"); err != nil {
		t.Fatalf("签名文件不存在: %v", err)
	}

	resp = toolCall(t, server, "verify_artifact", map[string]any{"artifact": artifactPath, "pub": keyPrefix + ".pub"})
	isError, payload = toolResultOf(t, resp)
	if isError {
		t.Fatalf("verify_artifact 失败: %v", payload)
	}
	if payload["valid"] != true {
		t.Fatalf("verify_artifact valid 应为 true: %v", payload)
	}

	resp = toolCall(t, server, "publish_artifact", map[string]any{"artifact": artifactPath, "registry": registry})
	isError, payload = toolResultOf(t, resp)
	if isError {
		t.Fatalf("publish_artifact 失败: %v", payload)
	}
	if payload["published"] != true || payload["registry"] != registry {
		t.Fatalf("publish_artifact 结果非法: %v", payload)
	}
	indexData, err := os.ReadFile(filepath.Join(registry, "index.json"))
	if err != nil {
		t.Fatalf("Registry 缺少 index.json: %v", err)
	}
	if !strings.Contains(string(indexData), "com.example.remote-notify") {
		t.Fatalf("Registry index 未记录插件: %s", indexData)
	}

	// 篡改制品的字节后验签必须失败。
	file, err := os.OpenFile(artifactPath, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := file.Write([]byte("tampered")); err != nil {
		t.Fatal(err)
	}
	_ = file.Close()
	resp = toolCall(t, server, "verify_artifact", map[string]any{"artifact": artifactPath, "pub": keyPrefix + ".pub"})
	assertToolError(t, resp, ErrCodeValidationFailed)
}

func TestToolsCallParamErrors(t *testing.T) {
	server, _, _ := newTestServer()
	cases := []struct {
		name    string
		request string
	}{
		{"未知工具", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"no_such_tool","arguments":{}}}`},
		{"tools/call 缺少 name", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"arguments":{}}}`},
		{"tools/call 缺少 params", `{"jsonrpc":"2.0","id":1,"method":"tools/call"}`},
		{"tools/call 未知字段", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_templates","arguments":{},"extra":1}}`},
		{"tools/call arguments 非对象", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_templates","arguments":[]}}`},
		{"tools/call name 类型错误", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":123,"arguments":{}}}`},
		{"list_templates 未知参数", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_templates","arguments":{"x":1}}}`},
		{"create_plugin 未知模板", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_plugin","arguments":{"template":"unknown","target_dir":"/tmp/x"}}}`},
		{"create_plugin 缺少 template", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_plugin","arguments":{"target_dir":"/tmp/x"}}}`},
		{"create_plugin 缺少 target_dir", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_plugin","arguments":{"template":"remote-notify"}}}`},
		{"create_plugin 空 target_dir", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_plugin","arguments":{"template":"remote-notify","target_dir":""}}}`},
		{"create_plugin confirm 字段被拒绝", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_plugin","arguments":{"template":"remote-notify","target_dir":"/tmp/x","confirm":true}}}`},
		{"create_plugin 类型错误", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_plugin","arguments":{"template":"remote-notify","target_dir":123}}}`},
		{"create_plugin null 必填", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_plugin","arguments":{"template":"remote-notify","target_dir":null}}}`},
		{"validate_plugin 缺少 dir", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"validate_plugin","arguments":{}}}`},
		{"validate_plugin 空 dir", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"validate_plugin","arguments":{"dir":""}}}`},
		{"validate_plugin 未知字段", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"validate_plugin","arguments":{"dir":"x","json":true}}}`},
		{"test_plugin 缺少 dir", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"test_plugin","arguments":{}}}`},
		{"package_plugin 缺少 dir", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"package_plugin","arguments":{}}}`},
		{"sign_artifact 缺少 key", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"sign_artifact","arguments":{"artifact":"a.zip"}}}`},
		{"verify_artifact 缺少 pub", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"verify_artifact","arguments":{"artifact":"a.zip"}}}`},
		{"publish_artifact 缺少 registry", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"publish_artifact","arguments":{"artifact":"a.zip"}}}`},
		{"keygen 空 out_prefix", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"keygen","arguments":{"out_prefix":""}}}`},
		{"keygen 未知字段", `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"keygen","arguments":{"out":"x"}}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := call(t, server, tc.request)
			if code := rpcErrorCode(t, resp); code != CodeInvalidParams {
				t.Fatalf("error.code = %d，期望 %d: %v", code, CodeInvalidParams, resp)
			}
		})
	}
}

func TestToolsCallBusinessErrors(t *testing.T) {
	root := t.TempDir()
	server, _, _ := newTestServer()

	// 目录不存在 → NOT_FOUND。
	missing := filepath.Join(root, "missing")
	for _, tool := range []string{"validate_plugin", "test_plugin", "package_plugin"} {
		resp := toolCall(t, server, tool, map[string]any{"dir": missing})
		assertToolError(t, resp, ErrCodeNotFound)
	}

	// 目录存在但缺少 plugin.json → NOT_FOUND。
	emptyDir := filepath.Join(root, "empty")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	resp := toolCall(t, server, "validate_plugin", map[string]any{"dir": emptyDir})
	assertToolError(t, resp, ErrCodeNotFound)

	// 非法 Manifest → VALIDATION_FAILED。
	invalidDir := filepath.Join(root, "invalid")
	if err := os.MkdirAll(invalidDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(invalidDir, "plugin.json"), []byte(`{"schemaVersion":"1"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	resp = toolCall(t, server, "validate_plugin", map[string]any{"dir": invalidDir})
	assertToolError(t, resp, ErrCodeValidationFailed)
	resp = toolCall(t, server, "test_plugin", map[string]any{"dir": invalidDir})
	assertToolError(t, resp, ErrCodeValidationFailed)
	resp = toolCall(t, server, "package_plugin", map[string]any{"dir": invalidDir})
	assertToolError(t, resp, ErrCodeValidationFailed)

	// 目标目录非空 / 非法插件 ID → VALIDATION_FAILED。
	target := filepath.Join(root, "existing")
	resp = toolCall(t, server, "create_plugin", map[string]any{"template": "remote-notify", "target_dir": target})
	if isError, payload := toolResultOf(t, resp); isError {
		t.Fatalf("首次 create_plugin 失败: %v", payload)
	}
	resp = toolCall(t, server, "create_plugin", map[string]any{"template": "remote-notify", "target_dir": target})
	assertToolError(t, resp, ErrCodeValidationFailed)
	resp = toolCall(t, server, "create_plugin", map[string]any{"template": "remote-notify", "target_dir": filepath.Join(root, "bad-id"), "id": "Invalid_ID"})
	assertToolError(t, resp, ErrCodeValidationFailed)

	// 文件不存在 → NOT_FOUND。
	resp = toolCall(t, server, "sign_artifact", map[string]any{"artifact": filepath.Join(root, "missing.zip"), "key": filepath.Join(root, "missing.key")})
	assertToolError(t, resp, ErrCodeNotFound)
	resp = toolCall(t, server, "verify_artifact", map[string]any{"artifact": filepath.Join(root, "missing.zip"), "pub": filepath.Join(root, "missing.pub")})
	assertToolError(t, resp, ErrCodeNotFound)
	resp = toolCall(t, server, "publish_artifact", map[string]any{"artifact": filepath.Join(root, "missing.zip"), "registry": filepath.Join(root, "registry")})
	assertToolError(t, resp, ErrCodeNotFound)
}

func TestJSONRPCErrorsAndNotifications(t *testing.T) {
	server, _, _ := newTestServer()

	// 未知方法 → -32601。
	resp := call(t, server, `{"jsonrpc":"2.0","id":7,"method":"unknown/method"}`)
	if code := rpcErrorCode(t, resp); code != CodeMethodNotFound {
		t.Fatalf("未知方法 error.code = %d，期望 %d", code, CodeMethodNotFound)
	}
	if resp["id"] != float64(7) {
		t.Fatalf("错误响应必须回显 id: %v", resp["id"])
	}

	// 批量数组 → -32600。
	resp = call(t, server, `[{"jsonrpc":"2.0","id":1,"method":"ping"}]`)
	if code := rpcErrorCode(t, resp); code != CodeInvalidRequest {
		t.Fatalf("批量请求 error.code = %d，期望 %d", code, CodeInvalidRequest)
	}
	if resp["id"] != nil {
		t.Fatalf("批量请求错误响应 id 必须为 null: %v", resp["id"])
	}

	// 解析失败 → -32700。
	resp = call(t, server, `{"jsonrpc":`)
	if code := rpcErrorCode(t, resp); code != CodeParseError {
		t.Fatalf("解析失败 error.code = %d，期望 %d", code, CodeParseError)
	}
	if resp["id"] != nil {
		t.Fatalf("解析失败错误响应 id 必须为 null: %v", resp["id"])
	}

	// 非 "2.0" / 缺 method / 非对象 → -32600。
	for _, request := range []string{
		`{"jsonrpc":"1.0","id":1,"method":"ping"}`,
		`{"id":1,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":1}`,
		`"hello"`,
		`123`,
	} {
		resp = call(t, server, request)
		if code := rpcErrorCode(t, resp); code != CodeInvalidRequest {
			t.Fatalf("非法请求 %s error.code = %d，期望 %d", request, code, CodeInvalidRequest)
		}
	}

	// ping → 空结果对象，字符串 id 原样回显。
	resp = call(t, server, `{"jsonrpc":"2.0","id":"abc","method":"ping"}`)
	if resp["id"] != "abc" {
		t.Fatalf("ping id 未回显: %v", resp["id"])
	}
	result, ok := resp["result"].(map[string]any)
	if !ok || len(result) != 0 {
		t.Fatalf("ping result 必须为 {}: %v", resp["result"])
	}

	// 通知（无 id）不输出任何响应。
	for _, notification := range []string{
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`,
		`{"jsonrpc":"2.0","method":"notifications/progress","params":{"progressToken":"t","progress":1}}`,
	} {
		if raw := server.handleMessage([]byte(notification)); len(raw) != 0 {
			t.Fatalf("通知 %s 不应产生输出，实际: %s", notification, raw)
		}
	}

	// 空白行不产生输出。
	if raw := server.handleMessage([]byte("   \r\n")); len(raw) != 0 {
		t.Fatalf("空白行不应产生输出: %q", raw)
	}
}

const expectedResourcesJSON = `[
  {
    "uri": "plugin-kit://spec/manifest-schema",
    "name": "manifest-schema",
    "title": "Plugin Manifest JSON Schema v1",
    "mimeType": "application/schema+json",
    "description": "扩展 Manifest v1 的 JSON Schema（internal/manifest/schema/plugin.schema.json）。"
  },
  {
    "uri": "plugin-kit://docs/usage",
    "name": "usage",
    "title": "Plugin Kit 使用说明",
    "mimeType": "text/markdown",
    "description": "工具与工作流说明（create → validate → test → package → sign → verify → publish）。"
  }
]`

func TestResourcesListAndRead(t *testing.T) {
	server, _, _ := newTestServer()

	resp := call(t, server, `{"jsonrpc":"2.0","id":1,"method":"resources/list"}`)
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("resources/list 缺少 result: %v", resp)
	}
	var expected any
	if err := json.Unmarshal([]byte(expectedResourcesJSON), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result["resources"], expected) {
		t.Fatalf("resources/list 与契约不一致\nactual=%#v\nexpected=%#v", result["resources"], expected)
	}

	// 读取 Manifest JSON Schema 资源。
	resp = call(t, server, requestJSON(2, "resources/read", map[string]any{"uri": ResourceManifestSchema}))
	contents := readContents(t, resp)
	if len(contents) != 1 {
		t.Fatalf("resources/read 必须返回 1 项内容: %v", contents)
	}
	schemaContent := contents[0]
	if schemaContent["uri"] != ResourceManifestSchema || schemaContent["mimeType"] != MimeManifestSchema {
		t.Fatalf("Schema 资源元数据非法: %v", schemaContent)
	}
	schemaText, _ := schemaContent["text"].(string)
	if schemaText != string(manifest.SchemaJSON()) {
		t.Fatalf("Schema 资源文本必须等于内嵌 plugin.schema.json")
	}
	if !json.Valid([]byte(schemaText)) || !strings.Contains(schemaText, "NiceShoply Plugin Manifest v1") {
		t.Fatalf("Schema 资源文本不是合法 Manifest Schema")
	}

	// 读取使用说明资源。
	resp = call(t, server, requestJSON(3, "resources/read", map[string]any{"uri": ResourceDocsUsage}))
	contents = readContents(t, resp)
	if len(contents) != 1 {
		t.Fatalf("resources/read 必须返回 1 项内容: %v", contents)
	}
	usageContent := contents[0]
	if usageContent["uri"] != ResourceDocsUsage || usageContent["mimeType"] != MimeMarkdown {
		t.Fatalf("usage 资源元数据非法: %v", usageContent)
	}
	usageText, _ := usageContent["text"].(string)
	for _, marker := range []string{
		"create → validate → test → package → sign → verify → publish",
		"create_plugin", "validate_plugin", "test_plugin", "package_plugin",
		"sign_artifact", "verify_artifact", "publish_artifact", "keygen", "list_templates",
	} {
		if !strings.Contains(usageText, marker) {
			t.Fatalf("usage 文档缺少 %q", marker)
		}
	}

	// 未知 URI / 缺 uri / 未知字段 → -32602。
	for _, params := range []string{
		`{"uri":"plugin-kit://does-not-exist"}`,
		`{}`,
		`{"uri":""}`,
		`{"uri":"plugin-kit://docs/usage","extra":true}`,
	} {
		resp = call(t, server, `{"jsonrpc":"2.0","id":4,"method":"resources/read","params":`+params+`}`)
		if code := rpcErrorCode(t, resp); code != CodeInvalidParams {
			t.Fatalf("resources/read %s error.code = %d，期望 %d", params, code, CodeInvalidParams)
		}
	}
}

func readContents(t *testing.T, resp map[string]any) []map[string]any {
	t.Helper()
	if errObj, has := resp["error"]; has {
		t.Fatalf("resources/read 返回 JSON-RPC 错误: %v", errObj)
	}
	result, ok := resp["result"].(map[string]any)
	if !ok {
		t.Fatalf("resources/read 缺少 result: %v", resp)
	}
	raw, ok := result["contents"].([]any)
	if !ok {
		t.Fatalf("resources/read contents 必须是数组: %v", result["contents"])
	}
	contents := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		contents = append(contents, item.(map[string]any))
	}
	return contents
}

func TestServeFramingOnlyJSONOnStdout(t *testing.T) {
	bigPad := strings.Repeat("x", 100*1024)
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		``,
		`not-json-line`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"list_templates","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":"big","method":"ping","params":{"pad":"` + bigPad + `"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"ping"}`, // 末尾无换行，验证 EOF 前最后一行仍被处理
	}, "\n")

	var out, errOut bytes.Buffer
	if err := Serve(strings.NewReader(input), &out, &errOut); err != nil {
		t.Fatalf("Serve 返回错误: %v", err)
	}
	if errOut.Len() != 0 {
		t.Fatalf("正常流程不应向 stderr 输出日志: %q", errOut.String())
	}
	if !strings.HasSuffix(out.String(), "\n") {
		t.Fatalf("stdout 必须以换行结尾")
	}
	lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
	if len(lines) != 6 {
		t.Fatalf("响应行数 = %d，期望 6（通知与空行无输出）:\n%s", len(lines), out.String())
	}
	wantIDs := []any{float64(1), float64(2), nil, float64(3), "big", float64(4)}
	for i, line := range lines {
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("stdout 第 %d 行不是合法 JSON: %v (%q)", i+1, err, line)
		}
		if msg["jsonrpc"] != "2.0" {
			t.Fatalf("stdout 第 %d 行 jsonrpc 非法: %v", i+1, msg["jsonrpc"])
		}
		if !reflect.DeepEqual(msg["id"], wantIDs[i]) {
			t.Fatalf("第 %d 行 id = %#v，期望 %#v", i+1, msg["id"], wantIDs[i])
		}
	}
	if code := rpcErrorCode(t, mustDecodeLine(t, lines[2])); code != CodeParseError {
		t.Fatalf("非法 JSON 行 error.code = %d，期望 %d", code, CodeParseError)
	}
}

func mustDecodeLine(t *testing.T, line string) map[string]any {
	t.Helper()
	var msg map[string]any
	if err := json.Unmarshal([]byte(line), &msg); err != nil {
		t.Fatalf("无法解析响应行: %v", err)
	}
	return msg
}
