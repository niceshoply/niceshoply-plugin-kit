// Package mcp 实现 niceshoply-plugin-kit 的本地 stdio MCP（Model Context Protocol）服务。
//
// 传输：逐行 JSON-RPC 2.0——stdin 每行一条消息，stdout 每行一条响应，日志只写 stderr，
// 绝不向 stdout 写任何非 JSON 内容。无鉴权、无网络监听。
// 契约：niceshoply-shared/contracts/mcp/niceshoply-plugin-kit-mcp-v1.yaml（RFC-2027-012 §4.2.4）。
// 本地写工具在开发者工作区内操作，不要求 confirm 参数（契约明确豁免），以 annotations.readOnlyHint=false 标注。
package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"niceshoply-plugin-kit/internal/buildinfo"
)

const (
	// JSONRPCVersion JSON-RPC 2.0 固定版本串。
	JSONRPCVersion = "2.0"
	// DefaultProtocolVersion 客户端未请求或请求了不受支持的协议版本时返回的服务端最新版本。
	DefaultProtocolVersion = "2025-11-25"
	// ServerName MCP serverInfo.name。
	ServerName = "niceshoply-plugin-kit"

	// JSON-RPC 2.0 标准错误码。
	CodeParseError     = -32700
	CodeInvalidRequest = -32600
	CodeMethodNotFound = -32601
	CodeInvalidParams  = -32602
	CodeInternalError  = -32603

	// 工具业务错误码（作为 isError: true 的工具结果返回）。
	ErrCodeValidationFailed = "VALIDATION_FAILED"
	ErrCodeNotFound         = "NOT_FOUND"
	ErrCodeInternal         = "INTERNAL_ERROR"
)

// SupportedProtocolVersions 是服务端支持的 MCP 协议版本（与契约 server.protocolVersions 一致）。
var SupportedProtocolVersions = []string{"2025-03-26", "2025-06-18", "2025-11-25"}

const serverInstructions = "NiceShoply Plugin Kit 本地 stdio MCP 服务：供 AI 编程代理在开发者工作区内创建、校验、自测、打包、签名、验签并发布 NiceShoply 扩展（remote / sidecar / wasm 三层）。" +
	"推荐流程：list_templates → create_plugin → validate_plugin → test_plugin → package_plugin → keygen → sign_artifact → verify_artifact → publish_artifact。" +
	"所有工具只操作本地文件、不联网；本地写工具不要求 confirm 参数。可通过 resources 读取 plugin-kit://spec/manifest-schema 与 plugin-kit://docs/usage。"

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Server 是逐行 JSON-RPC 2.0 的 stdio MCP 服务。
type Server struct {
	in     io.Reader
	out    io.Writer
	errOut io.Writer
}

// NewServer 创建 MCP 服务实例。
func NewServer(in io.Reader, out, errOut io.Writer) *Server {
	return &Server{in: in, out: out, errOut: errOut}
}

// Serve 在 stdio 上提供 MCP 服务，直到输入流结束（EOF）。日志只写 errOut，绝不写 out。
func Serve(in io.Reader, out, errOut io.Writer) error {
	return NewServer(in, out, errOut).Serve()
}

// Serve 逐行读取 stdin 消息并输出响应；空行与通知不产生输出。
func (s *Server) Serve() error {
	reader := bufio.NewReader(s.in)
	for {
		line, readErr := reader.ReadString('\n')
		if len(line) > 0 {
			if response := s.handleMessage([]byte(line)); len(response) > 0 {
				if _, err := s.out.Write(response); err != nil {
					return err
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				return nil
			}
			return readErr
		}
	}
}

// logf 只向 stderr 写诊断日志。
func (s *Server) logf(format string, args ...any) {
	if s.errOut == nil {
		return
	}
	fmt.Fprintf(s.errOut, "mcp: "+format+"\n", args...)
}

// handleMessage 处理一行 JSON-RPC 2.0 消息；返回响应字节（含末尾换行），通知或空行返回 nil。
func (s *Server) handleMessage(line []byte) []byte {
	trimmed := bytes.TrimSpace(line)
	if len(trimmed) == 0 {
		return nil
	}
	if trimmed[0] == '[' {
		// 契约：批量请求（JSON 数组）统一返回 -32600。
		return s.encode(errResponse(nil, CodeInvalidRequest, "不支持批量请求"))
	}
	if !json.Valid(trimmed) {
		return s.encode(errResponse(nil, CodeParseError, "JSON 解析失败"))
	}
	if trimmed[0] != '{' {
		// 合法 JSON 但不是对象（如字符串、数字、null）：非法请求。
		return s.encode(errResponse(nil, CodeInvalidRequest, "非法 JSON-RPC 2.0 请求"))
	}
	var req rpcRequest
	if err := json.Unmarshal(trimmed, &req); err != nil {
		return s.encode(errResponse(nil, CodeInvalidRequest, "非法 JSON-RPC 2.0 请求"))
	}
	if req.JSONRPC != JSONRPCVersion || req.Method == "" {
		return s.encode(errResponse(req.ID, CodeInvalidRequest, "非法 JSON-RPC 2.0 请求"))
	}
	if len(req.ID) == 0 {
		// 无 id：通知（含 notifications/*），不输出任何响应。
		return nil
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		// 带 id 的 notifications/* 属于非标准用法；返回空结果避免客户端悬挂。
		return s.encode(okResponse(req.ID, map[string]any{}))
	}
	return s.encode(s.dispatch(req))
}

func (s *Server) encode(resp rpcResponse) []byte {
	data, err := json.Marshal(resp)
	if err != nil {
		s.logf("编码响应失败: %v", err)
		return []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"内部错误"}}` + "\n")
	}
	return append(data, '\n')
}

func okResponse(id json.RawMessage, result any) rpcResponse {
	return rpcResponse{JSONRPC: JSONRPCVersion, ID: id, Result: result}
}

func errResponse(id json.RawMessage, code int, message string) rpcResponse {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return rpcResponse{JSONRPC: JSONRPCVersion, ID: id, Error: &rpcError{Code: code, Message: message}}
}

func (s *Server) dispatch(req rpcRequest) (resp rpcResponse) {
	defer func() {
		if r := recover(); r != nil {
			s.logf("处理 %s 时发生内部错误: %v", req.Method, r)
			resp = errResponse(req.ID, CodeInternalError, "内部错误")
		}
	}()
	switch req.Method {
	case "initialize":
		return okResponse(req.ID, initializeResult(req.Params))
	case "ping":
		return okResponse(req.ID, map[string]any{})
	case "tools/list":
		return okResponse(req.ID, map[string]any{"tools": toolDefinitions()})
	case "tools/call":
		return s.handleToolsCall(req)
	case "resources/list":
		return okResponse(req.ID, map[string]any{"resources": resourceDefinitions()})
	case "resources/read":
		return s.handleResourcesRead(req)
	default:
		return errResponse(req.ID, CodeMethodNotFound, "未知方法: "+req.Method)
	}
}

// initializeResult 按契约协商协议版本并声明服务端能力。
// initialize 参数允许携带标准 MCP 字段（clientInfo/capabilities 等），此处只读取 protocolVersion。
func initializeResult(params json.RawMessage) map[string]any {
	requested := ""
	if trimmed := bytes.TrimSpace(params); len(trimmed) > 0 {
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		if err := json.Unmarshal(trimmed, &p); err == nil {
			requested = p.ProtocolVersion
		}
	}
	return map[string]any{
		"protocolVersion": negotiateProtocolVersion(requested),
		"capabilities": map[string]any{
			"tools":     map[string]any{"listChanged": false},
			"resources": map[string]any{"subscribe": false, "listChanged": false},
		},
		"serverInfo": map[string]any{
			"name":    ServerName,
			"version": buildinfo.Version,
		},
		"instructions": serverInstructions,
	}
}

// negotiateProtocolVersion 回显受支持的客户端请求版本；缺失或不受支持时返回 2025-11-25。
func negotiateProtocolVersion(requested string) string {
	for _, version := range SupportedProtocolVersions {
		if requested == version {
			return version
		}
	}
	return DefaultProtocolVersion
}
