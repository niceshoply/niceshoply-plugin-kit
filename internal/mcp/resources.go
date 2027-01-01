package mcp

import (
	_ "embed"

	"niceshoply-plugin-kit/internal/manifest"
)

//go:embed usage.md
var usageMarkdown string

// 资源 URI 与 MIME 类型（与契约 resources[] 一致）。
const (
	ResourceManifestSchema = "plugin-kit://spec/manifest-schema"
	ResourceDocsUsage      = "plugin-kit://docs/usage"
	MimeManifestSchema     = "application/schema+json"
	MimeMarkdown           = "text/markdown"
)

type resourceDefinition struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	MimeType    string `json:"mimeType"`
	Description string `json:"description"`
}

type resourceContent struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType"`
	Text     string `json:"text"`
}

// resourceDefinitions 返回与契约逐字对齐的 2 个资源。
func resourceDefinitions() []resourceDefinition {
	return []resourceDefinition{
		{
			URI:         ResourceManifestSchema,
			Name:        "manifest-schema",
			Title:       "Plugin Manifest JSON Schema v1",
			MimeType:    MimeManifestSchema,
			Description: "扩展 Manifest v1 的 JSON Schema（internal/manifest/schema/plugin.schema.json）。",
		},
		{
			URI:         ResourceDocsUsage,
			Name:        "usage",
			Title:       "Plugin Kit 使用说明",
			MimeType:    MimeMarkdown,
			Description: "工具与工作流说明（create → validate → test → package → sign → verify → publish）。",
		},
	}
}

func (s *Server) handleResourcesRead(req rpcRequest) rpcResponse {
	var params struct {
		URI *string `json:"uri"`
	}
	if err := decodeStrictObject(req.Params, &params); err != nil {
		return invalidParams(req.ID, "resources/read 参数非法: "+err.Error())
	}
	uri, err := requiredArg(params.URI, "uri")
	if err != nil {
		return invalidParams(req.ID, "resources/read 参数非法: "+err.Error())
	}
	var content resourceContent
	switch uri {
	case ResourceManifestSchema:
		content = resourceContent{URI: uri, MimeType: MimeManifestSchema, Text: string(manifest.SchemaJSON())}
	case ResourceDocsUsage:
		content = resourceContent{URI: uri, MimeType: MimeMarkdown, Text: usageMarkdown}
	default:
		// 未知资源 URI 固定返回 JSON-RPC -32602（参数非法），见 handler_test.go。
		return invalidParams(req.ID, "未知资源 URI: "+uri)
	}
	return okResponse(req.ID, map[string]any{"contents": []resourceContent{content}})
}
