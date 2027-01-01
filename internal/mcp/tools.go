package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"niceshoply-plugin-kit/internal/artifact"
	"niceshoply-plugin-kit/internal/manifest"
	"niceshoply-plugin-kit/internal/scaffold"
	"niceshoply-plugin-kit/internal/testrunner"
)

// 工具名（与契约 tools[].name 一致）。
const (
	ToolListTemplates   = "list_templates"
	ToolCreatePlugin    = "create_plugin"
	ToolValidatePlugin  = "validate_plugin"
	ToolTestPlugin      = "test_plugin"
	ToolPackagePlugin   = "package_plugin"
	ToolSignArtifact    = "sign_artifact"
	ToolVerifyArtifact  = "verify_artifact"
	ToolPublishArtifact = "publish_artifact"
	ToolKeygen          = "keygen"
)

type toolAnnotations struct {
	Title           string `json:"title"`
	ReadOnlyHint    bool   `json:"readOnlyHint"`
	DestructiveHint bool   `json:"destructiveHint"`
	IdempotentHint  bool   `json:"idempotentHint"`
	OpenWorldHint   bool   `json:"openWorldHint"`
}

type toolDefinition struct {
	Name        string          `json:"name"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Annotations toolAnnotations `json:"annotations"`
	InputSchema json.RawMessage `json:"inputSchema"`
}

type toolContent struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type toolResult struct {
	Content []toolContent `json:"content"`
	IsError bool          `json:"isError,omitempty"`
}

// toolDefinitions 返回与契约逐字对齐的 9 个工具定义。
// 本地 stdio 工具不要求 confirm 参数（契约豁免），因此 inputSchema 中不出现 confirm。
func toolDefinitions() []toolDefinition {
	return []toolDefinition{
		{
			Name:        ToolListTemplates,
			Title:       "列出扩展模板",
			Description: "返回 create 可用的扩展模板名列表（remote / sidecar / wasm 三层）。",
			Annotations: toolAnnotations{Title: "列出扩展模板", ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false},
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{}}`),
		},
		{
			Name:        ToolCreatePlugin,
			Title:       "创建扩展脚手架",
			Description: "按模板在 target_dir 生成扩展目录（plugin.json、配置 Schema、示例代码、测试夹具）。",
			Annotations: toolAnnotations{Title: "创建扩展脚手架", ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: false},
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"template":{"type":"string","enum":["admin-slot","remote-notify","remote-payment","sidecar-payment","wasm-fee"]},"target_dir":{"type":"string","minLength":1},"id":{"type":"string"},"name":{"type":"string"},"vendor":{"type":"string"}},"required":["template","target_dir"]}`),
		},
		{
			Name:        ToolValidatePlugin,
			Title:       "校验扩展 Manifest",
			Description: "校验目录内 plugin.json 与 Manifest 规则，返回结构化报告 {valid, errors[], warnings[]}。",
			Annotations: toolAnnotations{Title: "校验扩展 Manifest", ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false},
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"dir":{"type":"string","minLength":1}},"required":["dir"]}`),
		},
		{
			Name:        ToolTestPlugin,
			Title:       "运行扩展自测",
			Description: "运行扩展目录内的测试场景（Mock 宿主/夹具），返回逐项 PASS/FAIL 报告。",
			Annotations: toolAnnotations{Title: "运行扩展自测", ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false},
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"dir":{"type":"string","minLength":1}},"required":["dir"]}`),
		},
		{
			Name:        ToolPackagePlugin,
			Title:       "打包扩展制品",
			Description: "生成标准制品（.zip + manifest.json + checksum），默认输出到 <dir>/dist。",
			Annotations: toolAnnotations{Title: "打包扩展制品", ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: false},
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"dir":{"type":"string","minLength":1},"out":{"type":"string"}},"required":["dir"]}`),
		},
		{
			Name:        ToolSignArtifact,
			Title:       "签名扩展制品",
			Description: "用 Ed25519 PKCS#8 私钥为制品生成分离式签名（.sig）。",
			Annotations: toolAnnotations{Title: "签名扩展制品", ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false},
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"artifact":{"type":"string","minLength":1},"key":{"type":"string","minLength":1}},"required":["artifact","key"]}`),
		},
		{
			Name:        ToolVerifyArtifact,
			Title:       "验证扩展制品",
			Description: "校验制品 checksum 与 Ed25519 签名（Ed25519 PKIX 公钥）。",
			Annotations: toolAnnotations{Title: "验证扩展制品", ReadOnlyHint: true, DestructiveHint: false, IdempotentHint: true, OpenWorldHint: false},
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"artifact":{"type":"string","minLength":1},"pub":{"type":"string","minLength":1}},"required":["artifact","pub"]}`),
		},
		{
			Name:        ToolPublishArtifact,
			Title:       "发布到本地 Registry",
			Description: "将制品发布到本地目录型 Registry（不联网）。",
			Annotations: toolAnnotations{Title: "发布到本地 Registry", ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: false},
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"artifact":{"type":"string","minLength":1},"registry":{"type":"string","minLength":1}},"required":["artifact","registry"]}`),
		},
		{
			Name:        ToolKeygen,
			Title:       "生成 Ed25519 密钥对",
			Description: "生成扩展签名用 Ed25519 密钥对文件（默认前缀 niceshoply-plugin）。",
			Annotations: toolAnnotations{Title: "生成 Ed25519 密钥对", ReadOnlyHint: false, DestructiveHint: false, IdempotentHint: false, OpenWorldHint: false},
			InputSchema: json.RawMessage(`{"type":"object","additionalProperties":false,"properties":{"out_prefix":{"type":"string","minLength":1}}}`),
		},
	}
}

// decodeStrictObject 严格解码 JSON 对象：拒绝未知字段、类型错误与尾随内容。
func decodeStrictObject(raw []byte, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return errors.New("必须是 JSON 对象")
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return errors.New("JSON 值后存在多余内容")
	}
	return nil
}

// decodeArguments 严格解码工具 arguments；缺省或 null 视为空对象。
func decodeArguments(raw json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		trimmed = []byte("{}")
	}
	return decodeStrictObject(trimmed, dst)
}

func requiredArg(value *string, name string) (string, error) {
	if value == nil || *value == "" {
		return "", fmt.Errorf("缺少必填参数 %s（非空字符串）", name)
	}
	return *value, nil
}

func optionalArg(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func invalidParams(id json.RawMessage, message string) rpcResponse {
	return errResponse(id, CodeInvalidParams, message)
}

func (s *Server) toolSuccess(id json.RawMessage, value any) rpcResponse {
	text, err := json.Marshal(value)
	if err != nil {
		s.logf("序列化工具结果失败: %v", err)
		return errResponse(id, CodeInternalError, "内部错误")
	}
	return okResponse(id, toolResult{Content: []toolContent{{Type: "text", Text: string(text)}}})
}

func (s *Server) toolFailure(id json.RawMessage, code, message string) rpcResponse {
	text, err := json.Marshal(map[string]any{"error": map[string]any{"code": code, "message": message}})
	if err != nil {
		return errResponse(id, CodeInternalError, "内部错误")
	}
	return okResponse(id, toolResult{Content: []toolContent{{Type: "text", Text: string(text)}}, IsError: true})
}

func (s *Server) businessError(id json.RawMessage, err error) rpcResponse {
	code := classifyError(err)
	if code == ErrCodeInternal {
		s.logf("工具内部错误: %v", err)
	}
	return s.toolFailure(id, code, err.Error())
}

// classifyError 将既有包的错误映射为契约工具错误码：NOT_FOUND / VALIDATION_FAILED / INTERNAL_ERROR。
func classifyError(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return ErrCodeNotFound
	case errors.Is(err, fs.ErrExist):
		return ErrCodeValidationFailed
	}
	var pathErr *os.PathError
	if errors.As(err, &pathErr) {
		return ErrCodeInternal
	}
	return ErrCodeValidationFailed
}

func (s *Server) handleToolsCall(req rpcRequest) rpcResponse {
	var params struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := decodeStrictObject(req.Params, &params); err != nil || params.Name == "" {
		return invalidParams(req.ID, "tools/call 参数非法：需要 name（字符串）与 arguments（对象）")
	}
	switch params.Name {
	case ToolListTemplates:
		return s.callListTemplates(req.ID, params.Arguments)
	case ToolCreatePlugin:
		return s.callCreatePlugin(req.ID, params.Arguments)
	case ToolValidatePlugin:
		return s.callValidatePlugin(req.ID, params.Arguments)
	case ToolTestPlugin:
		return s.callTestPlugin(req.ID, params.Arguments)
	case ToolPackagePlugin:
		return s.callPackagePlugin(req.ID, params.Arguments)
	case ToolSignArtifact:
		return s.callSignArtifact(req.ID, params.Arguments)
	case ToolVerifyArtifact:
		return s.callVerifyArtifact(req.ID, params.Arguments)
	case ToolPublishArtifact:
		return s.callPublishArtifact(req.ID, params.Arguments)
	case ToolKeygen:
		return s.callKeygen(req.ID, params.Arguments)
	default:
		return invalidParams(req.ID, "未知工具: "+params.Name)
	}
}

// requirePluginDir 检查扩展目录与 plugin.json 是否存在；缺失时返回可映射为 NOT_FOUND 的错误。
func requirePluginDir(dir string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s 不是目录", dir)
	}
	if _, err := os.Stat(filepath.Join(dir, "plugin.json")); err != nil {
		return err
	}
	return nil
}

func summarizeIssues(issues []manifest.Issue) string {
	const limit = 5
	parts := make([]string, 0, limit)
	for i, issue := range issues {
		if i >= limit {
			parts = append(parts, fmt.Sprintf("……其余 %d 项", len(issues)-limit))
			break
		}
		parts = append(parts, issue.Path+": "+issue.Message)
	}
	if len(parts) == 0 {
		return "未知错误"
	}
	return strings.Join(parts, "；")
}

func summarizeTestResults(results []testrunner.Result) string {
	parts := make([]string, 0, len(results))
	for _, result := range results {
		if result.Passed {
			continue
		}
		item := result.Name + ": FAIL"
		if result.Message != "" {
			item += "（" + result.Message + "）"
		}
		parts = append(parts, item)
	}
	if len(parts) == 0 {
		return "存在失败项"
	}
	return strings.Join(parts, "；")
}

func (s *Server) callListTemplates(id json.RawMessage, args json.RawMessage) rpcResponse {
	var params struct{}
	if err := decodeArguments(args, &params); err != nil {
		return invalidParams(id, "list_templates 参数非法: "+err.Error())
	}
	templates := append([]string(nil), scaffold.Names...)
	return s.toolSuccess(id, map[string]any{"templates": templates})
}

type createPluginArgs struct {
	Template  *string `json:"template"`
	TargetDir *string `json:"target_dir"`
	ID        *string `json:"id"`
	Name      *string `json:"name"`
	Vendor    *string `json:"vendor"`
}

type createPluginOutput struct {
	Template string `json:"template"`
	Dir      string `json:"dir"`
	ID       string `json:"id"`
	Name     string `json:"name"`
	Vendor   string `json:"vendor"`
}

func (s *Server) callCreatePlugin(id json.RawMessage, args json.RawMessage) rpcResponse {
	var params createPluginArgs
	if err := decodeArguments(args, &params); err != nil {
		return invalidParams(id, "create_plugin 参数非法: "+err.Error())
	}
	templateName, err := requiredArg(params.Template, "template")
	if err != nil {
		return invalidParams(id, "create_plugin 参数非法: "+err.Error())
	}
	if !scaffold.Contains(scaffold.Names, templateName) {
		return invalidParams(id, fmt.Sprintf("create_plugin 参数非法: 未知模板 %q（可用：%s）", templateName, strings.Join(scaffold.Names, ", ")))
	}
	targetDir, err := requiredArg(params.TargetDir, "target_dir")
	if err != nil {
		return invalidParams(id, "create_plugin 参数非法: "+err.Error())
	}
	options := scaffold.Options{ID: optionalArg(params.ID), Name: optionalArg(params.Name), Vendor: optionalArg(params.Vendor)}
	if err := scaffold.Create(templateName, targetDir, options); err != nil {
		return s.businessError(id, err)
	}
	output := createPluginOutput{Template: templateName, Dir: targetDir}
	if m, _, readErr := manifest.ReadFile(targetDir); readErr == nil {
		output.ID, output.Name, output.Vendor = m.ID, m.Name, m.Vendor
	}
	return s.toolSuccess(id, output)
}

type dirArgs struct {
	Dir *string `json:"dir"`
}

type validatePluginOutput struct {
	Valid    bool             `json:"valid"`
	Errors   []manifest.Issue `json:"errors"`
	Warnings []manifest.Issue `json:"warnings"`
}

func (s *Server) callValidatePlugin(id json.RawMessage, args json.RawMessage) rpcResponse {
	var params dirArgs
	if err := decodeArguments(args, &params); err != nil {
		return invalidParams(id, "validate_plugin 参数非法: "+err.Error())
	}
	dir, err := requiredArg(params.Dir, "dir")
	if err != nil {
		return invalidParams(id, "validate_plugin 参数非法: "+err.Error())
	}
	if err := requirePluginDir(dir); err != nil {
		return s.businessError(id, err)
	}
	report := manifest.NewValidator().ValidateDir(dir)
	if !report.Valid {
		message := "Manifest 校验未通过（" + strconv.Itoa(len(report.Errors)) + " 个错误）：" + summarizeIssues(report.Errors)
		return s.toolFailure(id, ErrCodeValidationFailed, message)
	}
	output := validatePluginOutput{Valid: true, Errors: []manifest.Issue{}, Warnings: []manifest.Issue{}}
	return s.toolSuccess(id, output)
}

func (s *Server) callTestPlugin(id json.RawMessage, args json.RawMessage) rpcResponse {
	var params dirArgs
	if err := decodeArguments(args, &params); err != nil {
		return invalidParams(id, "test_plugin 参数非法: "+err.Error())
	}
	dir, err := requiredArg(params.Dir, "dir")
	if err != nil {
		return invalidParams(id, "test_plugin 参数非法: "+err.Error())
	}
	if err := requirePluginDir(dir); err != nil {
		return s.businessError(id, err)
	}
	report := testrunner.Run(dir)
	if !report.Valid {
		return s.toolFailure(id, ErrCodeValidationFailed, "扩展自测未通过："+summarizeTestResults(report.Results))
	}
	return s.toolSuccess(id, report)
}

type packagePluginArgs struct {
	Dir *string `json:"dir"`
	Out *string `json:"out"`
}

type packagePluginOutput struct {
	Artifact string `json:"artifact"`
	Manifest string `json:"manifest"`
	Checksum string `json:"checksum"`
	ID       string `json:"id"`
	Version  string `json:"version"`
	Runtime  string `json:"runtime"`
}

func (s *Server) callPackagePlugin(id json.RawMessage, args json.RawMessage) rpcResponse {
	var params packagePluginArgs
	if err := decodeArguments(args, &params); err != nil {
		return invalidParams(id, "package_plugin 参数非法: "+err.Error())
	}
	dir, err := requiredArg(params.Dir, "dir")
	if err != nil {
		return invalidParams(id, "package_plugin 参数非法: "+err.Error())
	}
	if err := requirePluginDir(dir); err != nil {
		return s.businessError(id, err)
	}
	result, err := artifact.Package(dir, optionalArg(params.Out))
	if err != nil {
		return s.businessError(id, err)
	}
	return s.toolSuccess(id, packagePluginOutput{
		Artifact: result.ArtifactPath,
		Manifest: result.ManifestPath,
		Checksum: result.Metadata.Checksum,
		ID:       result.Metadata.ID,
		Version:  result.Metadata.Version,
		Runtime:  result.Metadata.Runtime,
	})
}

type signArtifactArgs struct {
	Artifact *string `json:"artifact"`
	Key      *string `json:"key"`
}

type signArtifactOutput struct {
	Artifact  string `json:"artifact"`
	Signature string `json:"signature"`
}

func (s *Server) callSignArtifact(id json.RawMessage, args json.RawMessage) rpcResponse {
	var params signArtifactArgs
	if err := decodeArguments(args, &params); err != nil {
		return invalidParams(id, "sign_artifact 参数非法: "+err.Error())
	}
	artifactPath, err := requiredArg(params.Artifact, "artifact")
	if err != nil {
		return invalidParams(id, "sign_artifact 参数非法: "+err.Error())
	}
	keyPath, err := requiredArg(params.Key, "key")
	if err != nil {
		return invalidParams(id, "sign_artifact 参数非法: "+err.Error())
	}
	signaturePath, err := artifact.Sign(artifactPath, keyPath)
	if err != nil {
		return s.businessError(id, err)
	}
	return s.toolSuccess(id, signArtifactOutput{Artifact: artifactPath, Signature: signaturePath})
}

type verifyArtifactArgs struct {
	Artifact *string `json:"artifact"`
	Pub      *string `json:"pub"`
}

type verifyArtifactOutput struct {
	Valid    bool   `json:"valid"`
	Artifact string `json:"artifact"`
}

func (s *Server) callVerifyArtifact(id json.RawMessage, args json.RawMessage) rpcResponse {
	var params verifyArtifactArgs
	if err := decodeArguments(args, &params); err != nil {
		return invalidParams(id, "verify_artifact 参数非法: "+err.Error())
	}
	artifactPath, err := requiredArg(params.Artifact, "artifact")
	if err != nil {
		return invalidParams(id, "verify_artifact 参数非法: "+err.Error())
	}
	publicPath, err := requiredArg(params.Pub, "pub")
	if err != nil {
		return invalidParams(id, "verify_artifact 参数非法: "+err.Error())
	}
	if err := artifact.Verify(artifactPath, publicPath); err != nil {
		return s.businessError(id, err)
	}
	return s.toolSuccess(id, verifyArtifactOutput{Valid: true, Artifact: artifactPath})
}

type publishArtifactArgs struct {
	Artifact *string `json:"artifact"`
	Registry *string `json:"registry"`
}

type publishArtifactOutput struct {
	Published bool   `json:"published"`
	Artifact  string `json:"artifact"`
	Registry  string `json:"registry"`
}

func (s *Server) callPublishArtifact(id json.RawMessage, args json.RawMessage) rpcResponse {
	var params publishArtifactArgs
	if err := decodeArguments(args, &params); err != nil {
		return invalidParams(id, "publish_artifact 参数非法: "+err.Error())
	}
	artifactPath, err := requiredArg(params.Artifact, "artifact")
	if err != nil {
		return invalidParams(id, "publish_artifact 参数非法: "+err.Error())
	}
	registry, err := requiredArg(params.Registry, "registry")
	if err != nil {
		return invalidParams(id, "publish_artifact 参数非法: "+err.Error())
	}
	if err := artifact.Publish(artifactPath, registry); err != nil {
		return s.businessError(id, err)
	}
	return s.toolSuccess(id, publishArtifactOutput{Published: true, Artifact: artifactPath, Registry: registry})
}

type keygenArgs struct {
	OutPrefix *string `json:"out_prefix"`
}

type keygenOutput struct {
	Private string `json:"private"`
	Public  string `json:"public"`
}

func (s *Server) callKeygen(id json.RawMessage, args json.RawMessage) rpcResponse {
	var params keygenArgs
	if err := decodeArguments(args, &params); err != nil {
		return invalidParams(id, "keygen 参数非法: "+err.Error())
	}
	prefix := "niceshoply-plugin"
	if params.OutPrefix != nil {
		if *params.OutPrefix == "" {
			return invalidParams(id, "keygen 参数非法: out_prefix 不能为空字符串")
		}
		prefix = *params.OutPrefix
	}
	privatePath, publicPath, err := artifact.Keygen(prefix)
	if err != nil {
		return s.businessError(id, err)
	}
	return s.toolSuccess(id, keygenOutput{Private: privatePath, Public: publicPath})
}
