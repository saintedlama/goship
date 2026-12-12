package export

import (
	"errors"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

type countingWriter struct {
	writes int
}

func (w *countingWriter) Write(p []byte) (int, error) {
	w.writes++
	return len(p), nil
}

type failAfterWriter struct {
	remaining int
}

var errWriteFailed = errors.New("write failed")

func (w *failAfterWriter) Write(p []byte) (int, error) {
	if w.remaining <= 0 {
		return 0, errWriteFailed
	}
	w.remaining--
	return len(p), nil
}

var testTime = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)

func exportData() Data {
	return Data{
		ModulePath: "example.com/mymod",
		Tests: &tester.Results{
			Packages: []*tester.PackageResult{{
				Name:    "example.com/mymod/pkg",
				Action:  "fail",
				Elapsed: 0.1,
				Start:   testTime,
				Stop:    testTime.Add(100),
				Cases: []*tester.TestCase{
					{Name: "TestOK", Action: "pass", Elapsed: 0.01},
					{Name: "TestFail", Action: "fail", Elapsed: 0.02, Output: []string{"boom\n"}},
					{Name: "TestSkip", Action: "skip"},
				},
			}},
			BuildError: "compile error",
			Start:      testTime,
			Stop:       testTime.Add(200),
		},
		Coverage: &coverage.Results{
			RawProfile: []byte("mode: set\nexample.com/mymod/pkg/a.go:1.1,2.2 1 1\n"),
			Files: []*coverage.FileCoverage{{
				Name:              "example.com/mymod/pkg/a.go",
				Package:           "example.com/mymod/pkg",
				Lines:             map[int]int{1: 1, 2: 0},
				Statements:        2,
				CoveredStatements: 1,
			}},
		},
	}
}

func TestExporters_NilDataSucceeds(t *testing.T) {
	exps, err := Resolve([]string{"all"})
	require.NoError(t, err)
	for _, exp := range exps {
		t.Run(exp.Name(), func(t *testing.T) {
			var buf countingWriter
			require.NoError(t, exp.Export(&buf, Data{}))
		})
	}
}

func TestExporters_WriteErrors(t *testing.T) {
	exps, err := Resolve([]string{"all"})
	require.NoError(t, err)
	data := exportData()
	for _, exp := range exps {
		t.Run(exp.Name(), func(t *testing.T) {
			var counter countingWriter
			require.NoError(t, exp.Export(&counter, data))
			require.Positive(t, counter.writes)

			for limit := 0; limit < counter.writes; limit++ {
				var w failAfterWriter
				w.remaining = limit
				err := exp.Export(&w, data)
				assert.ErrorIs(t, err, errWriteFailed, "limit %d", limit)
			}
		})
	}
}

func TestCoverProfileExporter_EmptyProfile(t *testing.T) {
	var buf countingWriter
	require.NoError(t, (CoverProfileExporter{}).Export(&buf, Data{
		Coverage: &coverage.Results{},
	}))
	assert.Equal(t, 1, buf.writes)
}

var _ io.Writer = (*failAfterWriter)(nil)
