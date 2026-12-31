// Package scaffold creates extension projects from the embedded official templates.
package scaffold

import (
	"bytes"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"niceshoply-plugin-kit/templates"
)

var idPattern = regexp.MustCompile(`^[a-z0-9]+(\.[a-z0-9-]+)+$`)

var Names = []string{"remote-notify", "remote-payment", "sidecar-payment", "admin-slot", "wasm-fee"}

type Options struct {
	ID     string
	Name   string
	Vendor string
}

func Create(templateName, targetDir string, options Options) error {
	if !Contains(Names, templateName) {
		return fmt.Errorf("unknown template %q (available: %s)", templateName, strings.Join(Names, ", "))
	}
	if options.ID == "" {
		options.ID = "com.example." + templateName
	}
	if !idPattern.MatchString(options.ID) {
		return fmt.Errorf("invalid plugin id %q", options.ID)
	}
	if options.Name == "" {
		options.Name = defaultName(templateName)
	}
	if options.Vendor == "" {
		options.Vendor = "Example"
	}
	if info, err := os.Stat(targetDir); err == nil {
		if !info.IsDir() {
			return fmt.Errorf("target %s is not a directory", targetDir)
		}
		entries, readErr := os.ReadDir(targetDir)
		if readErr != nil {
			return readErr
		}
		if len(entries) > 0 {
			return fmt.Errorf("target directory %s is not empty", targetDir)
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}
	replacements := map[string][]byte{
		"__PLUGIN_ID__": []byte(options.ID), "__PLUGIN_NAME__": []byte(options.Name),
		"__PLUGIN_VENDOR__": []byte(options.Vendor),
	}
	return fs.WalkDir(templates.Files, templateName, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative := strings.TrimPrefix(strings.TrimPrefix(path, templateName), "/")
		if relative == "" {
			return nil
		}
		relative = strings.TrimSuffix(relative, ".tmpl")
		destination := filepath.Join(targetDir, filepath.FromSlash(relative))
		if entry.IsDir() {
			return os.MkdirAll(destination, 0o755)
		}
		data, err := fs.ReadFile(templates.Files, path)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte("____")) || bytes.Contains(data, []byte("__PLUGIN_")) {
			for key, value := range replacements {
				data = bytes.ReplaceAll(data, []byte(key), value)
			}
		}
		if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
			return err
		}
		mode := fs.FileMode(0o644)
		if strings.HasSuffix(destination, ".sh") {
			mode = 0o755
		}
		return os.WriteFile(destination, data, mode)
	})
}

func Contains(values []string, wanted string) bool {
	for _, value := range values {
		if value == wanted {
			return true
		}
	}
	return false
}

func defaultName(templateName string) string {
	return map[string]string{
		"remote-notify": "Remote Notify", "remote-payment": "Remote Payment Sandbox",
		"sidecar-payment": "Sidecar Payment", "admin-slot": "Admin Slot", "wasm-fee": "WASM Fee Probe",
	}[templateName]
}
