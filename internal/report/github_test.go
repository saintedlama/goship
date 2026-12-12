package report

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/check"
	"github.com/saintedlama/goship/v2/internal/tester"
)

func TestGitHubReporter_WritesSummaryFileAndAnnotations(t *testing.T) {
	summaryFile := filepath.Join(t.TempDir(), "summary.md")
	var out bytes.Buffer

	rep := &GitHubReporter{
		SummaryPath: summaryFile,
		Capabilities: Capabilities{
			StepSummary: true,
			Annotations: true,
		},
		Out: &out,
	}

	err := rep.Report(Data{
		Tests:    singleFailResult(),
		Coverage: coverageResults(72.0),
	})
	require.NoError(t, err)

	summaryBytes, err := os.ReadFile(summaryFile)
	require.NoError(t, err)
	summary := string(summaryBytes)
	assert.Contains(t, summary, "# 🚢 GoShip Summary")
	assert.Contains(t, summary, "## 🧪 Tests")
	assert.Contains(t, summary, "## 📊 Statement Coverage")

	annotations := out.String()
	assert.Contains(t, annotations, "::error title=❌ example.com/foo TestBad::")
	assert.Contains(t, annotations, "Tests: 1/2 passed (1 failed)")
	assert.Contains(t, annotations, "Coverage: 72.0%")
}

func TestGitHubReporter_WritesToOutWhenSummaryPathEmpty(t *testing.T) {
	var out bytes.Buffer
	rep := &GitHubReporter{Out: &out}

	err := rep.Report(Data{Tests: singlePassResult()})
	require.NoError(t, err)
	assert.Contains(t, out.String(), "## 🧪 Tests")
	assert.Contains(t, out.String(), "Tests: 2/2 passed")
	assert.NotContains(t, out.String(), "::error")
}

func TestWriteGitHubLogSummary(t *testing.T) {
	tests := []struct {
		name string
		data Data
		want string
	}{
		{"empty", Data{}, ""},
		{"checks passed", Data{Checks: []check.Result{{Name: "gofmt", Passed: true}}}, "Checks: passed\n"},
		{"checks failed", Data{Checks: []check.Result{{Name: "vet"}}}, "Checks: failed\n"},
		{"build failed", Data{Tests: &tester.Results{BuildError: "boom"}}, "Tests: build failed\n"},
		{"no tests", Data{Tests: &tester.Results{}}, "Tests: none\n"},
		{
			"tests and coverage gate",
			Data{
				Tests:       summaryLogTests(),
				Coverage:    coverageResults(70),
				MinCoverage: 80,
			},
			"Tests: 2/4 passed (1 failed) (1 skipped) (1 flaky) | Coverage: 70.0% (min 80.0%: failed)\n",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			require.NoError(t, writeGitHubLogSummary(&out, tc.data))
			assert.Equal(t, tc.want, out.String())
		})
	}
}

func summaryLogTests() *tester.Results {
	return &tester.Results{Packages: []*tester.PackageResult{{
		Name: "example.com/foo",
		Cases: []*tester.TestCase{
			{Name: "TestPass", Action: "pass"},
			{Name: "TestFail", Action: "fail"},
			{Name: "TestSkip", Action: "skip"},
			{Name: "TestFlaky", Action: "pass", Flaky: true, Attempts: 2},
		},
	}}}
}

func TestWriteGitHubLogSummary_WriteError(t *testing.T) {
	require.Error(t, writeGitHubLogSummary(failingWriter{}, Data{Tests: &tester.Results{}}))
}
