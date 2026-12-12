package main

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/alecthomas/kong"

	"github.com/saintedlama/goship/internal/action"
	"github.com/saintedlama/goship/internal/export"
	"github.com/saintedlama/goship/internal/report"
)

var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

var errTestsFailed = errors.New("tests failed")

type CLI struct {
	Dir         string           `short:"C" default:"." env:"WORKING_DIRECTORY" help:"Working directory to run tests in."`
	Format      string           `short:"f" default:"auto" env:"GOSHIP_FORMAT" help:"Live test output format (auto, pkgname, testname, dots, github, quiet)."`
	Reporter    string           `short:"o" default:"auto" env:"GOSHIP_REPORTER" help:"Stdout/CI reporter (auto, terminal, github, gitlab)."`
	Export      []string         `short:"e" default:"junit,cobertura,lcov" env:"GOSHIP_EXPORTS" help:"File exporters (junit, opentest, ctrf, tap, cobertura, lcov, coverprofile, jacoco, clover, all, none)."`
	ExportDir   string           `default:"reports" env:"GOSHIP_EXPORT_DIR" help:"Directory to write exported report files."`
	Coverage    bool             `default:"true" negatable:"" env:"COVERAGE" help:"Collect and report statement coverage."`
	MinCoverage float64          `name:"min-coverage" default:"0" env:"GOSHIP_MIN_COVERAGE" help:"Fail when total statement coverage is below this percentage (0 disables)."`
	RerunFails  int              `name:"rerun-fails" default:"0" env:"GOSHIP_RERUN_FAILS" help:"Re-run failed tests up to N times; tests that then pass are reported as flaky (0 disables)."`
	Slowest     int              `default:"5" env:"GOSHIP_SLOWEST" help:"Number of slowest tests to list in the summary (0 disables)."`
	NoColor     bool             `env:"NO_COLOR" help:"Disable ANSI color output."`
	Verbose     bool             `short:"v" default:"false" help:"Enable verbose diagnostic logging."`
	Version     kong.VersionFlag `help:"Print version information."`
	Args        []string         `arg:"" optional:"" help:"Extra arguments passed through to go test (use after --)."`
}

func (c *CLI) Run() error {
	level := slog.LevelError
	if c.Verbose {
		level = slog.LevelInfo
	}
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))

	ghOutput := os.Getenv("GITHUB_OUTPUT")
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
	if c.RerunFails < 0 || c.Slowest < 0 {
		return errors.New("--rerun-fails and --slowest must not be negative")
	}

	modPath := report.ReadModulePath(c.Dir)

	env := report.DefaultEnv()
	env.NoColor = c.NoColor
	env.ModulePath = modPath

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

	res, err := action.Run(action.Config{
		WorkingDirectory: c.Dir,
		Coverage:         c.Coverage,
		TestArgs:         c.Args,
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
	var cli CLI
	ctx := kong.Parse(&cli,
		kong.Name("goship"),
		kong.Description("Run Go tests and coverage with shipshape terminal, CI, and file reporting."),
		kong.UsageOnError(),
		kong.Vars{
			"version": fmt.Sprintf("goship %s (commit: %s, built: %s)", version, commit, date),
		},
	)
	if err := ctx.Run(); err != nil {
		if !errors.Is(err, errTestsFailed) {
			fmt.Fprintf(os.Stderr, "goship: %v\n", err)
		}
		os.Exit(1)
	}
}
