// Package manifest validates NiceShoply plugin manifests against the locked v1 contract.
package manifest

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v5"
)

//go:embed schema/plugin.schema.json
var schemaJSON []byte

//go:embed schema/niceshoply-events-v1.yaml
var eventsYAML []byte

// SchemaJSON 返回内嵌的 Plugin Manifest v1 JSON Schema 原文副本（供 MCP 资源等只读使用）。
func SchemaJSON() []byte {
	return append([]byte(nil), schemaJSON...)
}

type Manifest struct {
	SchemaVersion  string           `json:"schemaVersion"`
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Description    string           `json:"description"`
	Vendor         string           `json:"vendor"`
	Version        string           `json:"version"`
	License        string           `json:"license"`
	Compatibility  Compatibility    `json:"compatibility"`
	Runtime        Runtime          `json:"runtime"`
	Capabilities   []string         `json:"capabilities"`
	Hooks          []Hook           `json:"hooks"`
	Webhooks       []Webhook        `json:"webhooks"`
	SettingsSchema map[string]any   `json:"settingsSchema"`
	AdminUI        []AdminUI        `json:"adminUi"`
	ThemeExtension []ThemeExtension `json:"themeExtensions"`
	Data           *Data            `json:"data"`
	OAuth          *OAuth           `json:"oauth"`
}

type Compatibility struct {
	NiceShoply string `json:"niceshoply"`
	PluginAPI  string `json:"pluginApi"`
}

type Runtime struct {
	Type        string     `json:"type"`
	Entry       string     `json:"entry"`
	Healthcheck string     `json:"healthcheck"`
	TimeoutMS   int        `json:"timeoutMs"`
	Resources   *Resources `json:"resources"`
	Network     []string   `json:"network"`
	Limits      *Limits    `json:"limits"`
}

type Resources struct {
	CPU            float64 `json:"cpu"`
	MemoryMB       int     `json:"memoryMb"`
	MaxConcurrency int     `json:"maxConcurrency"`
}

type Limits struct {
	MemoryMB int   `json:"memoryMb"`
	Fuel     int64 `json:"fuel"`
}

type Hook struct {
	Name      string `json:"name"`
	Mode      string `json:"mode"`
	TimeoutMS int    `json:"timeoutMs"`
	OnFailure string `json:"onFailure"`
}

type Webhook struct {
	Topic        string `json:"topic"`
	EventVersion string `json:"eventVersion"`
	Path         string `json:"path"`
}

type AdminUI struct {
	Slot  string `json:"slot"`
	Entry string `json:"entry"`
}

type ThemeExtension struct {
	BlockID        string         `json:"blockId"`
	Name           string         `json:"name"`
	Slots          []string       `json:"slots"`
	Entry          string         `json:"entry"`
	SettingsSchema map[string]any `json:"settingsSchema"`
}

type Data struct {
	KV          bool     `json:"kv"`
	Objects     bool     `json:"objects"`
	Records     []Record `json:"records"`
	Disposition string   `json:"disposition"`
}

type Record struct {
	Collection string         `json:"collection"`
	Schema     map[string]any `json:"schema"`
}

type OAuth struct {
	AuthorizeURL string   `json:"authorizeUrl"`
	TokenURL     string   `json:"tokenUrl"`
	Scopes       []string `json:"scopes"`
}

type Issue struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

type Report struct {
	Valid  bool    `json:"valid"`
	Errors []Issue `json:"errors"`
}

type Validator struct {
	schemaOnce sync.Once
	schema     *jsonschema.Schema
	schemaErr  error
}

func NewValidator() *Validator {
	return &Validator{}
}

func ReadFile(dir string) (Manifest, []byte, error) {
	var m Manifest
	path := filepath.Join(dir, "plugin.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return m, nil, fmt.Errorf("read plugin.json: %w", err)
	}
	if err := json.Unmarshal(data, &m); err != nil {
		return m, data, fmt.Errorf("parse plugin.json: %w", err)
	}
	return m, data, nil
}

func (v *Validator) ValidateDir(dir string) Report {
	m, data, err := ReadFile(dir)
	if err != nil {
		return Report{Valid: false, Errors: []Issue{{Path: "plugin.json", Message: err.Error()}}}
	}
	return v.Validate(dir, m, data)
}

func (v *Validator) Validate(dir string, m Manifest, data []byte) Report {
	issues := v.schemaIssues(data)
	semantic := validateSemantics(dir, m, data)
	issues = append(issues, semantic...)
	seen := map[string]bool{}
	unique := issues[:0]
	for _, issue := range issues {
		key := issue.Path + "\x00" + issue.Message
		if !seen[key] {
			seen[key] = true
			unique = append(unique, issue)
		}
	}
	sort.Slice(unique, func(i, j int) bool {
		if unique[i].Path == unique[j].Path {
			return unique[i].Message < unique[j].Message
		}
		return unique[i].Path < unique[j].Path
	})
	if len(unique) == 0 {
		unique = []Issue{}
	}
	return Report{Valid: len(unique) == 0, Errors: unique}
}

func (v *Validator) schemaIssues(data []byte) []Issue {
	v.schemaOnce.Do(func() {
		compiler := jsonschema.NewCompiler()
		compiler.Draft = jsonschema.Draft2020
		if err := compiler.AddResource("plugin.schema.json", bytes.NewReader(schemaJSON)); err != nil {
			v.schemaErr = err
			return
		}
		v.schema, v.schemaErr = compiler.Compile("plugin.schema.json")
	})
	if v.schemaErr != nil {
		return []Issue{{Path: "plugin.json", Message: "compile embedded schema: " + v.schemaErr.Error()}}
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(data))
	if err := decoder.Decode(&value); err != nil {
		return []Issue{{Path: "plugin.json", Message: err.Error()}}
	}
	err := v.schema.Validate(value)
	if err == nil {
		return nil
	}
	var validationErr *jsonschema.ValidationError
	if !errors.As(err, &validationErr) {
		return []Issue{{Path: "plugin.json", Message: err.Error()}}
	}
	var leaves []*jsonschema.ValidationError
	var walk func(*jsonschema.ValidationError)
	walk = func(e *jsonschema.ValidationError) {
		if len(e.Causes) == 0 {
			leaves = append(leaves, e)
			return
		}
		for _, cause := range e.Causes {
			walk(cause)
		}
	}
	walk(validationErr)
	issues := make([]Issue, 0, len(leaves))
	for _, e := range leaves {
		issues = append(issues, Issue{Path: pointerPath(e.InstanceLocation), Message: e.Message})
	}
	return issues
}

func pointerPath(pointer string) string {
	if pointer == "" {
		return "plugin.json"
	}
	parts := strings.Split(strings.TrimPrefix(pointer, "/"), "/")
	for i := range parts {
		parts[i] = strings.ReplaceAll(strings.ReplaceAll(parts[i], "~1", "/"), "~0", "~")
	}
	return strings.Join(parts, ".")
}

var (
	htmlPattern  = regexp.MustCompile(`(?i)<\s*/?\s*[a-z][^>]*>`)
	httpsPattern = regexp.MustCompile(`^https://[^\s]+$`)
	blockPattern = regexp.MustCompile(`^[a-z0-9-]+$`)
)

func validateSemantics(dir string, m Manifest, raw []byte) []Issue {
	var issues []Issue
	add := func(path, format string, args ...any) {
		issues = append(issues, Issue{Path: path, Message: fmt.Sprintf(format, args...)})
	}
	for path, value := range map[string]string{"name": m.Name, "description": m.Description, "vendor": m.Vendor} {
		if htmlPattern.MatchString(value) {
			add(path, "must not contain HTML")
		}
	}
	capabilities := map[string]bool{}
	for _, capability := range m.Capabilities {
		capabilities[capability] = true
	}
	var rawFields struct {
		Runtime map[string]json.RawMessage `json:"runtime"`
	}
	_ = json.Unmarshal(raw, &rawFields)

	switch m.Runtime.Type {
	case "remote":
		if !httpsPattern.MatchString(m.Runtime.Entry) {
			add("runtime.entry", "remote entry must be an HTTPS URL")
		}
		if m.OAuth == nil {
			add("oauth", "remote runtime requires oauth")
		} else {
			if !httpsPattern.MatchString(m.OAuth.AuthorizeURL) {
				add("oauth.authorizeUrl", "must be an HTTPS URL")
			}
			if !httpsPattern.MatchString(m.OAuth.TokenURL) {
				add("oauth.tokenUrl", "must be an HTTPS URL")
			}
			for i, scope := range m.OAuth.Scopes {
				if !capabilities[scope] {
					add(fmt.Sprintf("oauth.scopes.%d", i), "scope %q is not declared in capabilities", scope)
				}
			}
		}
		if !anyFileExists(dir, "main.go", "server.go", "server.js", "server.ts", "src/server.mjs", "src/server.js", "src/server.ts") {
			add("runtime.entry", "remote source entry is missing (expected main.go, server.go, or src/server.{mjs,js,ts})")
		}
	case "sidecar":
		if strings.TrimSpace(m.Runtime.Entry) == "" {
			add("runtime.entry", "sidecar image or command is required")
		}
		if m.Runtime.Healthcheck == "" {
			add("runtime.healthcheck", "sidecar healthcheck is required")
		}
		if _, ok := rawFields.Runtime["timeoutMs"]; !ok {
			add("runtime.timeoutMs", "sidecar timeoutMs is required")
		}
		if m.Runtime.Resources == nil {
			add("runtime.resources", "sidecar resources are required")
		}
		if _, ok := rawFields.Runtime["network"]; !ok {
			add("runtime.network", "sidecar network allowlist is required (use [] to deny all egress)")
		}
		if !anyFileExists(dir, "Dockerfile") && !sidecarBinaryExists(dir, m.Runtime.Entry) {
			add("runtime.entry", "sidecar requires a Dockerfile or an existing relative executable")
		}
	case "wasm":
		if m.Runtime.Limits == nil {
			add("runtime.limits", "wasm limits are required")
		}
		if _, ok := rawFields.Runtime["network"]; ok {
			add("runtime.network", "wasm runtime must not declare network access")
		}
		if !fileExists(dir, m.Runtime.Entry) && !fileExists(dir, "src/lib.rs") {
			add("runtime.entry", "wasm module %q or Rust source src/lib.rs must exist", m.Runtime.Entry)
		}
	}

	hookCapabilities := map[string]string{
		"checkout.fee": "checkout:fee", "discount.calculate": "checkout:fee",
		"shipping.rate": "shipping:provider", "cart.validate": "checkout:fee",
		"payment.filter": "payment:provider",
	}
	for i, hook := range m.Hooks {
		required := hookCapabilities[hook.Name]
		if required != "" && !capabilities[required] {
			add(fmt.Sprintf("hooks.%d.name", i), "hook %q requires capability %q", hook.Name, required)
		}
		if hook.Mode != "sync" {
			add(fmt.Sprintf("hooks.%d.mode", i), "contract v1 supports sync hooks only")
		}
		if hook.TimeoutMS > 2000 {
			add(fmt.Sprintf("hooks.%d.timeoutMs", i), "must not exceed 2000")
		}
		if m.Runtime.Type == "wasm" && hook.TimeoutMS > 500 {
			add(fmt.Sprintf("hooks.%d.timeoutMs", i), "wasm hook timeout must not exceed 500")
		}
	}
	for i, webhook := range m.Webhooks {
		if !capabilities["webhooks:subscribe"] {
			add(fmt.Sprintf("webhooks.%d.topic", i), "webhooks require capability webhooks:subscribe")
		}
		version, ok := vEvent(webhook.Topic)
		if !ok {
			add(fmt.Sprintf("webhooks.%d.topic", i), "unknown event topic %q", webhook.Topic)
		} else if webhook.EventVersion != version {
			add(fmt.Sprintf("webhooks.%d.eventVersion", i), "topic %q requires eventVersion %q", webhook.Topic, version)
		}
	}
	if len(m.AdminUI) > 0 && !capabilities["admin:slot"] {
		add("adminUi", "adminUi requires capability admin:slot")
	}
	for i, extension := range m.ThemeExtension {
		if !blockPattern.MatchString(extension.BlockID) {
			add(fmt.Sprintf("themeExtensions.%d.blockId", i), "must match ^[a-z0-9-]+$")
		}
	}
	if len(m.ThemeExtension) > 0 && !capabilities["theme:extension"] {
		add("themeExtensions", "themeExtensions requires capability theme:extension")
	}
	if m.Data != nil {
		if m.Data.KV && !capabilities["storage:kv"] {
			add("data.kv", "data.kv requires capability storage:kv")
		}
		if m.Data.Objects && !capabilities["storage:object"] {
			add("data.objects", "data.objects requires capability storage:object")
		}
		if len(m.Data.Records) > 0 && !capabilities["storage:records"] {
			add("data.records", "data.records requires capability storage:records")
		}
	}
	return issues
}

func vEvent(topic string) (string, bool) {
	for _, line := range strings.Split(string(eventsYAML), "\n") {
		line = strings.TrimSpace(line)
		if line == "- type: "+topic {
			return "1", true
		}
	}
	return "", false
}

func fileExists(dir, name string) bool {
	if name == "" || filepath.IsAbs(name) || strings.Contains(name, "..") {
		return false
	}
	info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(name)))
	return err == nil && !info.IsDir()
}

func anyFileExists(dir string, names ...string) bool {
	for _, name := range names {
		if fileExists(dir, name) {
			return true
		}
	}
	return false
}

func sidecarBinaryExists(dir, entry string) bool {
	if strings.HasPrefix(entry, "./") || strings.HasPrefix(entry, "bin/") {
		return fileExists(dir, strings.TrimPrefix(entry, "./"))
	}
	return false
}
