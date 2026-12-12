package report

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/saintedlama/goship/internal/coverage"
	"github.com/saintedlama/goship/internal/tester"
)

// Data holds the results collected from test and coverage runs.
type Data struct {
	Tests    *tester.Results
	Coverage *coverage.Results
	Streamed bool     // true when a live TestFormatter already printed test progress
	Exported []string // paths of exported report files written in this run

	Slowest     int     // number of slowest tests to list; 0 disables the section
	MinCoverage float64 // minimum total statement coverage percentage; 0 disables the gate
}

// Capabilities describes what output features the current environment supports.
type Capabilities struct {
	StepSummary bool // environment provides a Markdown step summary target
	Annotations bool // environment supports inline workflow error annotations
	Color       bool // output stream supports ANSI color codes
}

// Env captures environment inputs used for capability detection and output routing.
// Fields are injected so detection can be tested without mutating process state.
type Env struct {
	Getenv     func(string) string
	IsTTY      bool
	NoColor    bool
	ModulePath string
	Out        io.Writer
	Err        io.Writer
}

// DefaultEnv returns an Env wired to the current OS process.
func DefaultEnv() Env {
	return Env{
		Getenv:     os.Getenv,
		IsTTY:      isTerminal(os.Stdout),
		ModulePath: ReadModulePath("."),
		Out:        os.Stdout,
		Err:        os.Stderr,
	}
}

// ReadModulePath searches dir and its parent directories for go.mod and
// returns its declared module path, or "" if none is found.
func ReadModulePath(dir string) string {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		f, err := os.Open(filepath.Join(abs, "go.mod"))
		if err == nil {
			scanner := bufio.NewScanner(f)
			for scanner.Scan() {
				line := strings.TrimSpace(scanner.Text())
				if strings.HasPrefix(line, "module ") {
					mod := strings.TrimSpace(strings.TrimPrefix(line, "module "))
					if idx := strings.Index(mod, "//"); idx >= 0 {
						mod = strings.TrimSpace(mod[:idx])
					}
					f.Close()
					return mod
				}
			}
			f.Close()
			return ""
		}
		parent := filepath.Dir(abs)
		if parent == abs {
			return ""
		}
		abs = parent
	}
}

func isTerminal(f *os.File) bool {
	if f == nil {
		return false
	}
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	return (fi.Mode() & os.ModeCharDevice) != 0
}

func (e Env) env(key string) string {
	if e.Getenv == nil {
		return ""
	}
	return e.Getenv(key)
}

func (e Env) stdout() io.Writer {
	if e.Out != nil {
		return e.Out
	}
	return os.Stdout
}

// Reporter renders GoShip end-of-run results to stdout or CI consoles.
type Reporter interface {
	Name() string
	Report(data Data) error
}

// Provider inspects the environment and, if its required capabilities are
// present, constructs a Reporter.
type Provider struct {
	Name   string
	Detect func(env Env) (Reporter, bool)
	New    func(env Env) Reporter
}

// Registry holds ordered reporter providers so new CI or output reporters can
// be registered without changing caller code.
type Registry struct {
	providers []Provider
	fallback  Provider
}

// NewRegistry creates a Registry with a fallback provider used when no
// capability-specific provider matches.
func NewRegistry(fallback Provider, providers ...Provider) *Registry {
	return &Registry{
		providers: append([]Provider(nil), providers...),
		fallback:  fallback,
	}
}

// Register appends a new provider to the registry.
func (r *Registry) Register(p Provider) {
	r.providers = append(r.providers, p)
}

// Detect inspects env capabilities across registered providers in order and
// returns the first matching Reporter, or the fallback reporter otherwise.
func (r *Registry) Detect(env Env) Reporter {
	for _, p := range r.providers {
		if p.Detect != nil {
			if rep, ok := p.Detect(env); ok {
				return rep
			}
		}
	}
	return r.fallback.New(env)
}

// Select returns a Reporter by name ("auto" runs capability-based detection).
func (r *Registry) Select(name string, env Env) (Reporter, error) {
	norm := strings.ToLower(strings.TrimSpace(name))
	if norm == "" || norm == "auto" {
		return r.Detect(env), nil
	}
	if strings.EqualFold(r.fallback.Name, norm) {
		return r.fallback.New(env), nil
	}
	for _, p := range r.providers {
		if strings.EqualFold(p.Name, norm) && p.New != nil {
			return p.New(env), nil
		}
	}

	names := make([]string, 0, len(r.providers)+1)
	names = append(names, r.fallback.Name)
	for _, p := range r.providers {
		names = append(names, p.Name)
	}
	sort.Strings(names)
	return nil, fmt.Errorf("unknown reporter %q (available: auto, %s)", name, strings.Join(names, ", "))
}

// DefaultRegistry returns a Registry preconfigured with built-in reporters.
// Additional CI providers can be registered onto it without modifying callers.
func DefaultRegistry() *Registry {
	return NewRegistry(
		terminalProvider(),
		githubProvider(),
		gitlabProvider(),
	)
}

// Detect selects a Reporter using DefaultRegistry based on environment capabilities.
func Detect(env Env) Reporter {
	return DefaultRegistry().Detect(env)
}

// Select chooses a named Reporter (or "auto" for capability detection) from DefaultRegistry.
func Select(name string, env Env) (Reporter, error) {
	return DefaultRegistry().Select(name, env)
}

func packageCounts(pkg *tester.PackageResult) (passed, failed, skipped int) {
	for _, tc := range pkg.Cases {
		switch tc.Action {
		case "pass":
			passed++
		case "fail":
			failed++
		case "skip":
			skipped++
		}
	}
	return
}

func formatCounts(passed, failed, skipped int) string {
	var parts []string
	if failed > 0 {
		parts = append(parts, fmt.Sprintf("%d failed", failed))
	}
	if passed > 0 {
		parts = append(parts, fmt.Sprintf("%d passed", passed))
	}
	if skipped > 0 {
		parts = append(parts, fmt.Sprintf("%d skipped", skipped))
	}
	if len(parts) == 0 {
		return "—"
	}
	return strings.Join(parts, ", ")
}

func formatAlignedPackageCounts(passed, failed, skipped int) string {
	if failed == 0 && skipped == 0 {
		if passed == 0 {
			return strings.Repeat(" ", 9) + "—"
		}
		return fmt.Sprintf("%3d passed", passed)
	}
	s := formatCounts(passed, failed, skipped)
	if len(s) < 10 {
		return strings.Repeat(" ", 10-len(s)) + s
	}
	return s
}

func formatTestPackageLine(color bool, action string, elapsed float64, passed, failed, skipped int, short string) string {
	icon := styledActionIcon(color, action)
	dur := styleText(color, "2", fmt.Sprintf("%6.3fs", elapsed))
	counts := formatAlignedPackageCounts(passed, failed, skipped)
	return fmt.Sprintf("  %s  %s  %s  %s\n", icon, dur, counts, short)
}

func styledActionIcon(color bool, action string) string {
	switch action {
	case "pass":
		return styleText(color, "32", "✓")
	case "fail":
		return styleText(color, "31", "✗")
	case "skip":
		return styleText(color, "33", "-")
	default:
		return styleText(color, "2", "?")
	}
}

func actionLabel(action string) string {
	switch action {
	case "pass":
		return "PASS"
	case "fail":
		return "FAIL"
	case "skip":
		return "SKIP"
	default:
		return "?"
	}
}

// commonRoot finds the longest common slash-delimited prefix shared by all
// package names and returns a human-readable label (e.g. "github.com/foo/bar")
// and the raw prefix string to strip from each name (including trailing slash).
// Returns ("", "") when there is only one package or no common prefix.
func commonRoot(names []string) (label, prefix string) {
	if len(names) <= 1 {
		return "", ""
	}
	parts := strings.Split(names[0], "/")
	for _, name := range names[1:] {
		other := strings.Split(name, "/")
		i := 0
		for i < len(parts) && i < len(other) && parts[i] == other[i] {
			i++
		}
		parts = parts[:i]
	}
	if len(parts) == 0 {
		return "", ""
	}
	root := strings.Join(parts, "/")
	return root, root + "/"
}

// stripPrefix removes a known prefix from a package name. If the name equals
// the prefix root exactly (trailing slash stripped), it returns "." so the
// root package itself is still legible in tables.
func stripPrefix(name, prefix string) string {
	if prefix == "" {
		return name
	}
	if name == strings.TrimSuffix(prefix, "/") {
		return "."
	}
	trimmed := strings.TrimPrefix(name, prefix)
	if trimmed == "" || trimmed == name {
		return name
	}
	return trimmed
}
