// Package testrunner executes declarative extension self-test scenarios.
package testrunner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"niceshoply-plugin-kit/internal/manifest"
	remote "niceshoply-plugin-kit/sdk/remote-go"
)

type ScenarioFile struct {
	Scenarios []Scenario `json:"scenarios"`
}

type Scenario struct {
	Name            string `json:"name"`
	Kind            string `json:"kind"`
	Path            string `json:"path"`
	ExpectValid     bool   `json:"expectValid"`
	ExpectDuplicate bool   `json:"expectDuplicate"`
	ExpectStatus    int    `json:"expectStatus"`
}

type Result struct {
	Name    string `json:"name"`
	Passed  bool   `json:"passed"`
	Message string `json:"message,omitempty"`
}

type Report struct {
	Valid   bool     `json:"valid"`
	Results []Result `json:"results"`
}

func Run(dir string) Report {
	report := Report{Valid: true, Results: []Result{}}
	validation := manifest.NewValidator().ValidateDir(dir)
	report.Results = append(report.Results, Result{Name: "validate", Passed: validation.Valid, Message: fmt.Sprintf("%d validation error(s)", len(validation.Errors))})
	if !validation.Valid {
		report.Valid = false
	}
	data, err := os.ReadFile(filepath.Join(dir, "tests", "scenarios.json"))
	if err != nil {
		report.Valid = false
		report.Results = append(report.Results, Result{Name: "scenarios", Passed: false, Message: err.Error()})
		return report
	}
	var file ScenarioFile
	if err := json.Unmarshal(data, &file); err != nil {
		report.Valid = false
		report.Results = append(report.Results, Result{Name: "scenarios", Passed: false, Message: err.Error()})
		return report
	}
	for _, scenario := range file.Scenarios {
		result := runScenario(dir, scenario)
		report.Results = append(report.Results, result)
		if !result.Passed {
			report.Valid = false
		}
	}
	return report
}

func runScenario(dir string, scenario Scenario) Result {
	result := Result{Name: scenario.Name, Passed: true}
	fail := func(format string, args ...any) Result {
		result.Passed = false
		result.Message = fmt.Sprintf(format, args...)
		return result
	}
	path := filepath.Join(dir, filepath.FromSlash(scenario.Path))
	data, err := os.ReadFile(path)
	if err != nil {
		return fail("read fixture: %v", err)
	}
	switch scenario.Kind {
	case "manifest":
		var m manifest.Manifest
		if err := json.Unmarshal(data, &m); err != nil {
			if scenario.ExpectValid {
				return fail("parse manifest: %v", err)
			}
			return result
		}
		validation := manifest.NewValidator().Validate(dir, m, data)
		if validation.Valid != scenario.ExpectValid {
			return fail("manifest valid=%v, expected %v: %+v", validation.Valid, scenario.ExpectValid, validation.Errors)
		}
	case "webhook":
		var fixture struct {
			Secret    string `json:"secret"`
			Timestamp string `json:"timestamp"`
			Now       int64  `json:"now"`
			Body      string `json:"body"`
			Signature string `json:"signature"`
			EventID   string `json:"eventId"`
			EventType string `json:"eventType"`
		}
		if err := json.Unmarshal(data, &fixture); err != nil {
			return fail("parse webhook fixture: %v", err)
		}
		dedup := remote.NewMemoryDeduplicator(24 * time.Hour)
		options := remote.VerifyOptions{Secret: fixture.Secret, Timestamp: fixture.Timestamp, Signature: fixture.Signature, EventID: fixture.EventID, EventType: fixture.EventType, Body: []byte(fixture.Body), Now: time.Unix(fixture.Now, 0), Deduplicator: dedup}
		duplicate, err := remote.VerifyEvent(options)
		if scenario.ExpectDuplicate {
			if err == nil {
				duplicate, err = remote.VerifyEvent(options)
			}
			if duplicate != scenario.ExpectDuplicate {
				return fail("duplicate=%v, expected %v (err=%v)", duplicate, scenario.ExpectDuplicate, err)
			}
		} else if (err == nil) != scenario.ExpectValid {
			return fail("webhook verification err=%v, expected valid=%v", err, scenario.ExpectValid)
		}
	case "permission":
		var fixture struct {
			Granted  []string `json:"grantedScopes"`
			Required string   `json:"requiredScope"`
		}
		if err := json.Unmarshal(data, &fixture); err != nil {
			return fail("parse permission fixture: %v", err)
		}
		status := 200
		if !remote.HasScope(fixture.Granted, fixture.Required) {
			status = 403
		}
		if status != scenario.ExpectStatus {
			return fail("status=%d, expected %d", status, scenario.ExpectStatus)
		}
	default:
		return fail("unknown scenario kind %q", scenario.Kind)
	}
	return result
}
