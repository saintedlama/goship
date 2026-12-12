package action

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWriteGitHubOutputs(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "github_output")

	err := WriteGitHubOutputs(outFile, Result{
		Test:         StatusPassed,
		TestsPassed:  3,
		TestsFailed:  1,
		TestsSkipped: 2,
		Coverage:     StatusPassed,
		ExportDir:    "reports",
		Exported:     []string{"reports/junit.xml", "reports/cobertura.xml"},
		ExportedFiles: []ExportedFile{
			{Name: "junit", Path: "reports/junit.xml"},
			{Name: "cobertura", Path: "reports/cobertura.xml"},
		},
	})
	require.NoError(t, err)

	raw, err := os.ReadFile(outFile)
	require.NoError(t, err)
	got := string(raw)
	assert.Contains(t, got, "passed=true\n")
	assert.Contains(t, got, "tests-passed=3\n")
	assert.Contains(t, got, "tests-failed=1\n")
	assert.Contains(t, got, "tests-skipped=2\n")
	assert.Contains(t, got, "export-dir=reports\n")
	assert.Contains(t, got, "reports=reports/junit.xml,reports/cobertura.xml\n")
	assert.Contains(t, got, "junit-report=reports/junit.xml\n")
	assert.Contains(t, got, "cobertura-report=reports/cobertura.xml\n")
}

func TestWriteGitHubOutputs_FailedRunStillWritesPaths(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "github_output")

	err := WriteGitHubOutputs(outFile, Result{
		Test:      StatusFailed,
		Coverage:  StatusDisabled,
		ExportDir: "sub/artifacts",
		Exported:  []string{"sub/artifacts/junit.xml"},
		ExportedFiles: []ExportedFile{
			{Name: "junit", Path: "sub/artifacts/junit.xml"},
		},
	})
	require.NoError(t, err)

	raw, err := os.ReadFile(outFile)
	require.NoError(t, err)
	got := string(raw)
	assert.Contains(t, got, "passed=false\n")
	assert.Contains(t, got, "export-dir=sub/artifacts\n")
	assert.Contains(t, got, "junit-report=sub/artifacts/junit.xml\n")
}

func TestWorkspacePath(t *testing.T) {
	assert.Equal(t, "reports/junit.xml", workspacePath(".", "reports/junit.xml"))
	assert.Equal(t, "reports/junit.xml", workspacePath("", "reports/junit.xml"))
	assert.Equal(t, "sub/reports/junit.xml", workspacePath("./sub", "reports/junit.xml"))
	assert.Equal(t, "sub/reports", workspacePath("sub/", "reports"))
}
