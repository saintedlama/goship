package report

import (
	"fmt"

	"github.com/saintedlama/goship/v2/internal/check"
	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

// coverageGate reports whether a statement coverage threshold is configured
// and, if so, whether the measured totals satisfy it.
func coverageGate(d Data) (enabled, passed bool) {
	if d.Coverage == nil {
		return false, true
	}
	enabled = d.MinCoverage > 0 || len(d.Coverage.PackageThresholds) > 0
	passed = true
	if d.MinCoverage > 0 && d.Coverage.Total < d.MinCoverage {
		passed = false
	}
	if len(d.Coverage.ThresholdFailures) > 0 {
		passed = false
	}
	return enabled, passed
}

// gateText describes the statement coverage gate outcome, e.g.
// "minimum 80.0% statements: passed".
func gateText(d Data) string {
	_, ok := coverageGate(d)
	if ok {
		return fmt.Sprintf("minimum %.1f%% statements: passed", d.MinCoverage)
	}
	return fmt.Sprintf("minimum %.1f%% statements: failed (%.1f%% measured)", d.MinCoverage, d.Coverage.Total)
}

// coverageStatements sums covered and total statements across packages.
func coverageStatements(results *coverage.Results) (covered, total int) {
	if results == nil {
		return 0, 0
	}
	for _, pkg := range results.Packages {
		covered += pkg.Covered
		total += pkg.Total
	}
	return covered, total
}

func checksFailed(checks []check.Result) bool {
	for _, result := range checks {
		if !result.Passed {
			return true
		}
	}
	return false
}

// slowParts returns a slow test name and its package relative to prefix.
func slowParts(st tester.SlowTest, prefix string) (name, pkg string) {
	return st.Name, stripPrefix(st.Package, prefix)
}

// flakyDescription returns e.g. "passed on attempt 2".
func flakyDescription(ft tester.FlakyTest) string {
	return fmt.Sprintf("passed on attempt %d", ft.Attempts)
}

// summaryCounts renders "N total, N passed, N failed, N skipped" plus a
// trailing flaky count when any test needed a rerun.
func summaryCounts(results *tester.Results) string {
	passed, failed, skipped := results.Passed(), results.Failed(), results.Skipped()
	s := fmt.Sprintf("%d total, %d passed, %d failed, %d skipped", passed+failed+skipped, passed, failed, skipped)
	if n := results.Flaky(); n > 0 {
		s += fmt.Sprintf(", %d flaky", n)
	}
	return s
}
