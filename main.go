package main

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

	"github.com/alecthomas/kong"

	"github.com/saintedlama/goship/v2/internal/action"
	"github.com/saintedlama/goship/v2/internal/check"
	"github.com/saintedlama/goship/v2/internal/config"
	"github.com/saintedlama/goship/v2/internal/export"
	"github.com/saintedlama/goship/v2/internal/report"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

var errTestsFailed = errors.New("tests failed")

type CLI struct {
	Dir              string                `short:"C" default:"." env:"WORKING_DIRECTORY" help:"Working directory to run tests in."`
	Format           string                `short:"f" default:"auto" env:"GOSHIP_FORMAT" help:"Live test output format (auto, pkgname, testname, dots, github, quiet)."`
	Reporter         string                `short:"o" default:"auto" env:"GOSHIP_REPORTER" help:"Stdout/CI reporter (auto, terminal, github, gitlab)."`
	Export           []string              `short:"e" default:"junit,cobertura,lcov" env:"GOSHIP_EXPORTS" help:"File exporters (junit, opentest, ctrf, tap, cobertura, lcov, coverprofile, jacoco, clover, all, none)."`
	ExportDir        string                `default:"reports" env:"GOSHIP_EXPORT_DIR" help:"Directory to write exported report files."`
	Coverage         bool                  `default:"true" negatable:"" env:"COVERAGE" help:"Collect and report statement coverage."`
	MinCoverage      float64               `name:"min-coverage" default:"0" env:"GOSHIP_MIN_COVERAGE" help:"Fail when total statement coverage is below this percentage (0 disables)."`
	RerunFails       int                   `name:"rerun-fails" default:"0" env:"GOSHIP_RERUN_FAILS" help:"Re-run failed tests up to N times; tests that then pass are reported as flaky (0 disables)."`
	Slowest          int                   `default:"5" env:"GOSHIP_SLOWEST" help:"Number of slowest tests to list in the summary (0 disables)."`
	Checks           []string              `name:"checks" default:"gofmt,vet,tidy" env:"GOSHIP_CHECKS" help:"Repository checks (default, all, gofmt, vet, tidy, staticcheck, deadcode; use none to disable)."`
	NoChecks         bool                  `name:"no-checks" help:"Disable repository checks."`
	CheckTools       map[string]check.Tool `kong:"-"`
	CoverageIgnore   []string              `name:"coverage-ignore" env:"GOSHIP_COVERAGE_IGNORE" help:"Package patterns to exclude from coverage (repeatable or comma-separated)."`
	PackageThreshold map[string]float64    `name:"package-threshold" env:"GOSHIP_PACKAGE_THRESHOLD" help:"Minimum statement coverage per package pattern (repeatable pkg=95; supports globs)."`
	NoColor          bool                  `env:"NO_COLOR" help:"Disable ANSI color output."`
	Verbose          bool                  `short:"v" default:"false" help:"Enable verbose diagnostic logging."`
	Version          kong.VersionFlag      `help:"Print version information."`
	Packages         []string              `name:"packages" env:"GOSHIP_PACKAGES" help:"Package patterns to test (default ./...)."`

	TestArgs []string `kong:"-"`
	RawArgs  bool     `kong:"-"`

	Runner func(action.Config) (action.Result, error) `kong:"-"`
	Getenv func(string) string                        `kong:"-"`
	Stdout io.Writer                                  `kong:"-"`
	Stderr io.Writer                                  `kong:"-"`
}

func (c *CLI) Run() error {
	level := slog.LevelError
	if c.Verbose {
		level = slog.LevelInfo
	}
	stderr := c.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(stderr, &slog.HandlerOptions{Level: level})))

	getenv := c.Getenv
	if getenv == nil {
		getenv = os.Getenv
	}
	runner := c.Runner
	if runner == nil {
		runner = action.Run
	}

	ghOutput := getenv("GITHUB_OUTPUT")
	if ghOutput != "" && !filepath.IsAbs(ghOutput) {
		if abs, err := filepath.Abs(ghOutput); err == nil {
			ghOutput = abs
		}
	}

	if c.MinCoverage < 0 || c.MinCoverage > 100 {
		return fmt.Errorf("--min-coverage must be between 0 and 100, got %g", c.MinCoverage)
	}
	if c.MinCoverage > 0 && !c.Coverage {
		return errors.New("--min-coverage requires coverage collection (remove --no-coverage)")
	}
	if len(c.PackageThreshold) > 0 && !c.Coverage {
		return errors.New("--package-threshold requires coverage collection (remove --no-coverage)")
	}
	for pattern, minimum := range c.PackageThreshold {
		if strings.TrimSpace(pattern) == "" {
			return errors.New("--package-threshold package pattern must not be empty")
		}
		if minimum < 0 || minimum > 100 {
			return fmt.Errorf("--package-threshold %s must be between 0 and 100, got %g", pattern, minimum)
		}
	}
	if c.RerunFails < 0 || c.Slowest < 0 {
		return errors.New("--rerun-fails and --slowest must not be negative")
	}

	checks, err := check.Normalize(c.Checks, c.CheckTools)
	if err != nil {
		return err
	}
	if c.NoChecks {
		checks = nil
	}

	modPath := report.ReadModulePath(c.Dir)

	env := report.DefaultEnv()
	env.NoColor = c.NoColor
	env.ModulePath = modPath
	if c.Stdout != nil {
		env.Out = c.Stdout
	}
	if c.Stderr != nil {
		env.Err = c.Stderr
	}

	fmtr, err := report.SelectFormatter(c.Format, env)
	if err != nil {
		return err
	}

	rep, err := report.Select(c.Reporter, env)
	if err != nil {
		return err
	}

	exporters, err := export.Resolve(c.Export)
	if err != nil {
		return err
	}

	res, err := runner(action.Config{
		WorkingDirectory: c.Dir,
		Coverage:         c.Coverage,
		TestArgs:         c.TestArgs,
		Packages:         normalizePackages(c.Packages),
		RawArgs:          c.RawArgs,
		Checks:           checks,
		CheckTools:       c.CheckTools,
		CoverageIgnore:   normalizePackages(c.CoverageIgnore),
		PackageThreshold: c.PackageThreshold,
		ModulePath:       modPath,
		Formatter:        fmtr,
		Reporter:         rep,
		ExportDir:        c.ExportDir,
		Exporters:        exporters,
		MinCoverage:      c.MinCoverage,
		RerunFails:       c.RerunFails,
		Slowest:          c.Slowest,
	})
	if err != nil {
		return err
	}
	if err := action.WriteGitHubOutputs(ghOutput, res); err != nil {
		return err
	}
	if !res.Passed() {
		return errTestsFailed
	}
	return nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	goshipArgs, testArgs, raw, err := splitArgs(args)
	if err != nil {
		fmt.Fprintf(stderr, "goship: %v\n", err)
		return 1
	}

	var cli CLI
	cli.Stdout = stdout
	cli.Stderr = stderr
	configPaths := config.Paths(goshipArgs, os.Getenv)
	checkTools, err := config.LoadChecks(configPaths)
	if err != nil {
		fmt.Fprintf(stderr, "goship: %v\n", err)
		return 1
	}
	cli.CheckTools = checkTools
	options := []kong.Option{
		kong.Name("goship"),
		kong.Description("Run Go tests, statement coverage, and repository checks with shipshape terminal, CI, and file reporting. Pass go test flags with --gotest-FLAG (for example --gotest-race) and package patterns with --packages."),
		kong.UsageOnError(),
		kong.Writers(stdout, stderr),
		kong.Vars{
			"version": fmt.Sprintf("goship %s (commit: %s, built: %s)", version, commit, date),
		},
	}
	if len(configPaths) > 0 {
		options = append(options, kong.Configuration(config.Loader, configPaths...))
	}
	parser, err := kong.New(&cli, options...)
	if err != nil {
		fmt.Fprintf(stderr, "goship: %v\n", err)
		return 1
	}
	ctx, err := parser.Parse(goshipArgs)
	if err != nil {
		var parseErr *kong.ParseError
		if errors.As(err, &parseErr) && parseErr.Context != nil {
			_ = parseErr.Context.PrintUsage(false)
			fmt.Fprintln(stdout)
		}
		parser.Errorf("%s", err)
		return 1
	}

	cli.TestArgs = testArgs
	cli.RawArgs = raw
	if raw && len(cli.Packages) > 0 {
		fmt.Fprintln(stderr, "goship: --packages cannot be combined with --")
		return 1
	}

	if err := ctx.Run(); err != nil {
		if !errors.Is(err, errTestsFailed) {
			fmt.Fprintf(stderr, "goship: %v\n", err)
		}
		return 1
	}
	return 0
}

// splitArgs separates GoShip arguments from go test arguments. Arguments
// prefixed with --gotest- are passed to go test with a single leading dash
// (e.g. --gotest-race becomes -race, --gotest-run=TestFoo becomes
// -run=TestFoo). --gotest-arg= passes a raw argument unchanged. A legacy
// bare -- passes every remaining argument through unchanged.
func splitArgs(args []string) (goshipArgs, testArgs []string, raw bool, err error) {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "--":
			rest := args[i+1:]
			if len(rest) == 0 {
				return goshipArgs, testArgs, false, nil
			}
			testArgs = append(testArgs, rest...)
			if err := validateTestArgs(testArgs); err != nil {
				return nil, nil, false, err
			}
			return goshipArgs, testArgs, true, nil
		case strings.HasPrefix(arg, "--gotest-arg="):
			testArgs = append(testArgs, strings.TrimPrefix(arg, "--gotest-arg="))
		case strings.HasPrefix(arg, "--gotest-"):
			name := strings.TrimPrefix(arg, "--gotest-")
			if name == "" {
				return nil, nil, false, errors.New("--gotest- requires a flag name")
			}
			testArgs = append(testArgs, "-"+name)
		default:
			goshipArgs = append(goshipArgs, arg)
		}
	}
	if err := validateTestArgs(testArgs); err != nil {
		return nil, nil, false, err
	}
	return goshipArgs, testArgs, false, nil
}

// validateTestArgs rejects flags that GoShip manages itself.
func validateTestArgs(args []string) error {
	for _, arg := range args {
		if arg == "-args" {
			break
		}
		switch {
		case arg == "-json" || strings.HasPrefix(arg, "-json="):
			return errors.New("-json is managed by goship")
		case arg == "-coverprofile" || strings.HasPrefix(arg, "-coverprofile="):
			return errors.New("-coverprofile is managed by goship; use --export coverprofile")
		}
	}
	return nil
}

// normalizePackages flattens comma-separated package patterns and drops empty
// values.
func normalizePackages(values []string) []string {
	var out []string
	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				out = append(out, part)
			}
		}
	}
	return out
}
