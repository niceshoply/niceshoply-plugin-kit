// spec: UC-PLUGINKIT-001
package scaffold

import (
	"os"
	"path/filepath"
	"testing"

	"niceshoply-plugin-kit/internal/manifest"
)

func TestCreateAllTemplates(t *testing.T) {
	validator := manifest.NewValidator()
	for _, name := range Names {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "extension")
			if err := Create(name, dir, Options{}); err != nil {
				t.Fatalf("create: %v", err)
			}
			report := validator.ValidateDir(dir)
			if !report.Valid {
				t.Fatalf("generated manifest is invalid: %+v", report.Errors)
			}
			if err := Create(name, dir, Options{}); err == nil {
				t.Fatal("create must reject a non-empty target")
			}
			if _, err := os.Stat(filepath.Join(dir, "tests", "scenarios.json")); err != nil {
				t.Fatalf("template scenarios missing: %v", err)
			}
		})
	}
}
