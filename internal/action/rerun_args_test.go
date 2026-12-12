package action

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestInsertPackagesBeforeArgs(t *testing.T) {
	tests := []struct {
		name     string
		args     []string
		packages []string
		want     []string
	}{
		{"appends packages", []string{"-race"}, []string{"./..."}, []string{"-race", "./..."}},
		{"inserts before args", []string{"-run=TestFoo", "-args", "-test.v"}, []string{"./pkg"}, []string{"-run=TestFoo", "./pkg", "-args", "-test.v"}},
		{"args first", []string{"-args", "-test.v"}, []string{"./pkg"}, []string{"./pkg", "-args", "-test.v"}},
		{"multiple packages", []string{"-race"}, []string{"./a", "./b"}, []string{"-race", "./a", "./b"}},
		{"no packages", []string{"-race"}, nil, []string{"-race"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := insertPackagesBeforeArgs(tc.args, tc.packages); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("insertPackagesBeforeArgs() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRerunBaseArgs_DropsPackagePatterns(t *testing.T) {
	in := []string{"-race", "./...", "-tags", "integration", "./internal/...", "-coverpkg", "./...", "-run", "TestX"}
	want := []string{"-race", "-tags", "integration", "-coverpkg", "./...", "-run", "TestX"}
	if got := rerunBaseArgs(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("rerunBaseArgs = %v, want %v", got, want)
	}
	if got := rerunBaseArgs(nil); got != nil {
		t.Fatalf("rerunBaseArgs(nil) = %v", got)
	}
}

func TestWriteGitHubOutputs_CoverageAndFlaky(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "github_output")
	require.NoError(t, WriteGitHubOutputs(outFile, Result{
		Test:            StatusPassed,
		TestsPassed:     7,
		TestsFailed:     2,
		TestsSkipped:    1,
		Coverage:        StatusFailed,
		HasCoverage:     true,
		CoveragePct:     74.46,
		CoverageCovered: 120,
		CoverageTotal:   160,
		Flaky:           2,
	}))
	raw, err := os.ReadFile(outFile)
	require.NoError(t, err)
	got := string(raw)
	assert.Contains(t, got, "passed=false\n", "statement coverage gate failure must fail the run")
	assert.Contains(t, got, "coverage=74.5\n")
	assert.Contains(t, got, "coverage-covered=120\n")
	assert.Contains(t, got, "coverage-total=160\n")
	assert.Contains(t, got, "flaky=2\n")
}

func TestWriteGitHubOutputs_NoCoverageOutputWhenDisabled(t *testing.T) {
	outFile := filepath.Join(t.TempDir(), "github_output")
	require.NoError(t, WriteGitHubOutputs(outFile, Result{Test: StatusPassed, Coverage: StatusDisabled}))
	raw, err := os.ReadFile(outFile)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "coverage=")
	assert.NotContains(t, string(raw), "coverage-covered=")
	assert.NotContains(t, string(raw), "coverage-total=")
	assert.Contains(t, string(raw), "flaky=0\n")
}
