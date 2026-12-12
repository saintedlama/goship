package export

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

type customExporter struct {
	name    string
	support bool
	run     func(w io.Writer) error
}

func (e customExporter) Name() string       { return e.name }
func (e customExporter) Filename() string   { return e.name + ".out" }
func (e customExporter) Supports(Data) bool { return e.support }
func (e customExporter) Export(w io.Writer, _ Data) error {
	if e.run == nil {
		return nil
	}
	return e.run(w)
}

func TestRegistry_ResolveEdges(t *testing.T) {
	reg := NewRegistry(JUnitExporter{}, LCOVExporter{})
	out, err := reg.Resolve([]string{""})
	require.NoError(t, err)
	assert.Empty(t, out)

	out, err = reg.Resolve([]string{"none", "junit"})
	require.NoError(t, err)
	require.Len(t, out, 1)
	assert.Equal(t, "junit", out[0].Name())

	out, err = reg.Resolve([]string{"all", "junit"})
	require.NoError(t, err)
	assert.Len(t, out, 2)

	out, err = reg.Resolve([]string{"all", "none"})
	require.NoError(t, err)
	assert.Len(t, out, 2)

	// Registering a duplicate name replaces it without changing order.
	reg.Register(JUnitExporter{})
	out, err = reg.Resolve([]string{"all"})
	require.NoError(t, err)
	assert.Len(t, out, 2)
}

func TestRunDetailed_NoSupportedExporters(t *testing.T) {
	artifacts, err := RunDetailed(t.TempDir(), []Exporter{customExporter{name: "no", support: false}}, Data{})
	require.NoError(t, err)
	assert.Empty(t, artifacts)
}

func TestRunDetailed_CreateFileError(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(dir, "junit.xml"), 0o755))

	_, err := RunDetailed(dir, []Exporter{JUnitExporter{}}, Data{Tests: &tester.Results{}})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "create export file")
}

func TestRunDetailed_ExportAndCloseErrors(t *testing.T) {
	data := Data{Tests: &tester.Results{}}

	expErr := customExporter{name: "bad", support: true, run: func(w io.Writer) error {
		_, _ = w.Write([]byte("x"))
		return errors.New("export failed")
	}}
	_, err := RunDetailed(t.TempDir(), []Exporter{expErr}, data)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "export bad")

	closeErr := customExporter{name: "close", support: true, run: func(w io.Writer) error {
		f, ok := w.(*os.File)
		if !ok {
			return errors.New("not a file")
		}
		return f.Close()
	}}
	_, err = RunDetailed(t.TempDir(), []Exporter{closeErr}, data)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "close export file")
}

func TestRunDetailed_KeepsWrittenArtifactsOnError(t *testing.T) {
	ok := customExporter{name: "ok", support: true}
	bad := customExporter{name: "bad", support: true, run: func(w io.Writer) error {
		return errors.New("export failed")
	}}

	dir := t.TempDir()
	artifacts, err := RunDetailed(dir, []Exporter{ok, bad}, Data{})
	require.Error(t, err)
	require.Len(t, artifacts, 1)
	assert.Equal(t, "ok", artifacts[0].Name)
	assert.Equal(t, filepath.Join(dir, "ok.out"), artifacts[0].Path)
}

func TestRun_ReturnsPaths(t *testing.T) {
	dir := t.TempDir()
	paths, err := Run(dir, []Exporter{customExporter{name: "ok", support: true}}, Data{})
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(dir, "ok.out")}, paths)
}

func TestRelativeFile(t *testing.T) {
	assert.Equal(t, "pkg/a.go", relativeFile("example.com/m/pkg/a.go", "example.com/m"))
	assert.Equal(t, "pkg/a.go", relativeFile("pkg/a.go", ""))
}

func TestCoverageExporterSupportsEmptyData(t *testing.T) {
	assert.False(t, CoberturaExporter{}.Supports(Data{}))
	assert.False(t, LCOVExporter{}.Supports(Data{}))
	assert.False(t, CoverProfileExporter{}.Supports(Data{}))
	assert.False(t, JaCoCoExporter{}.Supports(Data{}))
	assert.False(t, CloverExporter{}.Supports(Data{}))

	data := Data{Coverage: &coverage.Results{}}
	assert.True(t, CoberturaExporter{}.Supports(data))
	assert.True(t, LCOVExporter{}.Supports(data))
	assert.True(t, CoverProfileExporter{}.Supports(data))
	assert.True(t, JaCoCoExporter{}.Supports(data))
	assert.True(t, CloverExporter{}.Supports(data))
}
