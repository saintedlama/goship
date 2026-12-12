package check

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNormalize_MoreEdges(t *testing.T) {
	names, err := Normalize([]string{"gofmt", "none"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "none cannot be combined")
	assert.Nil(t, names)

	names, err = Normalize([]string{"", " "})
	require.NoError(t, err)
	assert.Empty(t, names)
}

func TestCommandResult_ErrorFallback(t *testing.T) {
	result := commandResult(Vet, "  ", errors.New("boom"))
	assert.False(t, result.Passed)
	assert.Equal(t, "boom", result.Output)

	result = commandResult(Vet, "diagnostic\n", errors.New("boom"))
	assert.Equal(t, "diagnostic", result.Output)
}

func TestRunGofmt_MissingDirectory(t *testing.T) {
	result := runGofmt(filepath.Join(t.TempDir(), "missing"))
	assert.False(t, result.Passed)
	assert.Equal(t, Gofmt, result.Name)
	assert.NotEmpty(t, result.Output)
}

func TestRun_SkipsUnknownNames(t *testing.T) {
	assert.Empty(t, Run(t.TempDir(), []string{"unknown"}, nil))
}
