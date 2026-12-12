package action

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/export"
	"github.com/saintedlama/goship/v2/internal/report"
	"github.com/saintedlama/goship/v2/internal/tester"
)

type errorReporter struct{}

func (errorReporter) Name() string             { return "error" }
func (errorReporter) Report(report.Data) error { return errors.New("report failed") }

type recordingFormatter struct {
	events int
	done   bool
}

func (f *recordingFormatter) Name() string         { return "recording" }
func (f *recordingFormatter) Streamed() bool       { return true }
func (f *recordingFormatter) OnEvent(tester.Event) { f.events++ }
func (f *recordingFormatter) Done()                { f.done = true }

func TestWriteGitHubOutputs_EmptyPath(t *testing.T) {
	require.NoError(t, WriteGitHubOutputs("", Result{Test: StatusPassed}))
}

func TestWriteGitHubOutputs_OpenError(t *testing.T) {
	err := WriteGitHubOutputs(filepath.Join(t.TempDir(), "missing", "out"), Result{Test: StatusPassed})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open GITHUB_OUTPUT")
}

func TestRun_InvalidWorkingDirectory(t *testing.T) {
	_, err := Run(Config{
		WorkingDirectory: filepath.Join(t.TempDir(), "missing"),
		Reporter:         &report.TerminalReporter{Out: &bytes.Buffer{}},
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "change working directory")
}

func TestRun_ReporterError(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.27.1\n",
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	})

	res, err := Run(Config{WorkingDirectory: dir, Reporter: errorReporter{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "write report (error)")
	assert.Equal(t, StatusPassed, res.Test)
}

func TestRun_BuildErrorSkipsCoverage(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	dir := writeModule(t, map[string]string{
		"go.mod": "module example.com/m\n\ngo 1.27.1\n",
		"m.go":   "package m\n\nfunc Broken( {\n",
	})

	var buf bytes.Buffer
	res, err := Run(Config{WorkingDirectory: dir, Coverage: true, Reporter: quietReporter(&buf)})
	require.NoError(t, err)
	assert.Equal(t, StatusFailed, res.Test)
	assert.False(t, res.HasCoverage)
	assert.Equal(t, StatusDisabled, res.Coverage)
	assert.Contains(t, buf.String(), "build failed")
}

func TestRun_FormatterReceivesEvents(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.27.1\n",
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	})

	formatter := &recordingFormatter{}
	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: dir,
		Formatter:        formatter,
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.True(t, res.Passed())
	assert.Positive(t, formatter.events)
	assert.True(t, formatter.done)
}

func TestRun_ExportsReports(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.27.1\n",
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	})

	exps, err := export.Resolve([]string{"junit", "lcov"})
	require.NoError(t, err)

	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: dir,
		Coverage:         true,
		Exporters:        exps,
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.Equal(t, StatusPassed, res.Test)
	assert.Equal(t, filepath.ToSlash(filepath.Join(dir, export.DefaultDir)), res.ExportDir)
	assert.Len(t, res.Exported, 2)
	assert.Len(t, res.ExportedFiles, 2)
}

func TestRun_ExportError(t *testing.T) {
	if testing.Short() {
		t.Skip("runs go test")
	}
	dir := writeModule(t, map[string]string{
		"go.mod":    "module example.com/m\n\ngo 1.27.1\n",
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	})

	blocker := filepath.Join(dir, "blocker")
	require.NoError(t, os.WriteFile(blocker, []byte("x"), 0o600))

	exps, err := export.Resolve([]string{"junit"})
	require.NoError(t, err)

	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: dir,
		Exporters:        exps,
		ExportDir:        filepath.Join(blocker, "reports"),
		Reporter:         quietReporter(&buf),
	})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "export reports")
	assert.Empty(t, res.Exported)
}

func TestRun_RelativeWorkingDirectory(t *testing.T) {
	parent := t.TempDir()
	name := "mod"
	dir := filepath.Join(parent, name)
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.27.1\n"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "m_test.go"), []byte("package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n"), 0o600))
	t.Chdir(parent)

	exps, err := export.Resolve([]string{"junit"})
	require.NoError(t, err)

	var buf bytes.Buffer
	res, err := Run(Config{
		WorkingDirectory: name,
		Exporters:        exps,
		Reporter:         quietReporter(&buf),
	})
	require.NoError(t, err)
	assert.Equal(t, filepath.ToSlash(filepath.Join(name, export.DefaultDir)), res.ExportDir)
	assert.Equal(t, []string{filepath.ToSlash(filepath.Join(name, export.DefaultDir, "junit.xml"))}, res.Exported)
}
