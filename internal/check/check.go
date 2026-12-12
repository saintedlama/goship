// Package check runs optional repository hygiene checks alongside tests.
package check

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"
)

const (
	Gofmt = "gofmt"
	Vet   = "vet"
	Tidy  = "tidy"
)

// Result is the outcome of a single check.
type Result struct {
	Name   string
	Passed bool
	Output string
}

// Normalize parses check names. "none" disables all checks.
func Normalize(values []string) ([]string, error) {
	var names []string
	seen := map[string]bool{}
	none := false

	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			name := strings.ToLower(strings.TrimSpace(part))
			switch name {
			case "":
				continue
			case "none":
				if len(names) > 0 {
					return nil, fmt.Errorf("none cannot be combined with other checks")
				}
				none = true
			case Gofmt, Vet, Tidy:
				if none {
					return nil, fmt.Errorf("none cannot be combined with other checks")
				}
				if !seen[name] {
					seen[name] = true
					names = append(names, name)
				}
			default:
				return nil, fmt.Errorf("unknown check %q (available: gofmt, vet, tidy, none)", part)
			}
		}
	}
	if none {
		return nil, nil
	}
	return names, nil
}

// Run executes the named checks in dir. An empty package list defaults to
// ./...
func Run(dir string, names, packages []string) []Result {
	if len(packages) == 0 {
		packages = []string{"./..."}
	}

	results := make([]Result, 0, len(names))
	for _, name := range names {
		switch name {
		case Gofmt:
			results = append(results, runGofmt(dir))
		case Vet:
			results = append(results, runVet(dir, packages))
		case Tidy:
			results = append(results, runTidy(dir))
		}
	}
	return results
}

func runGofmt(dir string) Result {
	cmd := exec.Command("gofmt", "-l", ".")
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	output := strings.TrimSpace(stdout.String())
	if err == nil && output == "" {
		return Result{Name: Gofmt, Passed: true}
	}
	if output == "" {
		output = strings.TrimSpace(stderr.String())
	}
	if output == "" && err != nil {
		output = err.Error()
	}
	return Result{Name: Gofmt, Output: output}
}

func runVet(dir string, packages []string) Result {
	args := append([]string{"vet"}, packages...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	err := cmd.Run()
	if err == nil && strings.TrimSpace(output.String()) == "" {
		return Result{Name: Vet, Passed: true}
	}
	text := strings.TrimSpace(output.String())
	if text == "" && err != nil {
		text = err.Error()
	}
	return Result{Name: Vet, Output: text}
}

func runTidy(dir string) Result {
	cmd := exec.Command("go", "mod", "tidy", "-diff")
	cmd.Dir = dir
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	err := cmd.Run()
	if err == nil && strings.TrimSpace(output.String()) == "" {
		return Result{Name: Tidy, Passed: true}
	}
	text := strings.TrimSpace(output.String())
	if text == "" && err != nil {
		text = err.Error()
	}
	return Result{Name: Tidy, Output: text}
}
