package action

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/report"
)

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, content := range files {
		target := filepath.Join(dir, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(target), 0o755))
		require.NoError(t, os.WriteFile(target, []byte(content), 0o600))
	}
	chdirBack(t) // registered after TempDir so cwd is restored before cleanup
	return dir
}

func chdirBack(t *testing.T) {
	t.Helper()
	orig, err := os.Getwd()
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.Chdir(orig) })
}

func quietReporter(buf *bytes.Buffer) report.Reporter {
	return &report.TerminalReporter{Out: buf}
}

const halfCovered = `package m

func A() int { return 1 }

func B() int {
	x := 1
	x++
	x++
	return x
}
`

const halfCoveredTest = `package m

import "testing"

func TestA(t *testing.T) {
	if A() != 1 {
		t.Fatal("bad")
	}
}
`

func TestRun_CoverageGate(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.21\n",
		"m.go":      halfCovered,
		"m_test.go": halfCoveredTest,
	})

	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: dir,
		Coverage:         true,
		MinCoverage:      95,
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.Equal(t, StatusPassed, res.Test)
	assert.Equal(t, StatusFailed, res.Coverage)
	assert.False(t, res.Passed())
	assert.True(t, res.HasCoverage)
	assert.Less(t, res.CoveragePct, 95.0)
	assert.Equal(t, 1, res.TestsPassed)
	assert.Equal(t, 0, res.TestsFailed)
	assert.Positive(t, res.CoverageCovered)
	assert.Positive(t, res.CoverageTotal)
	assert.Less(t, res.CoverageCovered, res.CoverageTotal)
	assert.Contains(t, buf.String(), "Statement coverage below minimum")

	buf.Reset()
	res, err = Run(Config{
		WorkingDirectory: dir,
		Coverage:         true,
		MinCoverage:      10,
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.Equal(t, StatusPassed, res.Coverage)
	assert.True(t, res.Passed())
	assert.Contains(t, buf.String(), "minimum 10.0% statements: passed")
}

const flakyTest = `package m

import (
	"os"
	"testing"
)

func TestFlaky(t *testing.T) {
	marker := os.Getenv("GOSHIP_TEST_MARKER")
	if _, err := os.Stat(marker); err != nil {
		_ = os.WriteFile(marker, []byte("x"), 0o600)
		t.Fatal("first attempt fails")
	}
}
`

const twoTestsOneFailing = `package m

import "testing"

func TestA(t *testing.T) {}

func TestB(t *testing.T) {
	t.Fatal("boom")
}
`

func TestRun_ChecksFail(t *testing.T) {
	if testing.Short() {
		t.Skip("runs gofmt")
	}
	dir := writeModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27.1\n",
		"m.go":   "package m\n\nfunc  F() {}\n",
	})

	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: dir,
		Checks:           []string{"gofmt"},
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.False(t, res.Passed())
	require.Len(t, res.Checks, 1)
	assert.False(t, res.Checks[0].Passed)
	assert.Contains(t, buf.String(), "Checks")
	assert.Contains(t, buf.String(), "gofmt")
}

func TestRun_CoverageIgnoreExcludesPackage(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	dir := writeModule(t, map[string]string{
		"go.mod":             "module example.com/m\n\ngo 1.27.1\n",
		"app/app.go":         "package app\n\nfunc A() int { return 1 }\n",
		"app/app_test.go":    "package app\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) { if A() != 1 { t.Fatal() } }\n",
		"mocks/mock.go":      "package mocks\n\nfunc B() int { return 2 }\n",
		"mocks/mock_test.go": "package mocks\n\nimport \"testing\"\n\nfunc TestB(t *testing.T) {}\n",
	})

	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: dir,
		Coverage:         true,
		Packages:         []string{"./..."},
		CoverageIgnore:   []string{"*/mocks"},
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.True(t, res.HasCoverage)
	assert.Equal(t, 100.0, res.CoveragePct)
	output := buf.String()
	coverageOutput := output[strings.Index(output, "Statement Coverage"):]
	assert.NotContains(t, coverageOutput, "mocks")
}

func TestRun_TestArgsNarrowExecution(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.21\n",
		"m.go":      "package m\n",
		"m_test.go": twoTestsOneFailing,
	})

	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: dir,
		TestArgs:         []string{"-run=^TestA$"},
		Packages:         []string{"./..."},
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.True(t, res.Passed())
	assert.Contains(t, buf.String(), "1 total, 1 passed, 0 failed, 0 skipped")
}

func TestRun_RerunFailsMarksFlaky(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	marker := filepath.Join(t.TempDir(), "marker")
	t.Setenv("GOSHIP_TEST_MARKER", marker)
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.21\n",
		"m.go":      "package m\n",
		"m_test.go": flakyTest,
	})

	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: dir,
		RerunFails:       2,
		Slowest:          3,
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.True(t, res.Passed())
	assert.Equal(t, 1, res.Flaky)
	assert.Contains(t, buf.String(), "Flaky Tests")
	assert.Contains(t, buf.String(), "1 flaky")
}

func TestRun_PackageThreshold(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.27.1\n",
		"m.go":      halfCovered,
		"m_test.go": halfCoveredTest,
	})

	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: dir,
		Coverage:         true,
		PackageThreshold: map[string]float64{"example.com/m": 50},
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.Equal(t, StatusFailed, res.Coverage)
	assert.False(t, res.Passed())
	assert.Contains(t, buf.String(), "Package thresholds failed:")
	assert.Contains(t, buf.String(), "example.com/m:")

	buf.Reset()
	res, err = Run(Config{
		WorkingDirectory: dir,
		Coverage:         true,
		PackageThreshold: map[string]float64{"example.com/m": 10},
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.Equal(t, StatusPassed, res.Coverage)
	assert.True(t, res.Passed())
	assert.Contains(t, buf.String(), "package thresholds: passed")
}

func TestRun_WithoutRerunFlakyTestFails(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	marker := filepath.Join(t.TempDir(), "marker")
	t.Setenv("GOSHIP_TEST_MARKER", marker)
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.21\n",
		"m.go":      "package m\n",
		"m_test.go": flakyTest,
	})

	var buf bytes.Buffer
	res, err := Run(Config{WorkingDirectory: dir, Reporter: quietReporter(&buf)})
	require.NoError(t, err)
	assert.False(t, res.Passed())
	assert.Equal(t, 0, res.Flaky)
	assert.Equal(t, 0, res.TestsPassed)
	assert.Equal(t, 1, res.TestsFailed)
}
