package report

import (
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/saintedlama/goship/v2/internal/check"
	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

// GitHubReporter renders GitHub Step Summary Markdown and GitHub workflow
// annotations when running in GitHub Actions.
type GitHubReporter struct {
	SummaryPath  string
	Capabilities Capabilities
	Out          io.Writer
}

func githubProvider() Provider {
	return Provider{
		Name: "github",
		Detect: func(env Env) (Reporter, bool) {
			isGHA := strings.EqualFold(env.env("GITHUB_ACTIONS"), "true")
			summaryPath := env.env("GITHUB_STEP_SUMMARY")
			if !isGHA && summaryPath == "" {
				return nil, false
			}
			return &GitHubReporter{
				SummaryPath: summaryPath,
				Capabilities: Capabilities{
					StepSummary: summaryPath != "",
					Annotations: isGHA,
				},
				Out: env.stdout(),
			}, true
		},
		New: func(env Env) Reporter {
			summaryPath := env.env("GITHUB_STEP_SUMMARY")
			return &GitHubReporter{
				SummaryPath: summaryPath,
				Capabilities: Capabilities{
					StepSummary: summaryPath != "",
					Annotations: strings.EqualFold(env.env("GITHUB_ACTIONS"), "true"),
				},
				Out: env.stdout(),
			}
		},
	}
}

func (g *GitHubReporter) Name() string {
	return "github"
}

func (g *GitHubReporter) Report(data Data) error {
	md := buildGitHubMarkdown(data)

	out := g.Out
	if out == nil {
		out = os.Stdout
	}

	if g.SummaryPath == "" {
		if _, err := fmt.Fprint(out, md); err != nil {
			return err
		}
	} else {
		f, err := os.OpenFile(g.SummaryPath, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o600)
		if err != nil {
			return fmt.Errorf("open GITHUB_STEP_SUMMARY: %w", err)
		}
		defer f.Close()

		if _, err := fmt.Fprint(f, md); err != nil {
			return err
		}
	}

	if g.Capabilities.Annotations {
		writeGitHubAnnotations(out, data)
	}
	return writeGitHubLogSummary(out, data)
}

// writeGitHubLogSummary prints one compact line for the job log. The detailed
// tables remain in the GitHub Step Summary; this line keeps the log endpoint
// useful without duplicating per-test output.
func writeGitHubLogSummary(w io.Writer, data Data) error {
	var parts []string

	if len(data.Checks) > 0 {
		status := "passed"
		if checksFailed(data.Checks) {
			status = "failed"
		}
		parts = append(parts, "Checks: "+status)
	}

	if data.Tests != nil {
		switch {
		case data.Tests.BuildError != "":
			parts = append(parts, "Tests: build failed")
		default:
			passed := data.Tests.Passed()
			failed := data.Tests.Failed()
			skipped := data.Tests.Skipped()
			total := passed + failed + skipped
			if total == 0 {
				parts = append(parts, "Tests: none")
			} else {
				line := fmt.Sprintf("Tests: %d/%d passed", passed, total)
				if failed > 0 {
					line += fmt.Sprintf(" (%d failed)", failed)
				}
				if skipped > 0 {
					line += fmt.Sprintf(" (%d skipped)", skipped)
				}
				if flaky := data.Tests.Flaky(); flaky > 0 {
					line += fmt.Sprintf(" (%d flaky)", flaky)
				}
				parts = append(parts, line)
			}
		}
	}

	if data.Coverage != nil {
		line := fmt.Sprintf("Coverage: %.1f%%", data.Coverage.Total)
		if enabled, ok := coverageGate(data); enabled {
			if data.MinCoverage > 0 {
				status := "passed"
				if !ok {
					status = "failed"
				}
				line += fmt.Sprintf(" (min %.1f%%: %s)", data.MinCoverage, status)
			}
			if len(data.Coverage.PackageThresholds) > 0 {
				status := "passed"
				if len(data.Coverage.ThresholdFailures) > 0 {
					status = "failed"
				}
				line += fmt.Sprintf(" (package thresholds: %s)", status)
			}
		}
		parts = append(parts, line)
	}

	if len(parts) == 0 {
		return nil
	}
	_, err := fmt.Fprintln(w, strings.Join(parts, " | "))
	return err
}

func buildGitHubMarkdown(data Data) string {
	var sb strings.Builder

	sb.WriteString(buildSummaryMarkdown(data))

	if len(data.Checks) > 0 {
		sb.WriteString("\n")
		sb.WriteString(buildChecksMarkdown(data.Checks))
	}
	if data.Tests != nil {
		sb.WriteString("\n")
		sb.WriteString(buildTestMarkdown(data.Tests, data.Slowest))
	}
	if data.Coverage != nil {
		sb.WriteString("\n")
		sb.WriteString(buildCoverageMarkdown(data.Coverage, data.MinCoverage))
	}
	if len(data.Exported) > 0 {
		sb.WriteString("\n## 📦 Reports\n\n")
		for _, report := range data.Exported {
			fmt.Fprintf(&sb, "- `%s`\n", report)
		}
	}

	return sb.String()
}

func writeGitHubAnnotations(w io.Writer, data Data) {
	if data.Coverage != nil && data.MinCoverage > 0 && data.Coverage.Total < data.MinCoverage {
		fmt.Fprintf(w, "::error title=❌ Statement coverage below minimum::%s\n",
			escapeAnnotationData(fmt.Sprintf("Total statement coverage %.1f%% is below the required %.1f%%", data.Coverage.Total, data.MinCoverage)))
	}
	if data.Coverage != nil {
		for _, failure := range data.Coverage.ThresholdFailures {
			fmt.Fprintf(w, "::error title=❌ Package coverage below minimum::%s\n",
				escapeAnnotationData(failure.Message()))
		}
	}
	remaining := maxCheckAnnotations
	for _, result := range data.Checks {
		if result.Passed {
			continue
		}
		if remaining <= 0 {
			break
		}
		remaining -= writeCheckAnnotations(w, result, remaining)
	}
	if data.Tests == nil {
		return
	}
	for _, ft := range data.Tests.FlakyTests() {
		title := fmt.Sprintf("%s %s", ft.Package, ft.Case.Name)
		fmt.Fprintf(w, "::warning title=%s::%s\n", escapeAnnotationProp("⚠️ Flaky test "+title),
			escapeAnnotationData(fmt.Sprintf("Test %s failed initially but %s", ft.Case.Name, flakyDescription(ft))))
	}
	if data.Tests.BuildError != "" {
		fmt.Fprintf(w, "::error title=❌ go test build failed::%s\n", escapeAnnotationData(data.Tests.BuildError))
	}
	for _, pkg := range data.Tests.Packages {
		for _, tc := range pkg.Cases {
			if tc.Action == "fail" {
				msg := strings.TrimSpace(strings.Join(tc.Output, ""))
				if msg == "" {
					msg = fmt.Sprintf("Test %s failed", tc.Name)
				}
				title := fmt.Sprintf("%s %s", pkg.Name, tc.Name)
				fmt.Fprintf(w, "::error title=❌ %s::%s\n", escapeAnnotationProp(title), escapeAnnotationData(msg))
			}
		}
	}
}

func writeCheckAnnotations(w io.Writer, result check.Result, limit int) int {
	emitted := 0
	for _, diagnostic := range result.Diagnostics {
		if emitted >= limit {
			return emitted
		}
		path := annotationPath(diagnostic.Path)
		if path == "" {
			continue
		}
		props := fmt.Sprintf("file=%s,line=%d", escapeAnnotationProp(path), diagnostic.Line)
		if diagnostic.Column > 0 {
			props += fmt.Sprintf(",col=%d", diagnostic.Column)
		}
		props += ",title=" + escapeAnnotationProp(result.Name)
		fmt.Fprintf(w, "::error %s::%s\n", props, escapeAnnotationData(diagnostic.Message))
		emitted++
	}
	if emitted > 0 {
		return emitted
	}
	msg := result.Output
	if msg == "" {
		msg = fmt.Sprintf("%s check failed", result.Name)
	}
	fmt.Fprintf(w, "::error title=❌ %s check failed::%s\n", result.Name, escapeAnnotationData(msg))
	return 1
}

const maxCheckAnnotations = 10

func annotationPath(file string) string {
	if file == "" {
		return ""
	}
	file = filepath.FromSlash(file)
	if filepath.IsAbs(file) {
		workspace := os.Getenv("GITHUB_WORKSPACE")
		if workspace == "" {
			return ""
		}
		rel, err := filepath.Rel(workspace, file)
		if err != nil || strings.HasPrefix(rel, "..") {
			return ""
		}
		return filepath.ToSlash(rel)
	}
	if workspace := os.Getenv("GITHUB_WORKSPACE"); workspace != "" {
		if cwd, err := os.Getwd(); err == nil {
			if rel, err := filepath.Rel(workspace, filepath.Join(cwd, file)); err == nil && !strings.HasPrefix(rel, "..") {
				return filepath.ToSlash(rel)
			}
		}
	}
	return filepath.ToSlash(filepath.Clean(file))
}

func githubStatus(action string) string {
	switch action {
	case "pass":
		return "✅"
	case "fail":
		return "❌"
	case "skip":
		return "⏭️"
	default:
		return "❔"
	}
}

func githubCoverageSquare(pct float64) string {
	switch {
	case pct >= 80:
		return "🟩"
	case pct >= 60:
		return "🟨"
	default:
		return "🟥"
	}
}

// githubCoverageBar renders a GitHub-friendly coverage bar. HTML styling is
// stripped by GitHub's Markdown sanitizer, so emoji squares are used for
// covered slots and em spaces for empty slots.
func githubCoverageBar(pct float64, width int) string {
	if width <= 0 {
		return ""
	}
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
	return strings.Repeat(githubCoverageSquare(pct), filled) + strings.Repeat("&emsp;", width-filled)
}

func escapeAnnotationData(s string) string {
	s = strings.ReplaceAll(s, "%", "%25")
	s = strings.ReplaceAll(s, "\r", "%0D")
	s = strings.ReplaceAll(s, "\n", "%0A")
	return s
}

func escapeAnnotationProp(s string) string {
	s = escapeAnnotationData(s)
	s = strings.ReplaceAll(s, ":", "%3A")
	s = strings.ReplaceAll(s, ",", "%2C")
	return s
}

// buildSummaryMarkdown creates a concise summary block for test and statement
// coverage results.
func buildSummaryMarkdown(data Data) string {
	testResults, coverageResults := data.Tests, data.Coverage
	var sb strings.Builder
	sb.WriteString("# 🚢 GoShip Summary\n\n")

	var lines []string
	if len(data.Checks) > 0 {
		status := "PASS"
		if checksFailed(data.Checks) {
			status = "FAIL"
		}
		names := make([]string, len(data.Checks))
		for i, result := range data.Checks {
			names[i] = result.Name
		}
		lines = append(lines, fmt.Sprintf("🧹 **Checks:** %s — %s", status, strings.Join(names, ", ")))
	}
	if testResults != nil {
		status := "PASS"
		if testResults.Failed() > 0 || testResults.BuildError != "" {
			status = "FAIL"
		}
		lines = append(lines, fmt.Sprintf("🧪 **Tests:** %s — %s", status, summaryCounts(testResults)))
	}

	if coverageResults != nil {
		line := fmt.Sprintf("📊 **Statement coverage:** %.1f%%", coverageResults.Total)
		if enabled, ok := coverageGate(data); enabled {
			status := "passed"
			if !ok {
				status = "failed"
			}
			if data.MinCoverage > 0 {
				line += fmt.Sprintf(" (minimum %.0f%% statements: %s)", data.MinCoverage, status)
			}
			if len(coverageResults.PackageThresholds) > 0 {
				pkgStatus := "passed"
				if len(coverageResults.ThresholdFailures) > 0 {
					pkgStatus = "failed"
				}
				line += fmt.Sprintf(" (package thresholds: %s)", pkgStatus)
			}
		}
		lines = append(lines, line)
	}

	if len(lines) > 0 {
		sb.WriteString(strings.Join(lines, "<br>\n"))
		sb.WriteString("\n")
	}

	return sb.String()
}

func buildChecksMarkdown(checks []check.Result) string {
	var b strings.Builder
	fmt.Fprintln(&b, "## 🧹 Checks")
	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "| Check | Status |")
	fmt.Fprintln(&b, "|-------|--------|")
	for _, result := range checks {
		status := "✅"
		if !result.Passed {
			status = "❌"
		}
		fmt.Fprintf(&b, "| `%s` | %s |\n", result.Name, status)
	}
	for _, result := range checks {
		if result.Passed || result.Output == "" {
			continue
		}
		fmt.Fprintln(&b)
		fmt.Fprintf(&b, "### ❌ %s\n\n", result.Name)
		fmt.Fprintln(&b, "```")
		for _, line := range strings.Split(strings.TrimSpace(result.Output), "\n") {
			fmt.Fprintln(&b, line)
		}
		fmt.Fprintln(&b, "```")
	}
	return b.String()
}

// buildTestMarkdown renders results as a Markdown string suitable for GitHub Step Summary.
func buildTestMarkdown(results *tester.Results, slowest int) string {
	var b strings.Builder

	pkgNames := make([]string, len(results.Packages))
	for i, p := range results.Packages {
		pkgNames[i] = p.Name
	}
	_, prefix := commonRoot(pkgNames)

	fmt.Fprintln(&b, "## 🧪 Tests")
	fmt.Fprintln(&b)

	// Per-package table.
	if len(results.Packages) > 0 {
		fmt.Fprintln(&b, "| Status | Duration | Tests | Package |")
		fmt.Fprintln(&b, "|--------|----------|-------|---------|")
		for _, pkg := range results.Packages {
			p, f, s := packageCounts(pkg)
			counts := formatCounts(p, f, s)
			short := stripPrefix(pkg.Name, prefix)
			fmt.Fprintf(&b, "| %s | %.3fs | %s | `%s` |\n", githubStatus(pkg.Action), pkg.Elapsed, counts, short)
		}
	}

	// Details for failed test cases.
	var failedCases []failedCase
	for _, pkg := range results.Packages {
		for _, tc := range pkg.Cases {
			if tc.Action == "fail" {
				failedCases = append(failedCases, failedCase{pkg: pkg, tc: tc})
			}
		}
	}

	if len(failedCases) > 0 {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "### 💥 Failed Tests")
		for _, fc := range failedCases {
			fmt.Fprintln(&b)
			fmt.Fprintf(&b, "#### `%s` (%.3fs)\n", fc.tc.Name, fc.tc.Elapsed)
			fmt.Fprintf(&b, "_Package: `%s`_\n", fc.pkg.Name)
			if len(fc.tc.Output) > 0 {
				fmt.Fprintln(&b)
				fmt.Fprintln(&b, "```")
				for _, line := range fc.tc.Output {
					fmt.Fprint(&b, line)
				}
				fmt.Fprintln(&b, "```")
			}
		}
	}

	if results.BuildError != "" {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "### 🛠️ Build Output")
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "```")
		fmt.Fprintln(&b, results.BuildError)
		fmt.Fprintln(&b, "```")
	}

	if flaky := results.FlakyTests(); len(flaky) > 0 {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "### ⚠️ Flaky Tests")
		fmt.Fprintln(&b)
		for _, ft := range flaky {
			fmt.Fprintf(&b, "- ⚠️ `%s` (`%s`) %s\n", ft.Case.Name, stripPrefix(ft.Package, prefix), flakyDescription(ft))
		}
	}

	if slow := results.Slowest(slowest); len(slow) > 0 {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "### 🐢 Slowest Tests")
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "| Duration | Test | Package |")
		fmt.Fprintln(&b, "|----------|------|---------|")
		for _, st := range slow {
			name, pkg := slowParts(st, prefix)
			fmt.Fprintf(&b, "| %.3fs | `%s` | `%s` |\n", st.Elapsed, name, pkg)
		}
	}

	fmt.Fprintln(&b)
	fmt.Fprintln(&b, "### 📋 Test Summary")
	fmt.Fprintln(&b)
	if results.BuildError != "" {
		fmt.Fprintln(&b, "build failed")
	} else {
		fmt.Fprintln(&b, summaryCounts(results))
	}

	return b.String()
}

type failedCase struct {
	pkg *tester.PackageResult
	tc  *tester.TestCase
}

// buildCoverageMarkdown renders statement coverage results as a Markdown string.
func buildCoverageMarkdown(results *coverage.Results, minCoverage float64) string {
	var b strings.Builder

	pkgNames := make([]string, len(results.Packages))
	for i, p := range results.Packages {
		pkgNames[i] = p.Name
	}
	_, prefix := commonRoot(pkgNames)

	fmt.Fprintln(&b, "## 📊 Statement Coverage")
	fmt.Fprintln(&b)

	if len(results.Packages) > 0 {
		type covEntry struct {
			short string
			pkg   *coverage.PackageCoverage
		}
		entries := make([]covEntry, len(results.Packages))
		for i, pkg := range results.Packages {
			entries[i] = covEntry{short: stripPrefix(pkg.Name, prefix), pkg: pkg}
		}
		sort.Slice(entries, func(i, j int) bool {
			return entries[i].short < entries[j].short
		})

		fmt.Fprintln(&b, "| Package | Coverage | % | Statements |")
		fmt.Fprintln(&b, "|---------|----------|-------|------------|")
		for _, e := range entries {
			stmts := "—"
			if e.pkg.Total > 0 {
				stmts = fmt.Sprintf("%d/%d", e.pkg.Covered, e.pkg.Total)
			}
			fmt.Fprintf(&b, "| `%s` | %s | %.1f%% | %s |\n",
				e.short, githubCoverageBar(e.pkg.Percent, 10), e.pkg.Percent, stmts)
		}
		fmt.Fprintln(&b)
	}

	fmt.Fprintln(&b, "### 📊 Coverage Summary")
	fmt.Fprintln(&b)
	if covered, total := coverageStatements(results); total > 0 {
		fmt.Fprintf(&b, "%d package(s), %d/%d statements, %s %.1f%%\n",
			len(results.Packages), covered, total, githubCoverageBar(results.Total, 10), results.Total)
	} else {
		fmt.Fprintf(&b, "%d package(s), %s %.1f%% statements\n",
			len(results.Packages), githubCoverageBar(results.Total, 10), results.Total)
	}
	if enabled, _ := coverageGate(Data{Coverage: results, MinCoverage: minCoverage}); enabled {
		fmt.Fprintln(&b)
		if minCoverage > 0 {
			fmt.Fprintln(&b, gateText(Data{Coverage: results, MinCoverage: minCoverage}))
		}
		if len(results.PackageThresholds) > 0 {
			if len(results.ThresholdFailures) == 0 {
				fmt.Fprintln(&b, "Package thresholds: passed")
			} else {
				fmt.Fprintln(&b, "Package thresholds failed:")
				for _, failure := range results.ThresholdFailures {
					fmt.Fprintf(&b, "- %s\n", failure.Message())
				}
			}
		}
	}
	fmt.Fprintln(&b)

	return b.String()
}
