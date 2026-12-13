package report

import (
	"fmt"
	"io"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/saintedlama/goship/v2/internal/check"
	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

// TerminalReporter renders human-friendly output for interactive terminals
// and fallback CI environments without dedicated reporters.
type TerminalReporter struct {
	Capabilities Capabilities
	Out          io.Writer
}

func terminalProvider() Provider {
	return Provider{
		Name: "terminal",
		New: func(env Env) Reporter {
			return &TerminalReporter{
				Capabilities: Capabilities{
					Color: supportsColor(env),
				},
				Out: env.stdout(),
			}
		},
	}
}

func supportsColor(env Env) bool {
	if env.NoColor || env.env("NO_COLOR") != "" || strings.EqualFold(env.env("TERM"), "dumb") {
		return false
	}
	if env.env("FORCE_COLOR") != "" || env.env("CLICOLOR_FORCE") != "" || strings.EqualFold(env.env("GITLAB_CI"), "true") {
		return true
	}
	return env.IsTTY
}

func (t *TerminalReporter) Name() string {
	return "terminal"
}

func (t *TerminalReporter) Report(data Data) error {
	out := t.Out
	if out == nil {
		out = os.Stdout
	}
	_, err := fmt.Fprint(out, t.render(data))
	return err
}

func (t *TerminalReporter) render(data Data) string {
	var b strings.Builder

	if len(data.Checks) > 0 {
		t.renderChecks(&b, data.Checks)
	}
	if data.Tests != nil {
		t.renderTests(&b, data.Tests, data.Streamed, data.Slowest)
	}
	if data.Coverage != nil {
		if b.Len() > 0 {
			fmt.Fprintln(&b)
		}
		t.renderCoverage(&b, data.Coverage, data.MinCoverage)
	}
	t.renderFooter(&b, data)

	return b.String()
}

func (t *TerminalReporter) renderChecks(b *strings.Builder, checks []check.Result) {
	fmt.Fprintf(b, "%s\n", t.bold("Checks"))
	for _, result := range checks {
		icon := t.green("✓")
		if !result.Passed {
			icon = t.red("✗")
		}
		fmt.Fprintf(b, "  %s %s\n", icon, result.Name)
		if !result.Passed && result.Output != "" {
			for _, line := range strings.Split(strings.TrimSpace(result.Output), "\n") {
				fmt.Fprintf(b, "      %s\n", line)
			}
		}
	}
	fmt.Fprintln(b)
}

func (t *TerminalReporter) renderTests(b *strings.Builder, results *tester.Results, streamed bool, slowest int) {
	pkgNames := make([]string, len(results.Packages))
	for i, p := range results.Packages {
		pkgNames[i] = p.Name
	}
	_, prefix := commonRoot(pkgNames)

	if !streamed {
		fmt.Fprintf(b, "%s\n", t.bold("Tests"))
		if len(results.Packages) > 0 {
			for _, pkg := range results.Packages {
				p, f, s := packageCounts(pkg)
				short := stripPrefix(pkg.Name, prefix)
				b.WriteString(formatTestPackageLine(t.Capabilities.Color, pkg.Action, pkg.Elapsed, p, f, s, short))
			}
			fmt.Fprintln(b)
		}
	}

	var failedCases []failedCase
	for _, pkg := range results.Packages {
		for _, tc := range pkg.Cases {
			if tc.Action == "fail" {
				failedCases = append(failedCases, failedCase{pkg: pkg, tc: tc})
			}
		}
	}

	if len(failedCases) > 0 {
		fmt.Fprintf(b, "  %s\n", t.red(t.bold("Failed Tests")))
		for _, fc := range failedCases {
			fmt.Fprintf(b, "\n    %s %s %s\n",
				t.red("✗"),
				t.bold(fc.tc.Name),
				t.dim(fmt.Sprintf("(%s, %.3fs)", fc.pkg.Name, fc.tc.Elapsed)),
			)
			for _, line := range cleanTestOutput(fc.tc.Output, fc.tc.Name) {
				fmt.Fprintf(b, "      %s\n", line)
			}
		}
		fmt.Fprintln(b)
	}

	if results.BuildError != "" {
		fmt.Fprintf(b, "  %s\n", t.red(t.bold("Build Output")))
		for _, line := range strings.Split(strings.TrimSpace(results.BuildError), "\n") {
			fmt.Fprintf(b, "    %s\n", line)
		}
		fmt.Fprintln(b)
	}

	if flaky := results.FlakyTests(); len(flaky) > 0 {
		fmt.Fprintf(b, "  %s\n", t.yellow(t.bold("Flaky Tests")))
		for _, ft := range flaky {
			fmt.Fprintf(b, "    %s %s %s\n",
				t.yellow("~"),
				t.bold(ft.Case.Name),
				t.dim(fmt.Sprintf("(%s, %s)", stripPrefix(ft.Package, prefix), flakyDescription(ft))),
			)
		}
		fmt.Fprintln(b)
	}

	if slow := results.Slowest(slowest); len(slow) > 0 {
		fmt.Fprintf(b, "  %s\n", t.bold("Slowest Tests"))
		for _, st := range slow {
			name, pkg := slowParts(st, prefix)
			fmt.Fprintf(b, "    %s  %s %s\n", t.dim(fmt.Sprintf("%7.3fs", st.Elapsed)), name, t.dim("("+pkg+")"))
		}
		fmt.Fprintln(b)
	}

	passed := results.Passed()
	failed := results.Failed()
	skipped := results.Skipped()
	total := passed + failed + skipped

	fmt.Fprintf(b, "  %s\n", t.bold("Summary"))
	if results.BuildError != "" {
		fmt.Fprintf(b, "    %s\n", t.red("build failed"))
		return
	}

	passedStr := fmt.Sprintf("%d passed", passed)
	if passed > 0 {
		passedStr = t.green(passedStr)
	}
	failedStr := fmt.Sprintf("%d failed", failed)
	if failed > 0 {
		failedStr = t.red(failedStr)
	}
	skippedStr := fmt.Sprintf("%d skipped", skipped)
	if skipped > 0 {
		skippedStr = t.yellow(skippedStr)
	}

	summary := fmt.Sprintf("%d total, %s, %s, %s", total, passedStr, failedStr, skippedStr)
	if flaky := results.Flaky(); flaky > 0 {
		summary += ", " + t.yellow(fmt.Sprintf("%d flaky", flaky))
	}
	fmt.Fprintf(b, "    %s\n", summary)
}

func cleanTestOutput(lines []string, testName string) []string {
	var out []string
	runPrefix := "=== RUN   " + testName
	failPrefix := "--- FAIL: " + testName
	for _, raw := range lines {
		line := strings.TrimRight(raw, "\r\n")
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || trimmed == runPrefix || strings.HasPrefix(trimmed, failPrefix) {
			continue
		}
		out = append(out, strings.TrimLeft(line, " \t"))
	}
	if len(out) == 0 {
		for _, raw := range lines {
			if s := strings.TrimRight(raw, "\r\n"); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func (t *TerminalReporter) renderCoverage(b *strings.Builder, results *coverage.Results, minCoverage float64) {
	pkgNames := make([]string, len(results.Packages))
	for i, p := range results.Packages {
		pkgNames[i] = p.Name
	}
	_, prefix := commonRoot(pkgNames)

	fmt.Fprintf(b, "%s\n", t.bold("Statement Coverage"))

	if len(results.Packages) > 0 {
		type covEntry struct {
			short string
			pkg   *coverage.PackageCoverage
			stmts string
		}
		entries := make([]covEntry, len(results.Packages))
		maxLen := 0
		maxStmtLen := 0
		for i, pkg := range results.Packages {
			short := stripPrefix(pkg.Name, prefix)
			stmts := ""
			if pkg.Total > 0 {
				stmts = fmt.Sprintf("%d/%d stmts", pkg.Covered, pkg.Total)
			}
			entries[i] = covEntry{short: short, pkg: pkg, stmts: stmts}
			if len(short) > maxLen {
				maxLen = len(short)
			}
			if len(stmts) > maxStmtLen {
				maxStmtLen = len(stmts)
			}
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].short < entries[j].short
		})

		for _, e := range entries {
			bar := t.colorCoverage(e.pkg.Percent, coverageBar(e.pkg.Percent, 12))
			pct := t.colorCoverage(e.pkg.Percent, fmt.Sprintf("%5.1f%%", e.pkg.Percent))
			if maxStmtLen > 0 {
				fmt.Fprintf(b, "  %-*s  %s  %s  %-*s\n", maxLen, e.short, bar, pct, maxStmtLen, e.stmts)
			} else {
				fmt.Fprintf(b, "  %-*s  %s  %s\n", maxLen, e.short, bar, pct)
			}
		}
		fmt.Fprintln(b)
	}

	fmt.Fprintf(b, "  %s\n", t.bold("Summary"))
	if covered, total := coverageStatements(results); total > 0 {
		fmt.Fprintf(b, "    %d package(s), %d/%d statements, %.1f%%\n", len(results.Packages), covered, total, results.Total)
	} else {
		fmt.Fprintf(b, "    %d package(s), %.1f%% statements\n", len(results.Packages), results.Total)
	}
	if enabled, ok := coverageGate(Data{Coverage: results, MinCoverage: minCoverage}); enabled {
		if minCoverage > 0 {
			text := gateText(Data{Coverage: results, MinCoverage: minCoverage})
			if ok {
				text = t.green(text)
			} else {
				text = t.red(text)
			}
			fmt.Fprintf(b, "    %s\n", text)
		}
		if len(results.PackageThresholds) > 0 {
			if len(results.ThresholdFailures) == 0 {
				fmt.Fprintf(b, "    %s\n", t.green("package thresholds: passed"))
			} else {
				fmt.Fprintf(b, "    %s\n", t.red("Package thresholds failed:"))
				for _, failure := range results.ThresholdFailures {
					fmt.Fprintf(b, "      %s\n", t.red(failure.Message()))
				}
			}
		}
	}
}

func coverageBar(pct float64, width int) string {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	filled := int(math.Round(pct / 100 * float64(width)))
	if filled > width {
		filled = width
	}
	return strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
}

func (t *TerminalReporter) renderFooter(b *strings.Builder, data Data) {
	failed := data.Tests != nil && (data.Tests.HasFailures() || data.Tests.BuildError != "")
	checksFailed := checksFailed(data.Checks)
	_, gateOK := coverageGate(data)
	if !failed && !checksFailed && gateOK {
		return
	}
	if b.Len() > 0 {
		fmt.Fprintln(b)
	}
	if failed {
		fmt.Fprintf(b, "%s\n", t.red(t.bold("Tests failed")))
	}
	if checksFailed {
		fmt.Fprintf(b, "%s\n", t.red(t.bold("Checks failed")))
	}
	if !gateOK {
		fmt.Fprintf(b, "%s\n", t.red(t.bold("Statement coverage below minimum")))
	}
}

func (t *TerminalReporter) colorCoverage(pct float64, s string) string {
	switch {
	case pct >= 80:
		return t.green(s)
	case pct >= 60:
		return t.yellow(s)
	default:
		return t.red(s)
	}
}

func (t *TerminalReporter) style(code, s string) string {
	if !t.Capabilities.Color {
		return s
	}
	return "\x1b[" + code + "m" + s + "\x1b[0m"
}

func (t *TerminalReporter) bold(s string) string   { return t.style("1", s) }
func (t *TerminalReporter) dim(s string) string    { return t.style("2", s) }
func (t *TerminalReporter) red(s string) string    { return t.style("31", s) }
func (t *TerminalReporter) green(s string) string  { return t.style("32", s) }
func (t *TerminalReporter) yellow(s string) string { return t.style("33", s) }
