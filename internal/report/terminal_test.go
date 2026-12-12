package report

import (
	"bytes"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

func TestTerminalReporter_AllPassing(t *testing.T) {
	var out bytes.Buffer
	rep := &TerminalReporter{Out: &out}

	err := rep.Report(Data{
		Tests: &tester.Results{
			Packages: []*tester.PackageResult{
				{
					Name:    "example.com/mymod",
					Action:  "pass",
					Elapsed: 0.01,
					Cases:   []*tester.TestCase{{Name: "TestRoot", Action: "pass"}},
				},
				{
					Name:    "example.com/mymod/sub",
					Action:  "pass",
					Elapsed: 0.02,
					Cases:   []*tester.TestCase{{Name: "TestSub", Action: "pass"}},
				},
			},
		},
		Coverage: &coverage.Results{
			Total: 85.0,
			Packages: []*coverage.PackageCoverage{
				{Name: "example.com/mymod/zeta", Percent: 50.0},
				{Name: "example.com/mymod", Percent: 85.0},
				{Name: "example.com/mymod/alpha", Percent: 75.0},
			},
		},
		Exported: []string{"reports/junit.xml", "reports/cobertura.xml"},
	})
	require.NoError(t, err)

	got := out.String()
	assert.NotContains(t, got, "\x1b[")
	assert.Contains(t, got, "Tests\n  ✓   0.010s    1 passed  .\n  ✓   0.020s    1 passed  sub\n")
	assert.Contains(t, got, "2 total, 2 passed, 0 failed, 0 skipped")
	assert.Contains(t, got, "Statement Coverage\n  .      ██████████░░   85.0%\n  alpha  █████████░░░   75.0%\n  zeta   ██████░░░░░░   50.0%\n")
	assert.Contains(t, got, "3 package(s), 85.0% statements")
	assert.NotContains(t, got, "example.com/mymod")
	assert.NotContains(t, got, "Reports")
	assert.NotContains(t, got, "All tests passed")

	// Verify Header -> Details -> Summary ordering for both sections.
	testsIdx := strings.Index(got, "Tests\n")
	pkgIdx := strings.Index(got, "✓   0.010s")
	testsSummaryIdx := strings.Index(got, "2 total, 2 passed")
	covIdx := strings.Index(got, "Statement Coverage\n")
	covBarIdx := strings.Index(got, "██████████░░")
	covSummaryIdx := strings.Index(got, "3 package(s), 85.0% statements")
	assert.True(t, testsIdx < pkgIdx && pkgIdx < testsSummaryIdx)
	assert.True(t, testsSummaryIdx < covIdx && covIdx < covBarIdx && covBarIdx < covSummaryIdx)
}

func TestTerminalReporter_StatementCounts(t *testing.T) {
	var out bytes.Buffer
	rep := &TerminalReporter{Out: &out}

	err := rep.Report(Data{
		Coverage: &coverage.Results{
			Total: 75,
			Packages: []*coverage.PackageCoverage{
				{Name: "example.com/m/a", Percent: 75, Covered: 30, Total: 40},
				{Name: "example.com/m/b", Percent: 75, Covered: 15, Total: 20},
			},
		},
	})
	require.NoError(t, err)

	got := out.String()
	assert.Contains(t, got, "30/40 stmts")
	assert.Contains(t, got, "15/20 stmts")
	assert.Contains(t, got, "2 package(s), 45/60 statements, 75.0%")
}

func TestTerminalReporter_StreamedSkipsDuplicatePackageTable(t *testing.T) {
	var out bytes.Buffer
	rep := &TerminalReporter{Out: &out}

	err := rep.Report(Data{
		Tests:    singlePassResult(),
		Streamed: true,
	})
	require.NoError(t, err)

	got := out.String()
	assert.Contains(t, got, "Summary")
	assert.Contains(t, got, "2 total, 2 passed, 0 failed, 0 skipped")
	assert.NotContains(t, got, "Tests\n")
	assert.NotContains(t, got, "example.com/foo\n")
}

func TestTerminalReporter_FailuresAndColor(t *testing.T) {
	var out bytes.Buffer
	rep := &TerminalReporter{
		Capabilities: Capabilities{Color: true},
		Out:          &out,
	}

	err := rep.Report(Data{
		Tests: singleFailResult(),
	})
	require.NoError(t, err)

	got := out.String()
	assert.Contains(t, got, "\x1b[")
	assert.Contains(t, got, "Failed Tests")
	assert.Contains(t, got, "TestBad")
	assert.Contains(t, got, "foo_test.go:10: expected 1 got 2")
	assert.Contains(t, got, "2 total,")
	assert.Contains(t, got, "0 skipped")
	assert.Contains(t, got, "Tests failed")
}
