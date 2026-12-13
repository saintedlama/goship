package action

import (
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/saintedlama/goship/v2/internal/check"
	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/export"
	"github.com/saintedlama/goship/v2/internal/report"
	"github.com/saintedlama/goship/v2/internal/tester"
)

// StepStatus represents the outcome of a single step.
type StepStatus string

const (
	StatusPassed   StepStatus = "passed"
	StatusFailed   StepStatus = "failed"
	StatusDisabled StepStatus = "disabled"
)

// ExportedFile records an exported report file with its exporter name and path.
type ExportedFile struct {
	Name string
	Path string
}

// Result holds the per-step outcome of a Run.
type Result struct {
	Test            StepStatus
	TestsPassed     int
	TestsFailed     int
	TestsSkipped    int
	Coverage        StepStatus
	CoveragePct     float64 // total statement coverage percentage; valid when HasCoverage
	CoverageCovered int     // covered statements; valid when HasCoverage
	CoverageTotal   int     // total statements; valid when HasCoverage
	HasCoverage     bool
	Flaky           int // tests that failed initially but passed on rerun
	Checks          []check.Result
	ExportDir       string
	Exported        []string
	ExportedFiles   []ExportedFile
}

// Passed reports whether tests, coverage, and checks passed.
func (r Result) Passed() bool {
	if r.Test == StatusFailed || r.Coverage == StatusFailed {
		return false
	}
	for _, result := range r.Checks {
		if !result.Passed {
			return false
		}
	}
	return true
}

// Config holds configuration for running GoShip test and coverage checks.
type Config struct {
	WorkingDirectory string
	Coverage         bool                  // whether to collect and report coverage
	TestArgs         []string              // raw go test flags
	Packages         []string              // package patterns to test; empty defaults to ./...
	RawArgs          bool                  // TestArgs is the complete go test argument list
	Checks           []string              // repository checks to run: gofmt, vet, tidy, staticcheck, deadcode
	CheckTools       map[string]check.Tool // optional per-check tool configuration
	CoverageIgnore   []string              // package patterns to exclude from coverage
	MinCoverage      float64               // minimum total statement coverage percentage; 0 disables the gate
	PackageThreshold map[string]float64    // minimum statement coverage per package pattern
	RerunFails       int                   // rerun failed tests up to N times; 0 disables
	Slowest          int                   // number of slowest tests to list; 0 disables
	ModulePath       string
	Formatter        report.TestFormatter
	Reporter         report.Reporter
	ExportDir        string
	Exporters        []export.Exporter
}

// Run executes go test (with optional coverage), exports report files, and
// writes the console/CI summary report.
func Run(cfg Config) (Result, error) {
	res := Result{
		Test:     StatusDisabled,
		Coverage: StatusDisabled,
	}

	if cfg.WorkingDirectory != "" && cfg.WorkingDirectory != "." {
		slog.Info("changing working directory", "dir", cfg.WorkingDirectory)
		if err := os.Chdir(cfg.WorkingDirectory); err != nil {
			slog.Error("failed to change directory", "err", err)
			return res, fmt.Errorf("change working directory to %q: %w", cfg.WorkingDirectory, err)
		}
	}

	if len(cfg.Checks) > 0 {
		res.Checks = check.RunWithTools(".", cfg.Checks, cfg.Packages, cfg.CheckTools)
	}

	testResults, coverageResults, err := runTests(cfg)
	if err != nil {
		return res, fmt.Errorf("run tests: %w", err)
	}
	if testResults != nil {
		if testResults.HasFailures() || testResults.BuildError != "" {
			res.Test = StatusFailed
		} else {
			res.Test = StatusPassed
		}
		res.TestsPassed = testResults.Passed()
		res.TestsFailed = testResults.Failed()
		res.TestsSkipped = testResults.Skipped()
		res.Flaky = testResults.Flaky()
	}
	if coverageResults != nil {
		res.Coverage = StatusPassed
		res.HasCoverage = true
		res.CoveragePct = coverageResults.Total
		res.CoverageCovered, res.CoverageTotal = statementCounts(coverageResults)
		coverageResults.ApplyThresholds(cfg.PackageThreshold)
		if cfg.MinCoverage > 0 && coverageResults.Total < cfg.MinCoverage {
			slog.Warn("coverage below minimum", "total", coverageResults.Total, "minimum", cfg.MinCoverage)
			res.Coverage = StatusFailed
		}
		if len(coverageResults.ThresholdFailures) > 0 {
			slog.Warn("package coverage below minimum", "failures", len(coverageResults.ThresholdFailures))
			res.Coverage = StatusFailed
		}
	}

	modulePath := cfg.ModulePath
	if modulePath == "" {
		modulePath = report.ReadModulePath(".")
	}

	var exportErr error
	if len(cfg.Exporters) > 0 {
		artifacts, err := export.RunDetailed(cfg.ExportDir, cfg.Exporters, export.Data{
			Tests:      testResults,
			Coverage:   coverageResults,
			ModulePath: modulePath,
		})
		if len(artifacts) > 0 {
			dir := cfg.ExportDir
			if dir == "" {
				dir = export.DefaultDir
			}
			res.ExportDir = workspacePath(cfg.WorkingDirectory, dir)
			for _, a := range artifacts {
				wsPath := workspacePath(cfg.WorkingDirectory, a.Path)
				res.Exported = append(res.Exported, wsPath)
				res.ExportedFiles = append(res.ExportedFiles, ExportedFile{
					Name: a.Name,
					Path: wsPath,
				})
			}
		}
		if err != nil {
			slog.Error("failed to export reports", "err", err)
			exportErr = fmt.Errorf("export reports: %w", err)
		}
	}

	rep := cfg.Reporter
	if rep == nil {
		rep = report.Detect(report.DefaultEnv())
	}
	streamed := cfg.Formatter != nil && cfg.Formatter.Streamed()
	if err := rep.Report(report.Data{
		Tests:    testResults,
		Coverage: coverageResults,
		Checks:   res.Checks,
		Streamed: streamed,
		Exported: res.Exported,

		Slowest:     cfg.Slowest,
		MinCoverage: cfg.MinCoverage,
	}); err != nil {
		slog.Error("failed to write report", "reporter", rep.Name(), "err", err)
		return res, fmt.Errorf("write report (%s): %w", rep.Name(), err)
	}

	if exportErr != nil {
		return res, exportErr
	}
	return res, nil
}

func workspacePath(workingDir, rel string) string {
	if rel == "" || filepath.IsAbs(rel) || workingDir == "" || workingDir == "." {
		return filepath.ToSlash(filepath.Clean(rel))
	}
	return filepath.ToSlash(filepath.Clean(filepath.Join(workingDir, rel)))
}

func statementCounts(results *coverage.Results) (covered, total int) {
	if results == nil {
		return 0, 0
	}
	for _, pkg := range results.Packages {
		covered += pkg.Covered
		total += pkg.Total
	}
	return covered, total
}

// runTests runs go test and optionally collects a coverage profile.
func runTests(cfg Config) (*tester.Results, *coverage.Results, error) {
	slog.Info("running tests")
	var testArgs []string
	var profilePath string
	if cfg.Coverage {
		slog.Info("coverage enabled, preparing coverage profile")
		f, err := os.CreateTemp("", "goship-cover-*.out")
		if err != nil {
			slog.Error("failed to create coverage profile", "err", err)
			return nil, nil, fmt.Errorf("create coverage profile: %w", err)
		}
		f.Close()
		defer os.Remove(f.Name())
		profilePath = f.Name()
		testArgs = append(testArgs, "-coverprofile="+profilePath)
	}

	testArgs = append(testArgs, cfg.TestArgs...)
	if !cfg.RawArgs {
		packages := cfg.Packages
		if len(packages) == 0 {
			packages = []string{"./..."}
		}
		testArgs = insertPackagesBeforeArgs(testArgs, packages)
	}

	var onEvent func(tester.Event)
	if cfg.Formatter != nil {
		onEvent = cfg.Formatter.OnEvent
	}
	results, err := tester.RunWithHandler(".", testArgs, onEvent)
	if cfg.Formatter != nil {
		cfg.Formatter.Done()
	}
	if err != nil {
		slog.Error("test execution failed", "err", err)
		return nil, nil, fmt.Errorf("run tests: %w", err)
	}
	if cfg.RerunFails > 0 && results.HasFailures() {
		notify := func(msg string) { fmt.Fprintln(os.Stderr, msg) }
		if err := tester.RerunFailed(".", rerunBaseArgs(cfg.TestArgs), results, cfg.RerunFails, tester.Run, notify); err != nil {
			slog.Error("rerun of failed tests failed", "err", err)
			return nil, nil, fmt.Errorf("rerun failed tests: %w", err)
		}
	}
	slog.Info("tests completed", "passed", results.Passed(), "failed", results.Failed(), "skipped", results.Skipped())
	if results.HasFailures() {
		slog.Warn("some tests failed")
		for _, pkg := range results.Packages {
			for _, tc := range pkg.Cases {
				if tc.Action == "fail" {
					slog.Warn("test failed", "package", pkg.Name, "test", tc.Name)
				}
			}
		}
	}
	if results.BuildError != "" {
		slog.Error("build error during tests", "buildError", results.BuildError)
	}

	var coverageResults *coverage.Results
	if cfg.Coverage && profilePath != "" && results.BuildError == "" {
		slog.Info("collecting coverage")
		covResults, err := coverage.Run(".", profilePath)
		if err != nil {
			slog.Error("failed to collect coverage", "err", err)
			return results, nil, fmt.Errorf("collect coverage: %w", err)
		}
		coverageResults = coverage.Filter(covResults, cfg.CoverageIgnore)
	}

	return results, coverageResults, nil
}

func isPackageArg(arg string) bool {
	return arg == "." || arg == "..." ||
		strings.HasPrefix(arg, "./") || strings.HasPrefix(arg, "../") ||
		strings.HasPrefix(arg, `.\`) || strings.HasPrefix(arg, `..\`) ||
		strings.HasSuffix(arg, "/...")
}

// insertPackagesBeforeArgs adds package patterns to go test arguments. When a
// -args token is present, packages must precede it because everything after it
// is passed to the test binary.
func insertPackagesBeforeArgs(args, packages []string) []string {
	if len(packages) == 0 {
		return args
	}
	out := make([]string, 0, len(args)+len(packages))
	inserted := false
	for _, arg := range args {
		if !inserted && arg == "-args" {
			out = append(out, packages...)
			inserted = true
		}
		out = append(out, arg)
	}
	if !inserted {
		out = append(out, packages...)
	}
	return out
}

// rerunBaseArgs returns the go test flags to reuse when rerunning failed
// tests: package patterns are dropped because reruns target explicit packages.
func rerunBaseArgs(args []string) []string {
	var out []string
	for i, arg := range args {
		if isPackageArg(arg) && !(i > 0 && strings.TrimLeft(args[i-1], "-") == "coverpkg") {
			continue
		}
		out = append(out, arg)
	}
	return out
}
