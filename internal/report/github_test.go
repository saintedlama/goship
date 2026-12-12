package report

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
	assert.Contains(t, summary, "## ❌ Tests")
	assert.Contains(t, summary, "## 📊 Statement Coverage")

	annotations := out.String()
	assert.Contains(t, annotations, "::error title=❌ example.com/foo TestBad::")
}

func TestGitHubReporter_WritesToOutWhenSummaryPathEmpty(t *testing.T) {
	var out bytes.Buffer
	rep := &GitHubReporter{Out: &out}

	err := rep.Report(Data{Tests: singlePassResult()})
	require.NoError(t, err)
	assert.Contains(t, out.String(), "## ✅ Tests")
	assert.NotContains(t, out.String(), "::error")
}
