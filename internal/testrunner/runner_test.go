// spec: UC-PLUGINKIT-007
package testrunner

import (
	"path/filepath"
	"testing"

	"niceshoply-plugin-kit/internal/scaffold"
)

func TestTemplateScenariosAndFailureInjection(t *testing.T) {
	for _, templateName := range scaffold.Names {
		t.Run(templateName, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "extension")
			if err := scaffold.Create(templateName, dir, scaffold.Options{}); err != nil {
				t.Fatal(err)
			}
			report := Run(dir)
			if !report.Valid {
				t.Fatalf("self-test failed: %+v", report.Results)
			}
		})
	}
}
