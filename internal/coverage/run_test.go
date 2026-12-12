package coverage

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRun_ParsesProfile(t *testing.T) {
	profilePath := filepath.Join(t.TempDir(), "coverage.out")
	require.NoError(t, os.WriteFile(profilePath, []byte(sampleProfile), 0o600))

	r, err := Run("", profilePath)
	require.NoError(t, err)
	assert.Equal(t, float64(4)/float64(6)*100, r.Total)
	assert.Len(t, r.Packages, 2)
	assert.Len(t, r.Files, 2)
	assert.Equal(t, sampleProfile, string(r.RawProfile))
}

func TestRun_MissingProfile(t *testing.T) {
	_, err := Run("", filepath.Join(t.TempDir(), "missing.out"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "open coverage profile")
}

func TestParseProfile_SkipsMalformedLines(t *testing.T) {
	profile := strings.Join([]string{
		"mode: set",
		"",
		"no colon or space",
		"github.com/foo/bar/a.go:1.1,2.2",
		"github.com/foo/bar/a.go:1.1,2.2 one",
		"github.com/foo/bar/a.go:1.1,2.2 0 1",
		"github.com/foo/bar/a.go:1.1,2.2 nope 1",
		"github.com/foo/bar/a.go:1.1,2.2 2 nope",
		"github.com/foo/bar/a.go:bad-range 2 1",
		"github.com/foo/bar/a.go:5.1,3.2 2 1",
		"github.com/foo/bar/a.go:1.1,2.2 3 1",
		"mode: atomic",
	}, "\n")

	r, err := ParseProfile(strings.NewReader(profile))
	require.NoError(t, err)
	require.Len(t, r.Packages, 1)
	// Blocks with invalid ranges still contribute statements; only lines are skipped.
	assert.Equal(t, 7, r.Packages[0].Total)
	assert.Equal(t, 7, r.Packages[0].Covered)
	assert.Equal(t, 100.0, r.Total)
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}

func TestParseProfile_ScannerError(t *testing.T) {
	_, err := ParseProfile(failingReader{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read failed")
}

func TestParseLineRange(t *testing.T) {
	tests := []struct {
		input     string
		wantStart int
		wantEnd   int
		wantOK    bool
	}{
		{"10.20,15.5", 10, 15, true},
		{"1,2", 1, 2, true},
		{"10.20", 0, 0, false},
		{"x.2,3.4", 0, 0, false},
		{"10.2,x.4", 0, 0, false},
		{"0.2,3.4", 0, 0, false},
		{"10.2,9.4", 0, 0, false},
	}
	for _, tc := range tests {
		start, end, ok := parseLineRange(tc.input)
		assert.Equal(t, tc.wantStart, start, tc.input)
		assert.Equal(t, tc.wantEnd, end, tc.input)
		assert.Equal(t, tc.wantOK, ok, tc.input)
	}
}
