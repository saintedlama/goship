package tester

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func writeModule(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/m\n\ngo 1.27.1\n"), 0o600))
	for name, content := range files {
		require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600))
	}
	return dir
}

func TestRunWithHandler_Passing(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	})

	var events int
	results, err := RunWithHandler(dir, nil, func(Event) { events++ })
	require.NoError(t, err)
	assert.Empty(t, results.BuildError)
	assert.Equal(t, 1, results.Passed())
	assert.False(t, results.HasFailures())
	assert.Positive(t, events)
}

func TestRunWithHandler_FailingTestIsNotAnError(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestBad(t *testing.T) { t.Fatal(\"boom\") }\n",
	})

	results, err := RunWithHandler(dir, nil, nil)
	require.NoError(t, err)
	assert.Empty(t, results.BuildError)
	assert.Equal(t, 1, results.Failed())
	assert.True(t, results.HasFailures())
}

func TestRunWithHandler_BuildFailure(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"m.go": "package m\n\nfunc Broken( {\n",
	})

	results, err := RunWithHandler(dir, nil, nil)
	require.NoError(t, err)
	assert.NotEmpty(t, results.BuildError)
	assert.False(t, results.HasFailures())
}

func TestRunWithHandler_StartError(t *testing.T) {
	_, err := RunWithHandler(filepath.Join(t.TempDir(), "missing"), nil, nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "start go test")
}
