package report

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"

	"github.com/saintedlama/goship/internal/coverage"
	"github.com/saintedlama/goship/internal/tester"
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
	return nil
}

func buildGitHubMarkdown(data Data) string {
	var sb strings.Builder

	sb.WriteString(buildSummaryMarkdown(data))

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
	if enabled, ok := coverageGate(data); enabled && !ok {
		fmt.Fprintf(w, "::error title=❌ Statement coverage below minimum::%s\n",
			escapeAnnotationData(fmt.Sprintf("Total statement coverage %.1f%% is below the required %.1f%%", data.Coverage.Total, data.MinCoverage)))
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

func githubStatus(action string) string {
	switch action {
	case "pass":
		return "✅ PASS"
	case "fail":
		return "❌ FAIL"
	case "skip":
		return "⏭️ SKIP"
	default:
		return "❔ UNKNOWN"
	}
}

const maxCoverageChartPackages = 20

func mermaidLabel(s string) string {
	if len(s) > 40 {
		parts := strings.Split(s, "/")
		if len(parts) > 2 {
			s = "…/" + strings.Join(parts[len(parts)-2:], "/")
		}
		if len(s) > 40 {
			s = "…" + s[len(s)-39:]
		}
	}
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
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

	if testResults != nil {
		status := "PASS"
		if testResults.Failed() > 0 || testResults.BuildError != "" {
			status = "FAIL"
		}
		sb.WriteString(fmt.Sprintf("- 🧪 **Tests:** %s — %s\n", status, summaryCounts(testResults)))
	}

	if coverageResults != nil {
		line := fmt.Sprintf("- 📊 **Statement coverage:** %.1f%%", coverageResults.Total)
		if enabled, ok := coverageGate(data); enabled {
			status := "passed"
			if !ok {
				status = "failed"
			}
			line += fmt.Sprintf(" (minimum %.0f%% statements: %s)", data.MinCoverage, status)
		}
		sb.WriteString(line)
		sb.WriteString("\n")
	}

	return sb.String()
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

		chartEntries := entries
		chartTitle := "Statement coverage by package"
		if len(entries) > maxCoverageChartPackages {
			chartEntries = append([]covEntry(nil), entries...)
			sort.Slice(chartEntries, func(i, j int) bool {
				if chartEntries[i].pkg.Percent != chartEntries[j].pkg.Percent {
					return chartEntries[i].pkg.Percent < chartEntries[j].pkg.Percent
				}
				return chartEntries[i].short < chartEntries[j].short
			})
			chartEntries = chartEntries[:maxCoverageChartPackages]
			sort.Slice(chartEntries, func(i, j int) bool {
				return chartEntries[i].short < chartEntries[j].short
			})
			chartTitle = fmt.Sprintf("Lowest statement coverage (%d of %d packages)", maxCoverageChartPackages, len(entries))
		}

		labels := make([]string, len(chartEntries))
		values := make([]string, len(chartEntries))
		for i, e := range chartEntries {
			labels[i] = mermaidLabel(e.short)
			values[i] = fmt.Sprintf("%.1f", e.pkg.Percent)
		}

		fmt.Fprintln(&b, "```mermaid")
		fmt.Fprintln(&b, "xychart-beta")
		fmt.Fprintf(&b, "    title %s\n", mermaidLabel(chartTitle))
		fmt.Fprintf(&b, "    x-axis [%s]\n", strings.Join(labels, ", "))
		fmt.Fprintln(&b, `    y-axis "Coverage %" 0 --> 100`)
		fmt.Fprintf(&b, "    bar [%s]\n", strings.Join(values, ", "))
		fmt.Fprintln(&b, "```")
		fmt.Fprintln(&b)

		fmt.Fprintln(&b, "| Package | Coverage |")
		fmt.Fprintln(&b, "|---------|----------|")
		for _, e := range entries {
			fmt.Fprintf(&b, "| `%s` | %.1f%% |\n", e.short, e.pkg.Percent)
		}
		fmt.Fprintln(&b)
	}

	fmt.Fprintln(&b, "### 📊 Coverage Summary")
	fmt.Fprintln(&b)
	fmt.Fprintf(&b, "%d package(s), %.1f%% statements\n", len(results.Packages), results.Total)
	if enabled, _ := coverageGate(Data{Coverage: results, MinCoverage: minCoverage}); enabled {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, gateText(Data{Coverage: results, MinCoverage: minCoverage}))
	}
	fmt.Fprintln(&b)

	return b.String()
}
