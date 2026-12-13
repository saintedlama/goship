// Package check runs optional repository hygiene checks alongside tests.
package check

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	Gofmt       = "gofmt"
	Vet         = "vet"
	Tidy        = "tidy"
	Staticcheck = "staticcheck"
	Deadcode    = "deadcode"
	Default     = "default"
	All         = "all"
)

var defaultChecks = []string{Gofmt, Vet, Tidy}
var allChecks = []string{Gofmt, Vet, Tidy, Staticcheck, Deadcode}

const (
	DefaultStaticcheckVersion = "v0.8.2"
	DefaultDeadcodeVersion    = "v0.50.0"
)

// Tool configures an external check tool.
type Tool struct {
	Version  string
	Args     []string
	Packages []string
}

// Diagnostic is a single source-located check finding.
type Diagnostic struct {
	Path    string
	Line    int
	Column  int
	Message string
}

// Result is the outcome of a single check.
type Result struct {
	Name        string
	Passed      bool
	Output      string
	Diagnostics []Diagnostic
}

// Normalize parses check names. "default" selects the default checks, "all"
// selects every available check, and "none" disables all checks.
func Normalize(values []string, tools map[string]Tool) ([]string, error) {
	var names []string
	seen := map[string]bool{}
	none := false

	add := func(name string) error {
		if none {
			return fmt.Errorf("none cannot be combined with other checks")
		}
		if !seen[name] {
			seen[name] = true
			names = append(names, name)
		}
		return nil
	}
	addAll := func(checks []string) error {
		for _, checkName := range checks {
			if err := add(checkName); err != nil {
				return err
			}
		}
		return nil
	}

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
			case Default:
				if err := addAll(defaultChecks); err != nil {
					return nil, err
				}
			case All:
				if err := addAll(allChecks); err != nil {
					return nil, err
				}
			case Gofmt, Vet, Tidy, Staticcheck, Deadcode:
				if err := add(name); err != nil {
					return nil, err
				}
			default:
				if _, ok := tools[name]; ok {
					if err := add(name); err != nil {
						return nil, err
					}
					continue
				}
				return nil, fmt.Errorf("unknown check %q (available: default, all, gofmt, vet, tidy, staticcheck, deadcode, none)", part)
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
	return RunWithTools(dir, names, packages, nil)
}

// RunWithTools executes the named checks with optional tool configuration.
func RunWithTools(dir string, names, packages []string, tools map[string]Tool) []Result {
	if len(packages) == 0 {
		packages = []string{"./..."}
	}

	results := make([]Result, 0, len(names))
	for _, name := range names {
		tool := tools[name]
		switch name {
		case Gofmt:
			results = append(results, runGofmt(dir))
		case Vet:
			results = append(results, runVet(dir, packages))
		case Tidy:
			results = append(results, runTidy(dir))
		case Staticcheck:
			results = append(results, runStaticcheck(dir, packages, tool))
		case Deadcode:
			results = append(results, runDeadcode(dir, packages, tool))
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
	files := strings.TrimSpace(stdout.String())
	if err == nil && files == "" {
		return Result{Name: Gofmt, Passed: true}
	}
	output := files
	if output == "" {
		output = strings.TrimSpace(stderr.String())
	}
	if output == "" && err != nil {
		output = err.Error()
	}
	return Result{
		Name:        Gofmt,
		Output:      output,
		Diagnostics: gofmtDiagnostics(files),
	}
}

func gofmtDiagnostics(files string) []Diagnostic {
	var diagnostics []Diagnostic
	for _, line := range strings.Split(files, "\n") {
		file := strings.TrimSpace(line)
		if file == "" {
			continue
		}
		diagnostics = append(diagnostics, Diagnostic{
			Path:    file,
			Line:    1,
			Column:  1,
			Message: "file is not formatted with gofmt",
		})
	}
	return diagnostics
}

func runVet(dir string, packages []string) Result {
	args := append([]string{"vet"}, packages...)
	cmd := exec.Command("go", args...)
	cmd.Dir = dir
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	err := cmd.Run()
	return commandResult(Vet, output.String(), err)
}

func runTidy(dir string) Result {
	cmd := exec.Command("go", "mod", "tidy", "-diff")
	cmd.Dir = dir
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	err := cmd.Run()
	text := cleanCommandOutput(output.String())
	if err == nil {
		return Result{Name: Tidy, Passed: true}
	}
	if text == "" {
		text = err.Error()
	}
	return Result{
		Name:        Tidy,
		Output:      text,
		Diagnostics: tidyDiagnostics(text),
	}
}

var tidyHunk = regexp.MustCompile(`^@@ -(\d+)(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func tidyDiagnostics(output string) []Diagnostic {
	var diagnostics []Diagnostic
	currentFile := ""
	seen := map[string]bool{}
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimRight(line, "\r")
		if strings.HasPrefix(line, "+++ ") {
			fields := strings.Fields(strings.TrimSpace(strings.TrimPrefix(line, "+++ ")))
			if len(fields) > 0 {
				currentFile = tidyPath(fields[0])
			}
			continue
		}
		if currentFile == "" || seen[currentFile] {
			continue
		}
		match := tidyHunk.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		oldLine, _ := strconv.Atoi(match[1])
		newLine, _ := strconv.Atoi(match[2])
		newCount := 1
		if match[3] != "" {
			newCount, _ = strconv.Atoi(match[3])
		}
		lineNumber := newLine
		if newCount == 0 {
			lineNumber = oldLine
		}
		if lineNumber < 1 {
			lineNumber = 1
		}
		diagnostics = append(diagnostics, Diagnostic{
			Path:    currentFile,
			Line:    lineNumber,
			Message: currentFile + " is not tidy; run go mod tidy",
		})
		seen[currentFile] = true
	}
	return diagnostics
}

func tidyPath(path string) string {
	if path == "" || path == "/dev/null" {
		return ""
	}
	path = strings.TrimPrefix(path, "tidy/")
	path = strings.TrimPrefix(path, "b/")
	return filepath.ToSlash(filepath.Clean(path))
}

func runStaticcheck(dir string, packages []string, tool Tool) Result {
	args := staticcheckArgs(packages, tool)
	return runCommand(Staticcheck, dir, "go", args...)
}

func staticcheckArgs(packages []string, tool Tool) []string {
	version := tool.Version
	if version == "" {
		version = DefaultStaticcheckVersion
	}
	args := []string{"run", "honnef.co/go/tools/cmd/staticcheck@" + version}
	args = append(args, tool.Args...)
	return append(args, toolPackages(packages, tool)...)
}

func runDeadcode(dir string, packages []string, tool Tool) Result {
	args := deadcodeArgs(packages, tool)
	return runCommand(Deadcode, dir, "go", args...)
}

func deadcodeArgs(packages []string, tool Tool) []string {
	version := tool.Version
	if version == "" {
		version = DefaultDeadcodeVersion
	}
	args := []string{"run", "golang.org/x/tools/cmd/deadcode@" + version}
	if len(tool.Args) == 0 {
		args = append(args, "-test")
	} else {
		args = append(args, tool.Args...)
	}
	return append(args, toolPackages(packages, tool)...)
}

func toolPackages(packages []string, tool Tool) []string {
	if len(tool.Packages) > 0 {
		return tool.Packages
	}
	return packages
}

func runCommand(name, dir, executable string, args ...string) Result {
	cmd := exec.Command(executable, args...)
	cmd.Dir = dir
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output

	err := cmd.Run()
	return commandResult(name, output.String(), err)
}

func commandResult(name, output string, err error) Result {
	if err == nil {
		return Result{Name: name, Passed: true}
	}
	text := cleanCommandOutput(output)
	if text == "" {
		text = err.Error()
	}
	return Result{
		Name:        name,
		Output:      text,
		Diagnostics: parseDiagnostics(text),
	}
}

var diagnosticLine = regexp.MustCompile(`^(.+?\.go):(\d+)(?::(\d+))?:\s*(.+)$`)
var exitStatusLine = regexp.MustCompile(`^exit status \d+$`)

func cleanCommandOutput(output string) string {
	var lines []string
	for _, line := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "go: downloading ") {
			continue
		}
		if exitStatusLine.MatchString(trimmed) {
			continue
		}
		lines = append(lines, line)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func parseDiagnostics(output string) []Diagnostic {
	var diagnostics []Diagnostic
	for _, line := range strings.Split(output, "\n") {
		match := diagnosticLine.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil {
			continue
		}
		lineNumber, err := strconv.Atoi(match[2])
		if err != nil {
			continue
		}
		column := 0
		if match[3] != "" {
			column, _ = strconv.Atoi(match[3])
		}
		diagnostics = append(diagnostics, Diagnostic{
			Path:    match[1],
			Line:    lineNumber,
			Column:  column,
			Message: match[4],
		})
	}
	return diagnostics
}
