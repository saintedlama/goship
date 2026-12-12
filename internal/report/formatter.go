package report

import (
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/saintedlama/goship/v2/internal/tester"
)

// TestFormatter renders live `go test -json` events while tests execute.
// Unlike Reporter (which summarizes final test and coverage results at the end),
// TestFormatter handles incremental events in real time.
type TestFormatter interface {
	Name() string
	Streamed() bool
	OnEvent(ev tester.Event)
	Done()
}

// SelectFormatter chooses a live TestFormatter by name ("auto" selects based on
// environment capabilities).
func SelectFormatter(name string, env Env) (TestFormatter, error) {
	norm := strings.ToLower(strings.TrimSpace(name))
	if norm == "" || norm == "auto" {
		if strings.EqualFold(env.env("GITHUB_ACTIONS"), "true") {
			return newGitHubFormatter(env), nil
		}
		return newPkgNameFormatter(env), nil
	}

	switch norm {
	case "pkgname":
		return newPkgNameFormatter(env), nil
	case "testname":
		return newTestNameFormatter(env), nil
	case "dots":
		return newDotsFormatter(env), nil
	case "github":
		return newGitHubFormatter(env), nil
	case "quiet":
		return quietFormatter{}, nil
	default:
		return nil, fmt.Errorf("unknown format %q (available: auto, pkgname, testname, dots, github, quiet)", name)
	}
}

func shortPackage(pkg, modulePath string) string {
	if modulePath == "" {
		return pkg
	}
	return stripPrefix(pkg, modulePath+"/")
}

type pkgCounts struct {
	passed  int
	failed  int
	skipped int
	output  []string
}

// quietFormatter suppresses live output so only the end-of-run Reporter writes.
type quietFormatter struct{}

func (quietFormatter) Name() string         { return "quiet" }
func (quietFormatter) Streamed() bool       { return false }
func (quietFormatter) OnEvent(tester.Event) {}
func (quietFormatter) Done()                {}

// pkgNameFormatter streams one summary line per package as each package finishes.
type pkgNameFormatter struct {
	out           io.Writer
	modulePath    string
	color         bool
	tty           bool
	pkgs          map[string]*pkgCounts
	inFlight      string
	headerPrinted bool
	printed       bool
}

func newPkgNameFormatter(env Env) *pkgNameFormatter {
	return &pkgNameFormatter{
		out:        env.stdout(),
		modulePath: env.ModulePath,
		color:      supportsColor(env),
		tty:        env.IsTTY && !strings.EqualFold(env.env("TERM"), "dumb"),
		pkgs:       make(map[string]*pkgCounts),
	}
}

func (f *pkgNameFormatter) Name() string   { return "pkgname" }
func (f *pkgNameFormatter) Streamed() bool { return f.headerPrinted || f.printed }

func (f *pkgNameFormatter) ensureHeader() {
	if !f.headerPrinted {
		fmt.Fprintf(f.out, "%s\n", styleText(f.color, "1", "Tests"))
		f.headerPrinted = true
	}
}

func (f *pkgNameFormatter) OnEvent(ev tester.Event) {
	pc, ok := f.pkgs[ev.Package]
	if !ok {
		pc = &pkgCounts{}
		f.pkgs[ev.Package] = pc
	}

	if ev.Test != "" {
		switch ev.Action {
		case "pass":
			pc.passed++
		case "fail":
			pc.failed++
		case "skip":
			pc.skipped++
		}
		return
	}

	switch ev.Action {
	case "start", "run":
		if f.tty && ev.Package != "" {
			f.ensureHeader()
			f.clearStatus()
			short := shortPackage(ev.Package, f.modulePath)
			f.inFlight = short
			fmt.Fprintf(f.out, "\r    %s", styleText(f.color, "2", short+"..."))
		}
	case "pass", "fail", "skip":
		f.ensureHeader()
		f.clearStatus()
		short := shortPackage(ev.Package, f.modulePath)
		fmt.Fprint(f.out, formatTestPackageLine(f.color, ev.Action, ev.Elapsed, pc.passed, pc.failed, pc.skipped, short))
		f.printed = true
	}
}

func (f *pkgNameFormatter) Done() {
	f.clearStatus()
	if f.headerPrinted || f.printed {
		fmt.Fprintln(f.out)
	}
}

func (f *pkgNameFormatter) clearStatus() {
	if f.tty && f.inFlight != "" {
		fmt.Fprint(f.out, "\r\x1b[K")
		f.inFlight = ""
	}
}

// testNameFormatter streams one line per test case as each test completes.
type testNameFormatter struct {
	out           io.Writer
	modulePath    string
	color         bool
	hasCases      map[string]bool
	headerPrinted bool
	printed       bool
}

func newTestNameFormatter(env Env) *testNameFormatter {
	return &testNameFormatter{
		out:        env.stdout(),
		modulePath: env.ModulePath,
		color:      supportsColor(env),
		hasCases:   make(map[string]bool),
	}
}

func (f *testNameFormatter) Name() string   { return "testname" }
func (f *testNameFormatter) Streamed() bool { return f.headerPrinted || f.printed }

func (f *testNameFormatter) ensureHeader() {
	if !f.headerPrinted {
		fmt.Fprintf(f.out, "%s\n", styleText(f.color, "1", "Tests"))
		f.headerPrinted = true
	}
}

func (f *testNameFormatter) OnEvent(ev tester.Event) {
	short := shortPackage(ev.Package, f.modulePath)
	if ev.Test != "" {
		switch ev.Action {
		case "pass", "fail", "skip":
			f.ensureHeader()
			f.hasCases[ev.Package] = true
			dur := styleText(f.color, "2", fmt.Sprintf("%6.3fs", ev.Elapsed))
			name := ev.Test
			if ev.Action == "fail" {
				name = styleText(f.color, "31", name)
			}
			fmt.Fprintf(f.out, "  %s  %s  %s  %s\n", styledActionIcon(f.color, ev.Action), dur, styleText(f.color, "2", short), name)
			f.printed = true
		}
		return
	}

	if ev.Action == "fail" && !f.hasCases[ev.Package] {
		f.ensureHeader()
		dur := styleText(f.color, "2", fmt.Sprintf("%6.3fs", ev.Elapsed))
		fmt.Fprintf(f.out, "  %s  %s  %s\n", styledActionIcon(f.color, ev.Action), dur, styleText(f.color, "31", short))
		f.printed = true
	}
}

func (f *testNameFormatter) Done() {
	if f.headerPrinted || f.printed {
		fmt.Fprintln(f.out)
	}
}

// dotsFormatter renders compact progress symbols (./F/S) as tests finish.
type dotsFormatter struct {
	out           io.Writer
	color         bool
	col           int
	headerPrinted bool
}

func newDotsFormatter(env Env) *dotsFormatter {
	return &dotsFormatter{
		out:   env.stdout(),
		color: supportsColor(env),
	}
}

func (f *dotsFormatter) Name() string   { return "dots" }
func (f *dotsFormatter) Streamed() bool { return f.headerPrinted }

func (f *dotsFormatter) ensureHeader() {
	if !f.headerPrinted {
		fmt.Fprintf(f.out, "%s\n", styleText(f.color, "1", "Tests"))
		f.headerPrinted = true
	}
}

func (f *dotsFormatter) OnEvent(ev tester.Event) {
	if ev.Test == "" {
		return
	}
	var sym string
	switch ev.Action {
	case "pass":
		sym = styleText(f.color, "32", ".")
	case "fail":
		sym = styleText(f.color, "31", "F")
	case "skip":
		sym = styleText(f.color, "33", "S")
	default:
		return
	}
	f.ensureHeader()
	if f.col == 0 {
		fmt.Fprint(f.out, "  ")
	}
	fmt.Fprint(f.out, sym)
	f.col++
	if f.col >= 60 {
		fmt.Fprintln(f.out)
		f.col = 0
	}
}

func (f *dotsFormatter) Done() {
	if f.col > 0 {
		fmt.Fprintln(f.out)
		fmt.Fprintln(f.out)
		f.col = 0
	} else if f.headerPrinted {
		fmt.Fprintln(f.out)
	}
}

// githubFormatter emits collapsible ::group:: blocks per package for GitHub Actions logs.
type githubFormatter struct {
	out        io.Writer
	modulePath string
	pkgs       map[string]*pkgCounts
}

func newGitHubFormatter(env Env) *githubFormatter {
	out := env.Out
	if out == nil {
		out = os.Stdout
	}
	return &githubFormatter{
		out:        out,
		modulePath: env.ModulePath,
		pkgs:       make(map[string]*pkgCounts),
	}
}

func (f *githubFormatter) Name() string   { return "github" }
func (f *githubFormatter) Streamed() bool { return true }

func (f *githubFormatter) OnEvent(ev tester.Event) {
	pc, ok := f.pkgs[ev.Package]
	if !ok {
		pc = &pkgCounts{}
		f.pkgs[ev.Package] = pc
	}

	if ev.Action == "output" && ev.Output != "" {
		pc.output = append(pc.output, ev.Output)
		return
	}

	if ev.Test != "" {
		switch ev.Action {
		case "pass":
			pc.passed++
		case "fail":
			pc.failed++
		case "skip":
			pc.skipped++
		}
		return
	}

	switch ev.Action {
	case "pass", "skip":
		short := shortPackage(ev.Package, f.modulePath)
		counts := formatCounts(pc.passed, pc.failed, pc.skipped)
		fmt.Fprintf(f.out, "::group::%s %s (%s, %.3fs)\n", githubStatus(ev.Action), short, counts, ev.Elapsed)
		for _, line := range pc.output {
			fmt.Fprint(f.out, line)
		}
		fmt.Fprintln(f.out, "::endgroup::")
	case "fail":
		short := shortPackage(ev.Package, f.modulePath)
		counts := formatCounts(pc.passed, pc.failed, pc.skipped)
		fmt.Fprintf(f.out, "%s %s (%s, %.3fs)\n", githubStatus(ev.Action), short, counts, ev.Elapsed)
		for _, line := range pc.output {
			fmt.Fprint(f.out, line)
		}
	}
}

func (f *githubFormatter) Done() {}

func styleText(enabled bool, code, s string) string {
	if !enabled {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}
