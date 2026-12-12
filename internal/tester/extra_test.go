package tester

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse_Skipped(t *testing.T) {
	input := `
{"Action":"run","Package":"example.com/foo","Test":"TestSkip"}
{"Action":"skip","Package":"example.com/foo","Test":"TestSkip","Elapsed":0}
{"Action":"skip","Package":"example.com/foo","Elapsed":0}
`
	r, err := Parse(strings.NewReader(input))
	require.NoError(t, err)
	assert.Equal(t, 1, r.Skipped())
	assert.Equal(t, 0, r.Passed())
	assert.Equal(t, "skip", r.Packages[0].Action)
}

func TestSlowest_ExcludesParentsSkippedAndZero(t *testing.T) {
	r := &Results{Packages: []*PackageResult{{
		Name: "pkg",
		Cases: []*TestCase{
			{Name: "TestParent", Action: "pass", Elapsed: 2},
			{Name: "TestParent/Sub", Action: "pass", Elapsed: 1.5},
			{Name: "TestSkip", Action: "skip", Elapsed: 9},
			{Name: "TestZero", Action: "pass", Elapsed: 0},
		},
	}, {
		Name: "other",
		Cases: []*TestCase{
			{Name: "TestB", Action: "fail", Elapsed: 1.5},
		},
	}}}

	got := r.Slowest(5)
	require.Len(t, got, 2)
	assert.Equal(t, "TestB", got[0].Name)
	assert.Equal(t, "TestParent/Sub", got[1].Name)
	assert.Nil(t, r.Slowest(0))
	assert.Len(t, r.Slowest(1), 1)
}

func TestRerunFailed_NoopAndErrors(t *testing.T) {
	require.NoError(t, RerunFailed(".", nil, nil, 1, nil, nil))
	require.NoError(t, RerunFailed(".", nil, &Results{BuildError: "boom"}, 1, nil, nil))

	res := &Results{Packages: []*PackageResult{{
		Name:  "pkg",
		Cases: []*TestCase{{Name: "TestA", Action: "fail"}},
	}}}
	runErr := errors.New("run failed")
	err := RerunFailed(".", nil, res, 1, func(string, []string) (*Results, error) {
		return nil, runErr
	}, func(string) {})
	assert.ErrorIs(t, err, runErr)
}

func TestRerunFailed_SkipsNilOrBuildErrorResults(t *testing.T) {
	newResults := func() *Results {
		return &Results{Packages: []*PackageResult{{
			Name:  "pkg",
			Cases: []*TestCase{{Name: "TestA", Action: "fail"}},
		}}}
	}

	for name, rerun := range map[string]func(string, []string) (*Results, error){
		"nil": func(string, []string) (*Results, error) { return nil, nil },
		"build error": func(string, []string) (*Results, error) {
			return &Results{BuildError: "boom"}, nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			res := newResults()
			require.NoError(t, RerunFailed(".", nil, res, 1, rerun, nil))
			assert.Equal(t, "fail", res.Packages[0].Cases[0].Action)
		})
	}
}

func TestMergeRerun_Edges(t *testing.T) {
	pkg := &PackageResult{Name: "pkg", Cases: []*TestCase{{Name: "TestA", Action: "fail"}}}
	pkg.mergeRerun(&Results{Packages: []*PackageResult{{Name: "other"}}}, 2)
	assert.Equal(t, "fail", pkg.Cases[0].Action)

	// No rerun action yet: the original failure is preserved.
	pkg.mergeRerun(&Results{Packages: []*PackageResult{{
		Name:  "pkg",
		Cases: []*TestCase{{Name: "TestA"}},
	}}}, 2)
	assert.Equal(t, "fail", pkg.Cases[0].Action)

	// Passing rerun for a subtest does not mark it flaky.
	pkg = &PackageResult{Name: "pkg", Cases: []*TestCase{{Name: "TestA/Sub", Action: "fail"}}}
	pkg.mergeRerun(&Results{Packages: []*PackageResult{{
		Name:   "pkg",
		Action: "pass",
		Cases:  []*TestCase{{Name: "TestA/Sub", Action: "pass", Elapsed: 1}},
	}}}, 2)
	assert.False(t, pkg.Cases[0].Flaky)
	assert.Equal(t, "pass", pkg.Cases[0].Action)
	assert.Equal(t, 2, pkg.Cases[0].Attempts)

	// Package passes only when no failed cases remain.
	pkg = &PackageResult{Name: "pkg", Cases: []*TestCase{{Name: "TestA", Action: "fail"}}}
	pkg.mergeRerun(&Results{Packages: []*PackageResult{{
		Name:   "pkg",
		Action: "pass",
		Cases:  []*TestCase{{Name: "TestA", Action: "fail"}},
	}}}, 2)
	assert.Equal(t, "", pkg.Action)
}

func TestRun_Direct(t *testing.T) {
	dir := writeModule(t, map[string]string{
		"m_test.go": "package m\n\nimport \"testing\"\n\nfunc TestA(t *testing.T) {}\n",
	})
	results, err := Run(dir, nil)
	require.NoError(t, err)
	assert.Equal(t, 1, results.Passed())
}

func TestParse_ZeroTimestampsThenTimedEvents(t *testing.T) {
	input := `
{"Action":"run","Package":"example.com/foo","Test":"TestOne"}
{"Time":"2026-01-01T10:00:01Z","Action":"run","Package":"example.com/foo","Test":"TestOne"}
{"Time":"2026-01-01T10:00:03Z","Action":"pass","Package":"example.com/foo","Test":"TestOne","Elapsed":2}
`
	r, err := Parse(strings.NewReader(input))
	require.NoError(t, err)

	pkg := r.Packages[0]
	assert.Equal(t, time.Date(2026, 1, 1, 10, 0, 1, 0, time.UTC), pkg.Start)
	tc := pkg.Cases[0]
	assert.Equal(t, time.Date(2026, 1, 1, 10, 0, 1, 0, time.UTC), tc.Start)
	assert.Equal(t, time.Date(2026, 1, 1, 10, 0, 3, 0, time.UTC), tc.Stop)
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}

func TestParse_ScannerError(t *testing.T) {
	_, err := Parse(errorReader{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "read test output")
}

func TestRerunMessage(t *testing.T) {
	assert.Contains(t, rerunMessage(1, 1, 2), "1 failed test")
	assert.Contains(t, rerunMessage(2, 1, 2), "2 failed tests")
}
